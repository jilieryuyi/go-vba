[CmdletBinding()]
param(
    [string]$OutputDirectory = (Join-Path ([System.IO.Path]::GetTempPath()) ("go-vba-test-diagnostics-" + (Get-Date -Format "yyyyMMdd-HHmmss"))),
    [string]$GoCacheDirectory = ""
)

# Resolve caller-supplied relative output paths before changing directories.
$OutputDirectory = [System.IO.Path]::GetFullPath($OutputDirectory)

# Always run diagnostics from the checkout containing this script, not from the
# caller's current directory. Otherwise "go list ./..." can inspect the wrong
# module (or fail before producing useful package/test evidence).
$script:RepositoryRoot = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $script:RepositoryRoot

$ErrorActionPreference = "Continue"
$script:StageResults = New-Object System.Collections.Generic.List[object]
New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null

# Use a fresh diagnostic cache so a previously full GOCACHE (for example E:\go-build)
# does not prevent package loading or compilation. Never delete or modify an existing cache.
$script:OriginalGoCache = $env:GOCACHE
$script:SelectedGoCache = $null
$script:GoCacheSelection = "existing"
$script:OwnsSelectedGoCache = $false
if (-not [string]::IsNullOrWhiteSpace($GoCacheDirectory)) {
    $script:GoCacheSelection = "explicit"
    $script:SelectedGoCache = [System.IO.Path]::GetFullPath($GoCacheDirectory)
    New-Item -ItemType Directory -Force -Path $script:SelectedGoCache | Out-Null
} else {
    $cacheDrive = Get-PSDrive -PSProvider FileSystem |
        Where-Object { $null -ne $_.Free -and $_.Free -ge 2GB } |
        Sort-Object -Property Free -Descending |
        Select-Object -First 1
    if ($null -ne $cacheDrive) {
        $script:GoCacheSelection = "automatic"
        $cacheRoot = Join-Path $cacheDrive.Root "go-vba-diagnostic-cache"
        $script:SelectedGoCache = Join-Path $cacheRoot ((Get-Date -Format "yyyyMMdd-HHmmss") + "-" + [guid]::NewGuid().ToString("N"))
        New-Item -ItemType Directory -Force -Path $script:SelectedGoCache | Out-Null
        $script:OwnsSelectedGoCache = Test-Path -LiteralPath $script:SelectedGoCache -PathType Container
    }
}
if (-not [string]::IsNullOrWhiteSpace($script:SelectedGoCache)) {
    $env:GOCACHE = $script:SelectedGoCache
}

