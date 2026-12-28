[CmdletBinding()]
param([switch]$PinnedBuild)

$ErrorActionPreference = 'Stop'
$repoRoot = [IO.Path]::GetFullPath((Split-Path -Parent $PSScriptRoot))
$tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath())
$workDir = Join-Path $tempRoot ('go-frame-service-' + [Guid]::NewGuid().ToString('N'))
$oldFlags, $oldProcs, $oldCache = $env:GOFLAGS, $env:GOMAXPROCS, $env:GOCACHE
$oldWork, $oldProxy, $oldSumDB = $env:GOWORK, $env:GOPROXY, $env:GOSUMDB
$oldNoProxy, $oldToolchain = $env:GONOPROXY, $env:GOTOOLCHAIN
$oldPath = $env:Path
$pushed = $false
try {
    $env:GOWORK = 'off'
    # Keep offline subprocesses on the toolchain selected by the root module.
    $selected = go -C $repoRoot env GOROOT
    if ($LASTEXITCODE -ne 0 -or -not $selected) { throw 'Cannot select the Go toolchain.' }
    $env:Path = (Join-Path $selected 'bin') + [IO.Path]::PathSeparator + $oldPath
    go -C $repoRoot run ./cmd/frame new --dir $tempRoot --module example.org/verified (Split-Path -Leaf $workDir)
    if ($LASTEXITCODE -ne 0) { throw 'Service generation failed.' }
    Push-Location $workDir
    $pushed = $true
    # Verification only: the source template never receives a local replace.
    if ($PinnedBuild) {
        $module = 'github.com/maxtanforge/go-frame'
        $manifest = go mod edit -json | ConvertFrom-Json
        $expected = ($manifest.Require | Where-Object Path -eq $module).Version
        if (-not $expected) { throw 'Template has no framework version.' }
        # tidy may leave the version metadata needed by offline go list uncached.
        go mod download "$module@$expected"
        if ($LASTEXITCODE -ne 0) { throw 'Pinned framework download failed.' }
    } else {
        go mod edit "-replace=github.com/maxtanforge/go-frame=$repoRoot"
        if ($LASTEXITCODE -ne 0) { throw 'Could not apply verification-only replacement.' }
    }
    if (-not $PinnedBuild) {
        go -C $repoRoot run ./cmd/frame module --dir $workDir orders
        if ($LASTEXITCODE -ne 0) { throw 'CRUD module generation failed.' }
        go -C $repoRoot run ./cmd/frame module --dir $workDir --style domain customers
        if ($LASTEXITCODE -ne 0) { throw 'Domain module generation failed.' }
        go -C $repoRoot run ./cmd/frame module --dir $workDir --style domain --patch products
        if ($LASTEXITCODE -ne 0) { throw 'PATCH module generation failed.' }
    }
    # Warm the dependency graph (test deps of dependencies included) with the
    # default environment; every verification step below still runs offline.
    go mod tidy
    if ($LASTEXITCODE -ne 0) { throw 'Dependency graph warm-up failed.' }
    $env:GOFLAGS = '-p=1'
    $env:GOMAXPROCS = '2'
    $env:GOCACHE = Join-Path $tempRoot 'go-frame-enterprise-cache'
    $env:GOPROXY = 'off'
    $env:GOSUMDB = 'off'
    $env:GONOPROXY = 'none'
    $env:GOTOOLCHAIN = 'local'
    go mod tidy
    if ($LASTEXITCODE -ne 0) { throw 'Service dependency resolution failed.' }
    if ($PinnedBuild) {
        $actual = go list -m -f '{{if not .Replace}}{{.Version}}{{end}}' $module
        if ($LASTEXITCODE -ne 0 -or $actual -ne $expected) { throw "Expected $module $expected, resolved $actual." }
        go test ./... -run '^$' -count=1
        if ($LASTEXITCODE -ne 0) { throw 'Pinned template test compilation failed.' }
    } else {
        go test ./... -count=1 -timeout=2m
        if ($LASTEXITCODE -ne 0) { throw 'Service tests failed.' }
    }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'Service vet failed.' }
    go build -buildvcs=false -o service.exe ./cmd/api
    if ($LASTEXITCODE -ne 0) { throw 'Service build failed.' }
    if ($PinnedBuild) {
        Write-Host "Template, tests and service binary compiled against $module $expected. Runtime assertions run in workspace mode."
    } else {
        Write-Host 'Service verification passed using the local framework source.'
    }
} finally {
    $env:Path = $oldPath
    if ($pushed) { Pop-Location }
    $env:GOFLAGS, $env:GOMAXPROCS, $env:GOCACHE = $oldFlags, $oldProcs, $oldCache
    $env:GOWORK, $env:GOPROXY, $env:GOSUMDB = $oldWork, $oldProxy, $oldSumDB
    $env:GONOPROXY, $env:GOTOOLCHAIN = $oldNoProxy, $oldToolchain
    $resolved = [IO.Path]::GetFullPath($workDir)
    if ((Split-Path -Parent $resolved).TrimEnd('\') -ne $tempRoot.TrimEnd('\') -or (Split-Path -Leaf $resolved) -notmatch '^go-frame-service-[0-9a-f]{32}$') {
        throw 'Refusing cleanup outside the owned temporary service directory.'
    }
    if ($pushed -and (Test-Path -LiteralPath $resolved)) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
