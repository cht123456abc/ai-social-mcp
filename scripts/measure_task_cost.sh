#!/usr/bin/env bash
# Measure the local publication workflow using isolated fixtures.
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
mkdir -p "$scratch/fixture/media"

cd "$root"
go test -c -trimpath -o "$scratch/candidate.test" ./internal/app
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$scratch/candidate-mcp" .

# Generate valid local media without retaining or transmitting any assets.
ffmpeg -nostdin -hide_banner -loglevel error -f lavfi -i color=c=blue:s=32x32 \
    -frames:v 1 -threads 1 "$scratch/fixture/media/image.png"
ffmpeg -nostdin -hide_banner -loglevel error -f lavfi -i color=c=blue:s=32x32:r=25 \
    -t 1 -c:v libx264 -pix_fmt yuv420p -threads 1 "$scratch/fixture/media/video.mp4"

task_failed=0
AI_SOCIAL_COST_FIXTURE="$scratch/fixture" \
AI_SOCIAL_COST_OUTPUT="$scratch/measurements.json" \
AI_SOCIAL_COST_RUNS="$rounds" \
    "$scratch/candidate.test" -test.run '^TestPublishCostMatrix$' >&2 || task_failed=$?

resource_failed=0
python3 scripts/measure_mcp.py "$scratch/candidate-mcp" --runs "$rounds" \
    > "$scratch/candidate-resource.json" || resource_failed=$?

python3 - "$scratch" <<'PY'
import collections
import json
import os
from pathlib import Path
import statistics
import sys

scratch = Path(sys.argv[1])
report = json.loads((scratch / "measurements.json").read_text())
resources = json.loads((scratch / "candidate-resource.json").read_text())
del resources["binary"]
report["resources"] = resources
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
    grouped[(sample["task"], sample["phase"])].append(sample)
report["summary"] = []
for (task, phase), samples in grouped.items():
    successes = [s for s in samples if not s.get("failure")]
    metrics = ("calls", "request_bytes", "response_bytes", "elapsed_ms")
    if encoding is not None:
        metrics += ("wire_tokens",)
    report["summary"].append(dict(
        task=task, phase=phase,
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