function Invoke-ProcessCaptured {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][string]$Executable,
        [Parameter(Mandatory = $true)][string[]]$Arguments
    )

    # Start-Process captures native process streams directly, independently of
    # PowerShell's native-command redirection semantics. Keep this as a second
    # capture path so a discrepancy with Invoke-Captured is itself diagnostic.
    $stdoutPath = Join-Path $OutputDirectory ($Name + ".stdout.log")
    $stderrPath = Join-Path $OutputDirectory ($Name + ".stderr.log")
    $exitPath = Join-Path $OutputDirectory ($Name + ".exit")
    $logPath = Join-Path $OutputDirectory ($Name + ".log")
    $resolved = Get-Command $Executable -All -ErrorAction SilentlyContinue |
        Where-Object { $_.CommandType -eq "Application" -and -not [string]::IsNullOrWhiteSpace($_.Source) } |
        Select-Object -First 1
    $process = $null
    $failure = ""
    if ($null -eq $resolved) {
        $exitCode = 127
        $failure = "Executable could not be resolved to a native file path: $Executable"
        Set-Content -Encoding UTF8 -Path $stdoutPath -Value ""
        Set-Content -Encoding UTF8 -Path $stderrPath -Value $failure
    } else {
        try {
            Set-Content -Encoding UTF8 -Path $stdoutPath -Value ""
            Set-Content -Encoding UTF8 -Path $stderrPath -Value ""
            $process = Start-Process -FilePath $resolved.Source -ArgumentList $Arguments -NoNewWindow -Wait -PassThru -RedirectStandardOutput $stdoutPath -RedirectStandardError $stderrPath -ErrorAction Stop
            $exitCode = [int]$process.ExitCode
        } catch {
            $exitCode = 1
            $failure = ($_ | Out-String)
            $captured = Get-Content -Raw $stderrPath -ErrorAction SilentlyContinue
            if ([string]::IsNullOrWhiteSpace($captured)) {
                $failure | Set-Content -Encoding UTF8 $stderrPath
            } else {
                ($captured.TrimEnd() + [Environment]::NewLine + "----- PROCESS START/WAIT ERROR -----" + [Environment]::NewLine + $failure) | Set-Content -Encoding UTF8 $stderrPath
            }
        }
    }

    @(
        "EXECUTABLE=$($resolved.Source)"
        "ARGUMENTS=$($Arguments -join ' ')"
        "PROCESS_ID=$(if ($null -ne $process) { $process.Id } else { 'not-started' })"
        "EXIT_CODE=$exitCode"
        "STDOUT_LOG=$stdoutPath"
        "STDERR_LOG=$stderrPath"
        "PROCESS_ERROR=$failure"
    ) | Set-Content -Encoding UTF8 $logPath
    "EXIT_CODE=$exitCode" | Set-Content -Encoding UTF8 $exitPath
    $script:StageResults.Add([pscustomobject]@{ Name = $Name; ExitCode = [int]$exitCode; Stdout = $stdoutPath; Stderr = $stderrPath })
    Write-Host ("{0}: exit {1} (direct process capture; stdout: {2}; stderr: {3})" -f $Name, $exitCode, $stdoutPath, $stderrPath)
}

function Invoke-Captured {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][string]$Executable,
        [Parameter(Mandatory = $true)][string[]]$Arguments
    )

    $logPath = Join-Path $OutputDirectory ($Name + ".log")
    $stdoutPath = Join-Path $OutputDirectory ($Name + ".stdout.log")
    $stderrPath = Join-Path $OutputDirectory ($Name + ".stderr.log")
    $exitPath = Join-Path $OutputDirectory ($Name + ".exit")
    $resolved = Get-Command $Executable -ErrorAction SilentlyContinue

    if ($null -eq $resolved) {
        $exitCode = 127
        $stdoutText = ""
        $stderrText = "ERROR: executable not found on PATH: $Executable"
        Set-Content -Encoding UTF8 -Path $stdoutPath -Value ""
        Set-Content -Encoding UTF8 -Path $stderrPath -Value $stderrText
    } else {
        try {
            Set-Content -Encoding UTF8 -Path $stdoutPath -Value ""
            Set-Content -Encoding UTF8 -Path $stderrPath -Value ""
            $global:LASTEXITCODE = 0
            # Invoke by command name so PowerShell aliases/functions and PATH
            # resolution behave like the user's interactive "go" command.
            & $Executable @Arguments 1> $stdoutPath 2> $stderrPath
            $exitCode = $LASTEXITCODE
            if ($null -eq $exitCode) { $exitCode = 1 }
            $stdoutText = Get-Content -Raw $stdoutPath -ErrorAction SilentlyContinue
            $stderrText = Get-Content -Raw $stderrPath -ErrorAction SilentlyContinue
        } catch {
            # Preserve any native stderr already captured before PowerShell raised
            # an invocation/redirection exception; append the PowerShell error.
            $exitCode = 1
            $stdoutText = Get-Content -Raw $stdoutPath -ErrorAction SilentlyContinue
            $capturedStderr = Get-Content -Raw $stderrPath -ErrorAction SilentlyContinue
            $invocationError = ($_ | Out-String)
            if ([string]::IsNullOrWhiteSpace($capturedStderr)) {
                $stderrText = $invocationError
            } elseif ([string]::IsNullOrWhiteSpace($invocationError)) {
                $stderrText = $capturedStderr
            } else {
                $stderrText = $capturedStderr.TrimEnd() + [Environment]::NewLine +
                    "----- POWERSHELL INVOCATION ERROR -----" + [Environment]::NewLine +
                    $invocationError
            }
            $stderrText | Set-Content -Encoding UTF8 $stderrPath
        }
    }

    @(
        "COMMAND: $Executable [$($resolved.CommandType): $($resolved.Source)] $($Arguments -join ' ')"
        "COMMAND_DEFINITION=$($resolved.Definition)"
        "EXIT_CODE=$exitCode"
        "STDOUT_LOG=$stdoutPath"
        "STDERR_LOG=$stderrPath"
        "----- STDOUT -----"
        $stdoutText
        "----- STDERR -----"
        $stderrText
    ) | Set-Content -Encoding UTF8 $logPath
    "EXIT_CODE=$exitCode" | Set-Content -Encoding UTF8 $exitPath
    $script:StageResults.Add([pscustomobject]@{ Name = $Name; ExitCode = [int]$exitCode; Stdout = $stdoutPath; Stderr = $stderrPath })
    Write-Host ("{0}: exit {1} (stdout: {2}; stderr: {3})" -f $Name, $exitCode, $stdoutPath, $stderrPath)
}

