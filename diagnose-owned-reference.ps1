$ErrorActionPreference = 'Stop'

# Each regression runs in a fresh Go test process to expose test-order lock leaks.
$repoRoot = (& git rev-parse --show-toplevel 2>$null)
if ($LASTEXITCODE -ne 0 -or -not $repoRoot) { throw 'Run inside the go-vba checkout.' }
Set-Location $repoRoot
$branch = (& git branch --show-current).Trim()
if ($LASTEXITCODE -ne 0 -or $branch -ne 'main') { throw "Expected branch main, found '$branch'." }
git fetch origin main
if ($LASTEXITCODE -ne 0) { throw 'git fetch origin main failed.' }
$head = (& git rev-parse HEAD).Trim()
$remoteHead = (& git rev-parse refs/remotes/origin/main).Trim()
Write-Host "HEAD: $head"
Write-Host "origin/main: $remoteHead"
git status --short
if ($head -ne $remoteHead) { throw 'Checkout differs from origin/main; run git pull --ff-only origin main.' }
if ((git status --porcelain).Length -ne 0) { throw 'Working tree is not clean.' }

$minimumFreeBytes = 8GB
$volume = Get-PSDrive -PSProvider FileSystem | Where-Object { $_.Free -ge $minimumFreeBytes } | Sort-Object -Property Free -Descending | Select-Object -First 1
if (-not $volume) { throw 'No filesystem volume has at least 8 GiB free.' }
$buildRoot = Join-Path $volume.Root 'go-vba-build'
$tempDir = Join-Path $buildRoot 'tmp'
$cacheDir = Join-Path $buildRoot 'gocache'
$logFile = Join-Path $buildRoot 'owned-reference-diagnostic.log'
New-Item -ItemType Directory -Force -Path $tempDir, $cacheDir | Out-Null
$env:TEMP = $tempDir
$env:TMP = $tempDir
$env:GOTMPDIR = $tempDir
$env:GOCACHE = $cacheDir
$env:GOTRACEBACK = 'all'
Write-Host "Full diagnostic log: $logFile"
@(
    "Diagnostic HEAD: $head",
    "Selected build volume: $($volume.Name) ($($volume.Root))",
    "Free space before tests: $([math]::Round($volume.Free / 1GB, 2)) GiB",
    "TEMP: $env:TEMP",
    "TMP: $env:TMP",
    "GOTMPDIR: $env:GOTMPDIR",
    "GOCACHE: $env:GOCACHE",
    "GOTRACEBACK: $env:GOTRACEBACK"
) | Tee-Object -FilePath $logFile
'===== Go toolchain =====' | Tee-Object -FilePath $logFile -Append
& go version 2>&1 | Tee-Object -FilePath $logFile -Append
& go env GOCACHE GOTMPDIR GOTOOLCHAIN 2>&1 | Tee-Object -FilePath $logFile -Append
Get-PSDrive -PSProvider FileSystem | Format-Table -AutoSize Name, Root, Free, Used | Out-String | Tee-Object -FilePath $logFile -Append

$tests = @(
    'TestAutomationOwnedReferenceConcurrentRetryCleanupProcessesReentrantPendingWithoutLoss',
    'TestAutomationOwnedReferenceWriteRejectedAfterCloseRetriesCandidateCleanup',
    'TestAutomationOwnedReferenceCellWriteRejectedValueCleanupCanBeRetried',
    'TestAutomationOwnedReferenceRetryCleanupStatusReportsReentrantWork',
    'TestAutomationOwnedReferenceRetryCleanupStatusIsReentrantAndNonBlocking',
    'TestAutomationOwnedReferenceRollbackDuringConcurrentStageBatches',
    'TestAutomationOwnedReferenceTransactionRollbackReleaseCanReenter',
    'TestAutomationOwnedReferenceStageBatchRetainsCleanupPanicWhilePeerBatchIsInFlight',
    'TestAutomationOwnedReferenceStageBatchQueuesCloneCleanupDuringAnotherCleanupPass',
    'TestAutomationOwnedReferenceLifecycleStatusRetainsReentrantRetryIncompleteState',
    'TestAutomationOwnedValueRetriesRejectedReplacementWithoutClosingCurrentValue',
    'TestAutomationOwnedReferenceBeginRetainsNestedCloneRollbackFailure',
    'TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases',
    'TestAutomationOwnedValueReplaceRetainsCleanupWhenOwnerClosesBeforeEnqueue',
    'TestAutomationOwnedReferenceLifecycleStatusIncludesImmediateReentrantCleanup',
    'TestAutomationResourceScopeRetryAfterIndependentCloseDrainsStaleError',
    'TestAutomationOwnedReferenceRetryCleanupDeduplicatesImmediateQueueMirror'
)
$failed = @()
foreach ($testName in $tests) {
    "===== $testName (fresh process) =====" | Tee-Object -FilePath $logFile -Append
    & go test -p 1 ./internal/runtime -run "^$testName$" -count=1 -v -timeout 30s 2>&1 | Tee-Object -FilePath $logFile -Append
    $testExitCode = $LASTEXITCODE
    if ($testExitCode -ne 0) {
        $failed += $testName
        "RESULT: FAIL (exit $testExitCode)" | Tee-Object -FilePath $logFile -Append
    } else {
        'RESULT: PASS' | Tee-Object -FilePath $logFile -Append
    }
}

# Re-run the same focused set in one process after isolated runs. This exposes
# cross-test goroutine/lock contamination that isolated processes cannot reproduce.
if ($failed.Count -eq 0) {
    $combinedPattern = '^(' + ($tests -join '|') + ')$'
    '===== focused regressions (shared process / test-order check) =====' | Tee-Object -FilePath $logFile -Append
    & go test -p 1 ./internal/runtime -run $combinedPattern -count=1 -v -timeout 60s 2>&1 | Tee-Object -FilePath $logFile -Append
    $combinedExitCode = $LASTEXITCODE
    if ($combinedExitCode -ne 0) {
        $failed += 'combined focused run (possible cross-test contamination)'
        'RESULT: COMBINED FAIL' | Tee-Object -FilePath $logFile -Append
    } else {
        'RESULT: COMBINED PASS' | Tee-Object -FilePath $logFile -Append
    }
}

'===== filesystem capacity after focused tests =====' | Tee-Object -FilePath $logFile -Append
Get-PSDrive -PSProvider FileSystem | Format-Table -AutoSize Name, Root, Free, Used | Out-String | Tee-Object -FilePath $logFile -Append
if ($failed.Count -ne 0) { Write-Host "Failed tests: $($failed -join ', ')"; exit 1 }
Write-Host 'All focused tests passed in isolated and shared processes.'
exit 0
