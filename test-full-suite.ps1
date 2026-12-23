param(
    [switch]$Worker,
    [switch]$Status,
    [string]$RepoRoot,
    [string]$BuildRoot
)

$ErrorActionPreference = 'Stop'

if (-not $RepoRoot) {
    $RepoRoot = (& git rev-parse --show-toplevel 2>$null)
    if ($LASTEXITCODE -ne 0 -or -not $RepoRoot) {
        throw 'Run this script from inside the go-vba checkout.'
    }
}
$RepoRoot = [System.IO.Path]::GetFullPath($RepoRoot)
if (-not $BuildRoot) {
    $volume = Get-PSDrive -PSProvider FileSystem |
        Where-Object { $_.Free -ge 4GB } |
        Sort-Object -Property Free -Descending |
        Select-Object -First 1
    if (-not $volume) { throw 'No filesystem volume has at least 4 GiB free.' }
    $BuildRoot = Join-Path $volume.Root 'go-vba-build'
}
New-Item -ItemType Directory -Force -Path $BuildRoot | Out-Null
$logFile = Join-Path $BuildRoot 'full-suite.log'
$pidFile = Join-Path $BuildRoot 'full-suite.pid'
$exitFile = Join-Path $BuildRoot 'full-suite.exit'

if ($Worker) {
    Set-Location $RepoRoot
    $env:TEMP = Join-Path $BuildRoot 'tmp'
    $env:TMP = $env:TEMP
    $env:GOTMPDIR = $env:TEMP
    $env:GOCACHE = Join-Path $BuildRoot 'gocache'
    New-Item -ItemType Directory -Force -Path $env:TEMP, $env:GOCACHE | Out-Null
    @(
        "Started: $(Get-Date -Format o)",
        "Repository: $RepoRoot",
        "HEAD: $(& git rev-parse HEAD)",
        "Go: $(& go version)",
        "TEMP: $env:TEMP",
        "GOCACHE: $env:GOCACHE",
        'Command: go test ./... -count=1 -v -timeout 300s',
        '--- test output ---'
    ) | Set-Content -LiteralPath $logFile -Encoding UTF8
    & go test ./... -count=1 -v -timeout 300s 2>&1 |
        Out-File -LiteralPath $logFile -Append -Encoding UTF8
    $code = $LASTEXITCODE
    @(
        '',
        "Finished: $(Get-Date -Format o)",
        "Exit code: $code"
    ) | Out-File -LiteralPath $logFile -Append -Encoding UTF8
    [System.IO.File]::WriteAllText($exitFile, [string]$code)
    exit $code
}

if ($Status) {
    if (-not (Test-Path -LiteralPath $pidFile)) {
        Write-Host 'No full-suite run has been started.'
        exit 1
    }
    $runPid = [int](Get-Content -LiteralPath $pidFile -Raw)
    if (Test-Path -LiteralPath $exitFile) {
        $code = Get-Content -LiteralPath $exitFile -Raw
        Write-Host "Finished. Go test exit code: $code"
    } elseif (Get-Process -Id $runPid -ErrorAction SilentlyContinue) {
        Write-Host "Still running. PID: $runPid"
    } else {
        Write-Host "Worker process $runPid is no longer running and did not write an exit code."
    }
    Write-Host "Log: $logFile"
    if (Test-Path -LiteralPath $logFile) {
        Get-Content -LiteralPath $logFile -Tail 40
    }
    exit 0
}

if ((& git -C $RepoRoot branch --show-current).Trim() -ne 'main') {
    throw 'Expected the main branch.'
}
if ((& git -C $RepoRoot status --porcelain).Length -ne 0) {
    throw 'Working tree must be clean before starting the full-suite run.'
}
if (Test-Path -LiteralPath $pidFile) {
    $oldPid = [int](Get-Content -LiteralPath $pidFile -Raw)
    if (Get-Process -Id $oldPid -ErrorAction SilentlyContinue) {
        throw "A full-suite worker is already running (PID $oldPid). Use -Status to inspect it."
    }
}
Remove-Item -LiteralPath $exitFile -Force -ErrorAction SilentlyContinue
$quotedScript = '"' + $PSCommandPath.Replace('"', '`"') + '"'
$quotedRoot = '"' + $RepoRoot.Replace('"', '`"') + '"'
$quotedBuild = '"' + $BuildRoot.Replace('"', '`"') + '"'
$arguments = "-NoProfile -ExecutionPolicy Bypass -File $quotedScript -Worker -RepoRoot $quotedRoot -BuildRoot $quotedBuild"
$hostExecutable = (Get-Process -Id $PID).Path
$child = Start-Process -FilePath $hostExecutable -ArgumentList $arguments -WorkingDirectory $RepoRoot -WindowStyle Hidden -PassThru
[System.IO.File]::WriteAllText($pidFile, [string]$child.Id)
Write-Host "Started full Go test suite in background. PID: $($child.Id)"
Write-Host "Log: $logFile"
Write-Host 'Check progress with: powershell -NoProfile -ExecutionPolicy Bypass -File .\test-full-suite.ps1 -Status'
