#!/usr/bin/env bash
# Reproduce the stage 5 test over the baseline and working tree.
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
mkdir "$scratch/baseline"

cd "$root"
base=$(git rev-parse 59ee35a)
candidate=$(git rev-parse HEAD)
dirty=false
if [ -n "$(git status --porcelain)" ]; then
    dirty=true
fi
git archive "$base" | tar -x -C "$scratch/baseline"

# Reuse the identical stdio fixture against the frozen code. Only the candidate
# registry installation and submit-grant hook depend on newly introduced APIs.
sed -e 's/social\.Session/social.Driver/g' -e '/\/\/ cost: candidate only$/d' \
    -e '/\/\/ cost: candidate submit$/s/c\.Submit(ctx, commit)/commit()/' \
    internal/app/cost_test.go > "$scratch/baseline/internal/app/cost_test.go"
(
    cd "$scratch/baseline"
    go test -c -trimpath -o "$scratch/baseline.test" ./internal/app
)
go test -c -trimpath -o "$scratch/candidate.test" ./internal/app
AI_SOCIAL_COST_BASELINE="$scratch/baseline.test" \
AI_SOCIAL_COST_OUTPUT="$scratch/measurements.json" \
AI_SOCIAL_COST_RUNS="$rounds" \
    "$scratch/candidate.test" -test.run '^TestCostTaskComparison$' >&2

python3 - "$scratch/measurements.json" "$base" "$candidate" "$dirty" <<'PY'
import collections
import json
import os
import statistics
import sys

with open(sys.argv[1]) as f:
    report = json.load(f)
report["baseline_revision"], report["candidate_head"] = sys.argv[2:4]
report["candidate_working_tree_has_changes"] = sys.argv[4] == "true"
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
