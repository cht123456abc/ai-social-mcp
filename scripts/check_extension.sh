#!/usr/bin/env bash
# Build and test each extension change on an isolated copy and one synthetic ledger.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
mkdir -p "$scratch/source/internal" "$scratch/data"
cp go.mod go.sum main.go "$scratch/source/"
# Exclude every platform implementation, including the shared editors.
mkdir "$scratch/source/internal/platforms"
cp -R internal/app internal/media internal/browser internal/social internal/testutil "$scratch/source/internal/"
cd "$scratch/source"
registry=internal/platforms/registry.go
site=internal/platforms/community
cat > "$registry" <<'GO'
package platforms

import "github.com/cht123456abc/ai-social-mcp/internal/social"

func Registry() []social.Platform { return nil }
GO
cp "$registry" "$scratch/empty.go"
# Build the normal entry first. Only then substitute an offline browser.
go build -o "$scratch/stock-empty" .
cp "$root/scripts/testdata/extension_fixture.go.txt" internal/app/extension_fixture.go
sed 's/app.Run()/app.RunExtensionFixture()/' "$root/main.go" > main.go
go build -o "$scratch/empty" .

start=$(python3 -c 'import time; print(time.monotonic())')
mkdir -p "$site"
cat > "$site/platform.go" <<'GO'
package community

import (
	"context"
	"path"

	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

const home = "https://community.example/"

func Platform() social.Platform {
	return social.Platform{Name: "community", Home: home, Capabilities: []social.Capability{
		social.Read("community.rules", "Read the community rules route.", social.Public, func(struct{}) error { return nil }, rules),
	}}
}

func rules(_ context.Context, v social.View, _ struct{}) social.Result {
	page, err := v.Page.Info()
	if err != nil {
		return social.PageError()
	}
	return social.DataResult("", map[string]any{"section": path.Base(page.URL)})
}
GO
cat > "$registry" <<'GO'
package platforms

import (
	"github.com/cht123456abc/ai-social-mcp/internal/platforms/community"
	"github.com/cht123456abc/ai-social-mcp/internal/social"
)

func Registry() []social.Platform { return []social.Platform{community.Platform()} }
GO
go build -o "$scratch/first" .
cp "$site/platform.go" "$scratch/first.go"
cp "$registry" "$scratch/registered.go"
first_elapsed=$(python3 -c 'import sys,time; print(round(time.monotonic()-float(sys.argv[1]),3))' "$start")

start=$(python3 -c 'import time; print(time.monotonic())')
python3 - "$site/platform.go" <<'PY'
from pathlib import Path
import sys
p = Path(sys.argv[1])
text = p.read_text().replace('\n\t}}', '''
		social.Read("community.origin", "Read the community origin.", social.Public, func(struct{}) error { return nil }, origin),
	}}''')
text += '''
func origin(_ context.Context, v social.View, _ struct{}) social.Result {
	page, err := v.Page.Info()
	if err != nil {
		return social.PageError()
	}
	return social.DataResult("", map[string]any{"same_origin": page.URL == home+"rules"})
}
'''
p.write_text(text)
PY
go build -o "$scratch/second" .
cp "$site/platform.go" "$scratch/second.go"
second_elapsed=$(python3 -c 'import sys,time; print(round(time.monotonic()-float(sys.argv[1]),3))' "$start")

# Reproduce a stale route check in one capability, then rebuild the fixed site.
sed '/func rules(/,/^}/s/if err != nil {/if err != nil || path.Base(page.URL) != "old-rules" {/' "$scratch/second.go" > "$site/platform.go"
go build -o "$scratch/stale" .

# Change the first result in place, keeping the sibling and registration intact.
sed 's/"section": path.Base(page.URL)/"section": path.Base(page.URL), "revision": 2/' "$scratch/second.go" > "$site/platform.go"
go build -o "$scratch/modified" .

# Remove rules while leaving origin callable, then remove the entire platform.
python3 - "$site/platform.go" <<'PY'
from pathlib import Path
import sys
p = Path(sys.argv[1])
text = p.read_text().replace('\n\t"path"\n', '\n')
text = '\n'.join(line for line in text.split('\n') if '"community.rules"' not in line)
start, end = text.index('func rules('), text.index('func origin(')
p.write_text(text[:start] + text[end:])
PY
go build -o "$scratch/removed-one" .
cp "$scratch/empty.go" "$registry"
rm -r "$site"
go build -o "$scratch/removed-all" .

# Reapply the first source change to the withdrawn build and compile again.
mkdir "$site"
cp "$scratch/first.go" "$site/platform.go"
cp "$scratch/registered.go" "$registry"
go build -o "$scratch/restored" .

python3 "$root/scripts/testdata/check_extension.py" "$scratch" "$first_elapsed" "$second_elapsed"