@(
    "DATE=$(Get-Date -Format o)"
    "REPOSITORY_ROOT=$(Get-Location)"
    "POWERSHELL_VERSION=$($PSVersionTable.PSVersion)"
    "POWERSHELL_EDITION=$($PSVersionTable.PSEdition)"
    # Avoid RuntimeInformation type-name shadowing in Windows PowerShell 5.1 (for example, by PSReadLine 2.0).
    # PROCESSOR_ARCHITECTURE describes this PowerShell process; PROCESSOR_ARCHITEW6432, when set,
    # records the native OS architecture for a 32-bit process on 64-bit Windows.
    "PROCESS_ARCHITECTURE=$env:PROCESSOR_ARCHITECTURE"
    "PROCESSOR_ARCHITEW6432=$env:PROCESSOR_ARCHITEW6432"
    "GOCACHE_ORIGINAL=$($script:OriginalGoCache)"
    "GOCACHE_EFFECTIVE=$($env:GOCACHE)"
    "GOCACHE_SELECTION=$($script:GoCacheSelection)"
    "GO_COMMAND_RESOLUTION_BEGIN"
    (Get-Command go -All -ErrorAction SilentlyContinue | Select-Object CommandType,Name,Source,Definition | Format-List | Out-String)
    "GO_COMMAND_RESOLUTION_END"
    "GO_RELATED_ENV_BEGIN"
    "PATH=$env:PATH"
    "PATHEXT=$env:PATHEXT"
    "GOROOT=$env:GOROOT"
    "GOPATH=$env:GOPATH"
    "GOMODCACHE=$env:GOMODCACHE"
    "GOENV=$env:GOENV"
    "GOWORK=$env:GOWORK"
    "GO111MODULE=$env:GO111MODULE"
    "GOFLAGS=$env:GOFLAGS"
    "GOTOOLCHAIN=$env:GOTOOLCHAIN"
    "CGO_ENABLED=$env:CGO_ENABLED"
    "GOPROXY=$env:GOPROXY"
    "GO_RELATED_ENV_END"
    "REPOSITORY_ROOT_RESOLVED=$script:RepositoryRoot"
    "GIT_BRANCH=$(& git branch --show-current 2>&1)"
    "HEAD=$(& git rev-parse HEAD 2>&1)"
    "GIT_STATUS_BEGIN"
    (& git status --short 2>&1)
    "GIT_STATUS_END"
    "FILESYSTEM_DRIVES_BEGIN"
    (Get-PSDrive -PSProvider FileSystem | Select-Object Name,Root,Free,Used | Format-Table -AutoSize | Out-String)
    "FILESYSTEM_DRIVES_END"
) | Set-Content -Encoding UTF8 (Join-Path $OutputDirectory "checkout.log")

