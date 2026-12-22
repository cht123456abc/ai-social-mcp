#!/usr/bin/env bash
# Compare v2.17.0 five-tool publishing to the current working tree.
# Usage: scripts/measure_task_cost.sh [rounds, minimum 3]
set -euo pipefail

rounds=${1:-3}
if [[ ! "$rounds" =~ ^[0-9]+$ ]] || (( 10#$rounds < 3 )); then
    echo "Provide at least three rounds" >&2
    exit 2
fi

root=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
scratch=$(cd "$scratch" && pwd -P)
mkdir -p "$scratch/baseline" "$scratch/fixture/media"

cd "$root"
base=$(git rev-parse 'v2.17.0^{commit}')
candidate=$(git rev-parse HEAD)
dirty=false
if [ -n "$(git status --porcelain)" ]; then
    dirty=true
fi
git archive "$base" | tar -x -C "$scratch/baseline"

# Keep the stdio workload identical. These test-only files replace the
# historical cost test, which measured reads and an eleven-tool baseline.
rm -f "$scratch/baseline/internal/app/cost_test.go"
cp internal/app/cost_test.go internal/app/cost_fixture_test.go internal/app/offline_chrome_test.go "$scratch/baseline/internal/app/"
(
    cd "$scratch/baseline"
    go test -c -trimpath -o "$scratch/baseline.test" ./internal/app
    go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$scratch/baseline-mcp" .
)
go test -c -trimpath -o "$scratch/candidate.test" ./internal/app
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$scratch/candidate-mcp" .

# Generate valid local media without retaining or transmitting any assets.
ffmpeg -nostdin -hide_banner -loglevel error -f lavfi -i color=c=blue:s=32x32 \
    -frames:v 1 -threads 1 "$scratch/fixture/media/image.png"
ffmpeg -nostdin -hide_banner -loglevel error -f lavfi -i color=c=blue:s=32x32:r=25 \
    -t 1 -c:v libx264 -pix_fmt yuv420p -threads 1 "$scratch/fixture/media/video.mp4"

task_failed=0
AI_SOCIAL_COST_BASELINE="$scratch/baseline.test" \
AI_SOCIAL_COST_FIXTURE="$scratch/fixture" \
AI_SOCIAL_COST_OUTPUT="$scratch/measurements.json" \
AI_SOCIAL_COST_RUNS="$rounds" \
    "$scratch/candidate.test" -test.run '^TestPublishCostMatrix$' >&2 || task_failed=$?

resource_failed=0
python3 scripts/measure_mcp.py "$scratch/baseline-mcp" --tools 5 --runs "$rounds" \
    > "$scratch/baseline-resource.json" || resource_failed=$?
python3 scripts/measure_mcp.py "$scratch/candidate-mcp" --tools 5 --runs "$rounds" \
    > "$scratch/candidate-resource.json" || resource_failed=$?

python3 - "$scratch" "$base" "$candidate" "$dirty" <<'PY'
import collections
import json
import os
from pathlib import Path
import statistics
import sys

scratch = Path(sys.argv[1])
report = json.loads((scratch / "measurements.json").read_text())
report["resources"] = {}
for filename, mode in (("baseline", "v2.17.0"), ("candidate", "candidate")):
    resources = json.loads((scratch / f"{filename}-resource.json").read_text())
    del resources["binary"]
    runs = resources["runs"]
    successful = [run for run in runs if "error" not in run]
    for metric in ("startup_ms", "idle_rss_bytes", "idle_cpu_percent"):
        if successful:
            resources["summary"].setdefault("max", {})[metric] = max(run[metric] for run in successful)
    resources["summary"]["first"] = runs[0]
    report["resources"][mode] = resources
report["baseline_revision"], report["candidate_head"] = sys.argv[2:4]
report["candidate_working_tree_has_changes"] = sys.argv[4] == "true"
report["tokenizer"] = None
encoding = None
if os.getenv("AI_SOCIAL_COST_TOKENIZER") == "o200k_base":
    import tiktoken
    encoding = tiktoken.get_encoding("o200k_base")
    report["tokenizer"] = f"tiktoken {tiktoken.__version__} o200k_base"
    report["notes"].append("Tokens are local encoding counts per frame, not model billing. structured and envelope count JSON before JSON-RPC wrapping.")
grouped = collections.defaultdict(list)
for sample in report["samples"]:
    for step in sample["steps"] or []:
        frames = step.pop("frames", [])
        structured = step.pop("structured", "")
        envelope = step.pop("envelope", "")
        if encoding is not None:
            step["wire_tokens"] = sum(len(encoding.encode_ordinary(x)) for x in frames)
            if structured:
                step["structured_tokens"] = len(encoding.encode_ordinary(structured))
                step["envelope_tokens"] = len(encoding.encode_ordinary(envelope))
    if encoding is not None:
        sample["wire_tokens"] = sum(step["wire_tokens"] for step in (sample["steps"] or []))
    grouped[(sample["task"], sample["phase"], sample["mode"])].append(sample)
report["summary"] = []
for (task, phase, mode), samples in grouped.items():
    successes = [s for s in samples if not s.get("failure")]
    metrics = ("calls", "request_bytes", "response_bytes", "elapsed_ms")
    if encoding is not None:
        metrics += ("wire_tokens",)
    report["summary"].append(dict(
        task=task, phase=phase, mode=mode,
        successes=len(successes), failures=len(samples) - len(successes),
        failure_rate=(len(samples) - len(successes)) / len(samples),
        first={k: samples[0][k] for k in metrics},
        max_successful={k: max(s[k] for s in successes) for k in metrics} if successes else {},
        step_errors=sum(bool(step.get("error")) for s in samples for step in (s["steps"] or [])),
        median_successful={k: statistics.median(s[k] for s in successes) for k in metrics} if successes else {},
        median_all={k: statistics.median(s[k] for s in samples) for k in metrics},
        median_tool_calls=statistics.median(
            sum(step["method"] == "tools/call" for step in (s["steps"] or [])) for s in samples
        ),
        median_successful_total_bytes=statistics.median(
            s["request_bytes"] + s["response_bytes"] for s in successes
        ) if successes else None,
    ))
print(json.dumps(report, indent=2, ensure_ascii=False))
PY

exit "$((task_failed || resource_failed))"
