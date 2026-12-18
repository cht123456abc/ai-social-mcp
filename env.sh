# 在项目根目录执行 . ./env.sh
export GOROOT="$PWD/.local/go" GOPATH="$PWD/.local/gopath" GOCACHE="$PWD/.local/cache" GOMODCACHE="$PWD/.local/gopath/pkg/mod"
export GOENV=off GOTOOLCHAIN=local GOTELEMETRY=off GOWORK=off
export TMPDIR="$PWD/.local/tmp" GOTMPDIR="$PWD/.local/tmp" XDG_CONFIG_HOME="$PWD/.local/config" XDG_CACHE_HOME="$PWD/.local/cache"
export PATH="$GOROOT/bin:$PATH"
mkdir -p "$TMPDIR" "$GOCACHE" "$XDG_CONFIG_HOME"
