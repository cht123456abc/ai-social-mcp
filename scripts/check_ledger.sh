#!/usr/bin/env bash
# Reopen each fixture in separate builds against the latest SQLite file.
set -euo pipefail
cd "$(dirname "$0")/.."
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
mkdir "$scratch/v216" "$scratch/v217"
git archive 59ee35a | tar -x -C "$scratch/v216"
for fixture in baseline_test.go publication_rollback_test.go; do
    git show "cbc366f:internal/social/$fixture" > "$scratch/v216/internal/social/$fixture"
done
git show '7ecaf24:internal/social/spelling_test.go' | sed 's/social\.Session/social.Driver/g' > "$scratch/v216/internal/social/spelling_test.go"
(cd "$scratch/v216" && go test -c -o "$scratch/v216.test" ./internal/social)
git archive v2.17.0 | tar -x -C "$scratch/v217"
git show '7ecaf24:internal/social/ledger_v217_test.go' |
    sed "s/WHERE intent NOT LIKE/WHERE id NOT LIKE 'key:%' AND intent NOT LIKE/" |
    sed '/assertLedgerV217Status(t, s, f.id, f.slot, f.op, want, receipt)/a\
                if f.key == "image" && phase == "return" {\
                    in.Args["title"]="changed-after-reuse"\
                    if result:=s.Run(t.Context(),in); result.Code!="key_conflict" || p.clicks!=0 {t.Fatal("reused-key rollback",result,p.clicks)}\
                }\
                if f.key == "xhs-video" && phase == "advance" {\
                    in.Platform, in.Key = "xiaohongshu", "cross-profile"\
                    main := publishers[in.Platform]\
                    if result := s.Run(t.Context(), in); !result.Reused || result.ID != f.id || main.clicks != 0 {\
                        t.Fatal("cross-profile replay", result, main.clicks)\
                    }\
                }\
                if f.key == "image" && phase == "advance" {\
                    in.Key=f.key; in.Args=map[string]any{"title":"switch", "video":asset("switch.mp4","switch")}\
                    if result:=s.Run(t.Context(),in); result.Code!="key_conflict" || p.clicks!=0 {t.Fatal("media-switch rollback",result,p.clicks)}\
                }
    ' > "$scratch/v217/internal/social/ledger_v217_test.go"
# Seed the historical delete through the old executable even when the new
# executable performs the v2.16 ledger review. It has no delete action.
{
    cat <<'GO'
package social_test

import (
    "os"
    "path/filepath"
    "testing"

    "github.com/cht123456abc/ai-social-mcp/internal/platforms/xiaohongshu"
    "github.com/cht123456abc/ai-social-mcp/internal/social"
)

GO
    sed -n '/^func TestLedgerV217History/,/^}/p' "$scratch/v217/internal/social/ledger_v217_test.go" |
        sed -e 's/TestLedgerV217History/TestLedgerV216History/' \
            -e 's|filepath.Join(dir, "v217.sqlite")|filepath.Join(dir, "v216-fixture", "tasks.sqlite")|'
} > "$scratch/v217/internal/social/ledger_history_test.go"
(cd "$scratch/v217" && go test -c -o "$scratch/v217.test" ./internal/social)
go test -c -o "$scratch/candidate.test" ./internal/social
export AI_SOCIAL_TEST_LEDGER_DIR
unset AI_SOCIAL_TEST_VISIBILITY AI_SOCIAL_SPELLING AI_SOCIAL_SEED
# Use one fresh ledger per order. The final process reads the database after
# the middle process adds the receipt for the explicitly unsent operation.
for first in v217 candidate; do
    middle=candidate
    if [[ "$first" == candidate ]]; then
        middle=v217
    fi
    echo "Ledger round trip $first -> $middle -> $first"
    AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
    "$scratch/v217.test" -test.run '^TestLedgerV217History$'
    "$scratch/$first.test" -test.run '^TestLedgerV217$/^seed$'
    "$scratch/$middle.test" -test.run '^TestLedgerV217$/^advance$'
    "$scratch/$first.test" -test.run '^TestLedgerV217$/^return$'
done
echo "Ledger compatibility with v2.16.0"
AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
"$scratch/v216.test" -test.run '^TestLedgerV216$/^seed$'
"$scratch/v217.test" -test.run '^TestLedgerV216History$'
"$scratch/candidate.test" -test.run '^TestLedgerV216$/^candidate$'
"$scratch/v216.test" -test.run '^TestLedgerV216$/^rollback$'
AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
"$scratch/candidate.test" -test.run '^TestNewPublicationSeed$'
"$scratch/v216.test" -test.run '^TestLedgerV216$/^candidate$'
"$scratch/v216.test" -test.run '^TestLedgerV216$/^rollback$'
for visibility in '' '公开可见'; do
    AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
    AI_SOCIAL_TEST_VISIBILITY="$visibility" "$scratch/candidate.test" -test.run '^TestPublicImageSeed$'
    for retry in '' '公开可见'; do
        AI_SOCIAL_TEST_VISIBILITY="$retry" "$scratch/v216.test" -test.run '^TestPublicImageRollback$'
    done
done

for spelling in prefix crlf cr combined; do
    AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
    AI_SOCIAL_SPELLING="$spelling" AI_SOCIAL_SEED=1 "$scratch/v216.test" -test.run '^TestImageSpellingV2$'
    "$scratch/candidate.test" -test.run '^TestImageSpellingCandidate$'
    AI_SOCIAL_TEST_LEDGER_DIR=$(mktemp -d "$scratch/ledger.XXXXXX")
    AI_SOCIAL_SEED=1 "$scratch/candidate.test" -test.run '^TestImageSpellingCandidate$'
    AI_SOCIAL_SPELLING="$spelling" "$scratch/v216.test" -test.run '^TestImageSpellingV2$'
done
