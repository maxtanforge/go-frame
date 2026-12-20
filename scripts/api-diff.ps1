[CmdletBinding()]
param([string]$Base='v0.2.7',[string]$ApiDiff='apidiff',[string]$OutputDirectory,[switch]$CheckLibrary)
$ErrorActionPreference='Stop'
$repo=Split-Path -Parent $PSScriptRoot
$oldWork=$env:GOWORK
Push-Location $repo
try {
    $env:GOWORK='off'
    $commit=git rev-parse --verify --end-of-options "$Base^{commit}"
    if ($LASTEXITCODE -ne 0) { throw 'Unknown base revision' }
    if (!$OutputDirectory) { $OutputDirectory=[IO.Path]::GetTempPath() }
    $dir=Join-Path $OutputDirectory ("frame-api-"+[guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($dir)
    Write-Host "API comparison files in $dir"
    git archive --format=zip --output="$dir/base.zip" $commit
    if ($LASTEXITCODE -ne 0) { throw 'Archive failed' }
    Expand-Archive -LiteralPath "$dir/base.zip" -DestinationPath "$dir/base"
    $module='github.com/maxtanforge/go-frame'
    Push-Location "$dir/base"
    try {
        & $ApiDiff -m -w "$dir/base.api" $module
        if ($LASTEXITCODE -ne 0) { throw 'Base module export failed' }
    } finally { Pop-Location }
    & $ApiDiff -m -w "$dir/current.api" $module
    if ($LASTEXITCODE -ne 0) { throw 'Current module export failed' }
    & $ApiDiff -m "$dir/base.api" "$dir/current.api"
    if ($LASTEXITCODE -ne 0) { throw 'Module comparison failed' }
    if ($CheckLibrary) {
        $changes = @(& $ApiDiff -m -incompatible "$dir/base.api" "$dir/current.api")
        if ($LASTEXITCODE -ne 0) { throw 'Incompatible change extraction failed' }
        # Keep example API changes visible above, but only gate the library.
        $breaking = @($changes | Where-Object {
            $_ -and $_ -notmatch '^Ignoring internal package ' -and
            $_ -notmatch '^- (\./examples/|package github\.com/maxtanforge/go-frame/examples/)'
        })
        if ($breaking.Count) { throw ("Incompatible library API changes from $Base`n" + ($breaking -join "`n")) }
    }
} finally {
    Pop-Location
    $env:GOWORK=$oldWork
}