# Capture toolchain selection and the complete effective Go environment before
# attempting tests. This makes a missing/old toolchain or bad Go configuration the
# first visible failure instead of allowing a full-suite invocation to obscure it.
Invoke-Captured -Name "go-version" -Executable "go" -Arguments @("version")
Invoke-Captured -Name "go-env" -Executable "go" -Arguments @("env", "GOTOOLCHAIN", "GOTOOLDIR", "GOCACHE", "GOOS", "GOARCH", "GOMOD", "GOPROXY", "GOFLAGS")
Invoke-Captured -Name "go-env-all" -Executable "go" -Arguments @("env", "-json")

# Validate package loading before compiling test binaries.
Invoke-Captured -Name "go-list" -Executable "go" -Arguments @("list", "./...")

# "go test -run ^$" still launches each test binary and runs package
# initialization / TestMain. Use "go test -c" per package instead: it builds
# the test executable without running it, keeping compile failures separate
# from process startup, package initialization, and test execution failures.
Invoke-Captured -Name "compile-package-list" -Executable "go" -Arguments @(
    "list", "-f", "{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}", "./..."
)
$compilePackageListStage = $script:StageResults[$script:StageResults.Count - 1]
if ($compilePackageListStage.ExitCode -eq 0) {
    $compilePackages = @(
        (Get-Content -Raw $compilePackageListStage.Stdout) -split "\r?\n" |
            ForEach-Object { $_.Trim() } |
            Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    )
    $compileIndex = 0
    foreach ($package in $compilePackages) {
        $compileIndex++
        $binaryPath = Join-Path $OutputDirectory ("compile-only-{0:D3}.test" -f $compileIndex)
        Invoke-Captured -Name ("compile-only-{0:D3}" -f $compileIndex) -Executable "go" -Arguments @(
            "test", "-c", "-o", $binaryPath, $package
        )
        Remove-Item -LiteralPath $binaryPath -Force -ErrorAction SilentlyContinue
    }
}

