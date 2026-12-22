$ErrorActionPreference = 'Stop'

# Verify that diagnostics run against the exact current origin/main revision.
$repoRoot = (& git rev-parse --show-toplevel 2>$null)
if ($LASTEXITCODE -ne 0 -or -not $repoRoot) {
    throw 'Run this script from inside the go-vba Git checkout.'
}
Set-Location $repoRoot
$branch = (& git branch --show-current).Trim()
if ($LASTEXITCODE -ne 0 -or $branch -ne 'main') {
    throw "Expected branch 'main', found '$branch'."
}

git fetch origin main
if ($LASTEXITCODE -ne 0) {
    throw 'git fetch origin main failed.'
}
$head = (& git rev-parse HEAD).Trim()
$remoteHead = (& git rev-parse refs/remotes/origin/main).Trim()
Write-Host "Repository: $repoRoot"
Write-Host "Branch: $branch"
Write-Host "HEAD: $head"
Write-Host "origin/main: $remoteHead"
Write-Host 'Working tree status:'
git status --short
if ($head -ne $remoteHead) {
    throw "Checkout is not synchronized with origin/main. Run 'git pull --ff-only origin main' and rerun this script."
}
if ((git status --porcelain).Length -ne 0) {
    throw 'Working tree is not clean; commit or stash local changes before running diagnostics.'
}

$minimumFreeBytes = 8GB
$volume = Get-PSDrive -PSProvider FileSystem |
    Where-Object { $_.Free -ge $minimumFreeBytes } |
    Sort-Object -Property Free -Descending |
    Select-Object -First 1

if (-not $volume) {
    Get-PSDrive -PSProvider FileSystem |
        Format-Table -AutoSize Name, Root, Free, Used
    throw 'No filesystem volume has at least 8 GiB free.'
}

$buildRoot = Join-Path $volume.Root 'go-vba-build'
$tempDir = Join-Path $buildRoot 'tmp'
$cacheDir = Join-Path $buildRoot 'gocache'
$logFile = Join-Path $buildRoot 'owned-reference-diagnostic.log'
New-Item -ItemType Directory -Force -Path $tempDir, $cacheDir |
    Out-Null

$env:TEMP = $tempDir
$env:TMP = $tempDir
$env:GOTMPDIR = $tempDir
$env:GOCACHE = $cacheDir
$env:GOTRACEBACK = 'all'

Write-Host "Selected volume: $($volume.Root)"
Write-Host "Free bytes before test: $($volume.Free)"
Write-Host "TEMP=$env:TEMP"
Write-Host "TMP=$env:TMP"
Write-Host "GOTMPDIR=$(go env GOTMPDIR)"
Write-Host "GOCACHE=$(go env GOCACHE)"
Write-Host "Full diagnostic log: $logFile"

$pattern = '^(TestAutomationOwnedReferenceCellWriteRejectedValueCleanupCanBeRetried|TestAutomationOwnedReferenceRetryCleanupStatusReportsReentrantWork|TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight|TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass|TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases)
go test -p 1 ./internal/runtime -run $pattern -count=1 -v -timeout 60s 2>&1 |
    Tee-Object -FilePath $logFile
$testExitCode = $LASTEXITCODE

Write-Host 'Filesystem space after test:'
Get-PSDrive -PSProvider FileSystem |
    Format-Table -AutoSize Name, Root, Free, Used

exit $testExitCode

go test -p 1 ./internal/runtime -run $pattern -count=1 -v -timeout 60s 2>&1 |
    Tee-Object -FilePath $logFile
$testExitCode = $LASTEXITCODE

Write-Host 'Filesystem space after test:'
Get-PSDrive -PSProvider FileSystem |
    Format-Table -AutoSize Name, Root, Free, Used

exit $testExitCode
