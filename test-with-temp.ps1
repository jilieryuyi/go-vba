$ErrorActionPreference = 'Stop'

# Run from the repository root so the test command targets this checkout.
$repoRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $repoRoot

$minimumFreeBytes = 8GB
$volume = Get-PSDrive -PSProvider FileSystem |
    Where-Object { $_.Free -ge $minimumFreeBytes } |
    Sort-Object -Property Free -Descending |
    Select-Object -First 1

if (-not $volume) {
    Write-Host 'No filesystem volume has the required 8 GiB free.'
    Get-PSDrive -PSProvider FileSystem |
        Format-Table -AutoSize Name, Root, Free, Used
    throw 'Free disk space, then rerun this script.'
}

$buildRoot = Join-Path $volume.Root 'go-vba-build'
$tempDir = Join-Path $buildRoot 'tmp'
$cacheDir = Join-Path $buildRoot 'gocache'
New-Item -ItemType Directory -Force -Path $tempDir, $cacheDir |
    Out-Null

$env:TEMP = $tempDir
$env:TMP = $tempDir
$env:GOTMPDIR = $tempDir
$env:GOCACHE = $cacheDir

Write-Host "Selected volume: $($volume.Root)"
Write-Host "Free bytes before test: $($volume.Free)"
Write-Host "TEMP=$env:TEMP"
Write-Host "TMP=$env:TMP"
Write-Host "GOTMPDIR=$env:GOTMPDIR"
Write-Host "GOCACHE=$(go env GOCACHE)"
Write-Host "go env GOTMPDIR=$(go env GOTMPDIR)"
Write-Host 'Running serialized package tests to limit concurrent build artifacts...'

# Preserve the test exit code for shells and automation.
go test -p 1 ./... -count=1 -v -timeout 10s
$testExitCode = $LASTEXITCODE

Write-Host 'Filesystem space after test:'
Get-PSDrive -PSProvider FileSystem |
    Format-Table -AutoSize Name, Root, Free, Used

exit $testExitCode