# Do not launch test binaries when package discovery, test-package discovery,
# or any compile-only build has failed. The first failing layer is actionable;
# later stages would only add noise and can mask the original environment error.
$preflightFailures = @($script:StageResults | Where-Object { $_.ExitCode -ne 0 })
if ($preflightFailures.Count -eq 0) {
    # Reproduce the exact reported command immediately after package discovery
    # and compile-only preflight. Do not let an unrelated focused-test failure
    # prevent collection of the primary failure's original-cache evidence.
    $script:DiagnosticGoCache = $env:GOCACHE
    try {
        if ([string]::IsNullOrWhiteSpace($script:OriginalGoCache)) {
            Remove-Item Env:GOCACHE -ErrorAction SilentlyContinue
        } else {
            $env:GOCACHE = $script:OriginalGoCache
        }
        Invoke-Captured -Name "full-test-json-original-cache" -Executable "go" -Arguments @("test", "./...", "-json", "-timeout=300s")
        # A traced replay records the Go build/test commands on stdout/stderr. It
        # helps distinguish a silent wrapper/process failure from a failure that
        # occurs while Go is loading packages or launching test binaries.
        Invoke-Captured -Name "full-test-json-trace-original-cache" -Executable "go" -Arguments @("test", "-x", "./...", "-json", "-timeout=300s")
        # Independently launch the Go executable and redirect native process streams
        # directly, bypassing PowerShell call-operator redirection for comparison.
        Invoke-ProcessCaptured -Name "full-test-json-direct-process" -Executable "go" -Arguments @("test", "./...", "-json", "-timeout=300s")
    } finally {
        if ([string]::IsNullOrWhiteSpace($script:DiagnosticGoCache)) {
            Remove-Item Env:GOCACHE -ErrorAction SilentlyContinue
        } else {
            $env:GOCACHE = $script:DiagnosticGoCache
        }
    }
    # Replay the complete suite using the diagnostic cache that already passed
    # package discovery/compile-only preflight. Comparing this with the original
    # cache runs isolates failures caused by the caller's existing GOCACHE.
    if (-not [string]::IsNullOrWhiteSpace($script:DiagnosticGoCache)) {
        Invoke-Captured -Name "full-test-json-diagnostic-cache" -Executable "go" -Arguments @("test", "./...", "-json", "-timeout=300s")
    }
    Invoke-Captured -Name "paramarray-focused" -Executable "go" -Arguments @("test", "./internal/interpreter", "-run", "^(TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation|TestProcedureParamArrayRejectsNamedFixedArgumentsBeforeEvaluation)$", "-count=1", "-v")
    Invoke-Captured -Name "argument-planner-focused" -Executable "go" -Arguments @("test", "./internal/interpreter", "-run", "^(TestPlanHostProcedureArgumentPositionsSharesProcedureRules|TestSourceAndHostArgumentPlanningStayInLockstep)$", "-count=1", "-v")
    Invoke-Captured -Name "interpreter-package" -Executable "go" -Arguments @("test", "./internal/interpreter", "-count=1")
    Invoke-Captured -Name "automation-scope-waiters-focused" -Executable "go" -Arguments @("test", "./internal/runtime", "-run", "^(TestAutomationResourceScopeWaitForCloseReturnsActivePassError|TestAutomationResourceScopeMultipleWaitersObserveSameCloseResult|TestAutomationResourceScopeWaitForCloseTracksLatestCompletedPass|TestAutomationResourceScopeWaiterCanRetryAfterFailedPass)$", "-count=20", "-timeout=300s", "-v")
    Invoke-Captured -Name "runtime-package" -Executable "go" -Arguments @("test", "./internal/runtime", "-count=1", "-timeout=300s")

    # Continue collecting independent evidence even when an earlier focused or
    # package test fails. In particular, the original-cache full-suite failure
    # must not suppress root-package and plain-output reproductions.
    Invoke-Captured -Name "root-package" -Executable "go" -Arguments @("test", ".", "-count=1", "-timeout=300s")
    Invoke-Captured -Name "cleanup-transfer-race-focused" -Executable "go" -Arguments @("test", ".", "-run", "^TestHostArgumentTransactionRejectedCleanup(TransferSerializesWithRetry|RetryAllowsReentrantCallbackWithoutDeadlock)$", "-count=100", "-timeout=300s", "-v")
    Invoke-Captured -Name "windows-recovery-root-focused" -Executable "go" -Arguments @("test", ".", "-run", "^TestWindowsRecoveryLeaseMarkerRootRejectsReplacement$", "-count=1", "-v")
    Invoke-Captured -Name "full-test-json" -Executable "go" -Arguments @("test", "./...", "-json", "-timeout=300s")
    Invoke-Captured -Name "full-test-plain" -Executable "go" -Arguments @("test", "./...", "-count=1", "-timeout=300s", "-v")

} else {
    Write-Warning ("Skipping test execution because preflight stage '{0}' failed with exit {1}." -f $preflightFailures[0].Name, $preflightFailures[0].ExitCode)
}

$summaryPath = Join-Path $OutputDirectory "diagnostic-summary.txt"
$failedStages = @($script:StageResults | Where-Object { $_.ExitCode -ne 0 })
$summaryLines = @("GO TEST DIAGNOSTIC SUMMARY", "DATE=$(Get-Date -Format o)", "STAGE_COUNT=$($script:StageResults.Count)", "FAILED_STAGE_COUNT=$($failedStages.Count)", "")
foreach ($stage in $script:StageResults) {
    $summaryLines += ("{0}: exit {1}" -f $stage.Name, $stage.ExitCode)
    $summaryLines += ("  stdout: {0}" -f $stage.Stdout)
    $summaryLines += ("  stderr: {0}" -f $stage.Stderr)
}
if ($failedStages.Count -gt 0) {
    $summaryLines += ""
    $summaryLines += ("FIRST_FAILED_STAGE={0}" -f $failedStages[0].Name)
    $summaryLines += ("FIRST_FAILED_EXIT_CODE={0}" -f $failedStages[0].ExitCode)
} else {
    $summaryLines += ""
    $summaryLines += "FIRST_FAILED_STAGE=none"
}

