#!/bin/sh
# Port of verify-service.ps1 for Unix shells. Verifies templates/service as an
# independent module against the local source, or its declared version with --pinned-build.
set -eu
case "$#:$*" in
    0:) pinned=false ;;
    1:--pinned-build) pinned=true ;;
    *) echo 'Usage: verify-service.sh [--pinned-build]' >&2; exit 2 ;;
esac
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
selected=$(GOWORK=off go -C "$repo_root" env GOROOT)
export PATH="$selected/bin:$PATH"
temp_root=${TMPDIR:-/tmp}
work_dir=$temp_root/go-frame-service-$(date +%s)-$$
# Isolate the template build the same way the PowerShell version does: no
# workspace, no proxy, no toolchain downloads, a private build cache.
frame_go() {
    GOFLAGS=-p=1 GOMAXPROCS=2 GOCACHE="$temp_root/go-frame-enterprise-cache" \
        GOWORK=off GOPROXY=off GOSUMDB=off GONOPROXY=none GOTOOLCHAIN=local \
        go "$@"
}
cleanup() {
    [ -d "$work_dir" ] || return 0
    resolved=$(CDPATH= cd -- "$work_dir" && pwd)
    case "$resolved" in
        "$temp_root"/go-frame-service-*) rm -rf -- "$resolved" ;;
        *) echo 'Refusing cleanup outside the owned temporary service directory.' >&2 ;;
    esac
}
GOWORK=off go -C "$repo_root" run ./cmd/frame new --dir "$temp_root" --module example.org/verified "$(basename "$work_dir")"
trap cleanup EXIT HUP INT TERM
cd -- "$work_dir"
export GOWORK=off
# Verification only: the source template never receives a local replace.
if [ "$pinned" = true ]; then
    module=github.com/maxtanforge/go-frame
    expected=$(awk -v mod="$module" '$1 == "require" && $2 == mod { print $3 } $1 == mod { print $2 }' go.mod)
    [ -n "$expected" ] || { echo 'Template has no framework version.' >&2; exit 1; }
    # Warm the version metadata needed by offline go list as well as the source.
    go mod download "$module@$expected"
else
    frame_go mod edit "-replace=github.com/maxtanforge/go-frame=$repo_root"
    go -C "$repo_root" run ./cmd/frame module --dir "$work_dir" orders
    go -C "$repo_root" run ./cmd/frame module --dir "$work_dir" --style domain customers
    go -C "$repo_root" run ./cmd/frame module --dir "$work_dir" --style domain --patch products
fi
# Warm the dependency graph (test deps of dependencies included) with the
# default environment; every verification step below still runs offline.
go mod tidy
frame_go mod tidy
if [ "$pinned" = true ]; then
    actual=$(frame_go list -m -f '{{if not .Replace}}{{.Version}}{{end}}' "$module")
    [ "$actual" = "$expected" ] || { echo "Expected $module $expected, resolved $actual." >&2; exit 1; }
    frame_go test ./... -run '^$' -count=1
else
    frame_go test ./... -count=1 -timeout=2m
fi
frame_go vet ./...
frame_go build -buildvcs=false -o service-bin ./cmd/api
if [ "$pinned" = true ]; then
    echo "Template, tests and service binary compiled against $module $expected. Runtime assertions run in workspace mode."
else
    echo 'Service verification passed using the local framework source.'
fi
