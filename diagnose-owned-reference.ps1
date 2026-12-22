$ErrorActionPreference = 'Stop'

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

$pattern = '^(TestAutomationOwnedReferenceRetryCleanupPreservesReentrantPendingOwner|TestAutomationOwnedReferenceStageBatchRetainsNestedCloneRollbackCleanup|TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases)$'
go test -p 1 ./internal/runtime -run $pattern -count=1 -v -timeout 30s 2>&1 |
    Tee-Object -FilePath $logFile
$testExitCode = $LASTEXITCODE

Write-Host 'Filesystem space after test:'
Get-PSDrive -PSProvider FileSystem |
    Format-Table -AutoSize Name, Root, Free, Used

exit $testExitCode
