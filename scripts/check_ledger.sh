#!/usr/bin/env bash
# Build both versions against the same v2 fixture. Never rewind SQLite on rollback.
set -euo pipefail
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
mkdir "$scratch/v2"
git archive 59ee35a | tar -x -C "$scratch/v2"
for fixture in baseline_test.go publication_rollback_test.go; do
    git show "cbc366f:internal/social/$fixture" > "$scratch/v2/internal/social/$fixture"
done
(cd "$scratch/v2" && go test -c -o "$scratch/old" ./internal/social)
go test -c -o "$scratch/new" ./internal/social
export AI_SOCIAL_TEST_LEDGER_DIR
AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
"$scratch/old" -test.run '^TestLedgerV216$/^seed$'
"$scratch/new" -test.run '^TestLedgerV216$/^candidate$'
"$scratch/old" -test.run '^TestLedgerV216$/^rollback$'
AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
"$scratch/new" -test.run '^TestNewPublicationSeed$'
"$scratch/old" -test.run '^TestLedgerV216$/^candidate$'
"$scratch/old" -test.run '^TestLedgerV216$/^rollback$'
for visibility in '' '公开可见'; do
    AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
    AI_SOCIAL_TEST_VISIBILITY="$visibility" "$scratch/new" -test.run '^TestPublicImageSeed$'
    for retry in '' '公开可见'; do
        AI_SOCIAL_TEST_VISIBILITY="$retry" "$scratch/old" -test.run '^TestPublicImageRollback$'
    done
done