# Classify missing Go build-cache artifacts separately from package/test failures.
# A missing cache archive can produce cascading standard-library type errors
# (for example reflect's internal ABI types); those are not reliable evidence
# of a source-level incompatibility until the cache is rebuilt successfully.
$cacheFailureEvidence = @()
foreach ($stage in $failedStages) {
    foreach ($logPath in @($stage.Stdout, $stage.Stderr)) {
        if (Test-Path -LiteralPath $logPath) {
            $logText = Get-Content -Raw -LiteralPath $logPath -ErrorAction SilentlyContinue
            if ($logText -match '(?is)could not import .*?open .*?gocache.*?-d:.*?(The system cannot find|cannot find the path)') {
                $cacheFailureEvidence += $stage.Name
                break
            }
        }
    }
}
if ($cacheFailureEvidence.Count -gt 0) {
    $summaryLines += ""
    $summaryLines += "FAILURE_CLASS=GO_BUILD_CACHE_ARTIFACT_MISSING"
    $summaryLines += "FAILURE_INTERPRETATION=Go could not open one or more cached package archives; follow-on standard-library type errors may be cascading."
    $summaryLines += ("CACHE_FAILURE_STAGES={0}" -f (($cacheFailureEvidence | Select-Object -Unique) -join ","))
    $summaryLines += ("ORIGINAL_GOCACHE={0}" -f $script:OriginalGoCache)
    $summaryLines += "NEXT_CHECK=Repeat the failing command with a new empty GOCACHE. If it passes, investigate deletion, cleanup, antivirus/quarantine, filesystem, or concurrent cache writers affecting the original cache."
} elseif ($failedStages.Count -gt 0) {
    $summaryLines += ""
    $summaryLines += "FAILURE_CLASS=UNCLASSIFIED"
} else {
    $summaryLines += ""
    $summaryLines += "FAILURE_CLASS=NONE"
}
$summaryLines | Set-Content -Encoding UTF8 $summaryPath
Write-Host ("Diagnostic summary: {0}" -f $summaryPath)
if ($failedStages.Count -gt 0) {
    Write-Host ("First failed stage: {0} (exit {1})" -f $failedStages[0].Name, $failedStages[0].ExitCode)
} else {
    Write-Host "All diagnostic stages exited successfully."
}
Write-Host ""
Write-Host "Diagnostic logs saved to: $OutputDirectory"
$archivePath = "$OutputDirectory.zip"
try {
    Compress-Archive -Path (Join-Path $OutputDirectory "*") -DestinationPath $archivePath -Force -ErrorAction Stop
    Write-Host "Diagnostic archive: $archivePath"
} catch {
    Write-Warning "Could not create diagnostic archive: $_"
}
Write-Host "Share the ZIP (or checkout.log plus every .log and .exit file); do not share only the test summary."
if ([string]::IsNullOrWhiteSpace($script:SelectedGoCache)) {
    Write-Warning "No filesystem volume had at least 2 GiB free; the existing GOCACHE was retained. Supply -GoCacheDirectory on a volume with sufficient space."
} else {
    Write-Host ("Diagnostic GOCACHE: {0}" -f $script:SelectedGoCache)
}

# Only remove the uniquely named cache created by this invocation. Preserve the
# caller original GOCACHE and every explicitly supplied -GoCacheDirectory.
# The diagnostic logs and ZIP already contain the evidence needed for follow-up;
# retaining a fresh cache after every run would gradually consume disk space.
if ($script:GoCacheSelection -eq "automatic" -and $script:OwnsSelectedGoCache) {
    try {
        Remove-Item -LiteralPath $script:SelectedGoCache -Recurse -Force -ErrorAction Stop
        Write-Host "Removed the temporary diagnostic GOCACHE created by this run."
    } catch {
        Write-Warning ("Could not remove temporary diagnostic GOCACHE {0}: {1}" -f $script:SelectedGoCache, $_)
    }
}

# Propagate diagnostic failure to callers (including CI-independent local wrappers).
# Preserve the first failing stage's exit code; return zero only when every stage passed.
if ($failedStages.Count -gt 0) {
    exit [int]$failedStages[0].ExitCode
}
exit 0
