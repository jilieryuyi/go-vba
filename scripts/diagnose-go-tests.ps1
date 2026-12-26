[CmdletBinding()]
param(
    [string]$OutputDirectory = (Join-Path ([System.IO.Path]::GetTempPath()) ("go-vba-test-diagnostics-" + (Get-Date -Format "yyyyMMdd-HHmmss")))
)

$ErrorActionPreference = "Continue"
New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null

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
    } else {
        try {
            Set-Content -Encoding UTF8 -Path $stdoutPath -Value ""
            Set-Content -Encoding UTF8 -Path $stderrPath -Value ""
            $global:LASTEXITCODE = 0
            & $resolved.Source @Arguments 1> $stdoutPath 2> $stderrPath
            $exitCode = $LASTEXITCODE
            if ($null -eq $exitCode) { $exitCode = 1 }
            $stdoutText = Get-Content -Raw $stdoutPath -ErrorAction SilentlyContinue
            $stderrText = Get-Content -Raw $stderrPath -ErrorAction SilentlyContinue
        } catch {
            $exitCode = 1
            $stderrText = ($_ | Out-String)
            $stdoutText = Get-Content -Raw $stdoutPath -ErrorAction SilentlyContinue
            $stderrText | Set-Content -Encoding UTF8 $stderrPath
        }
    }

    @(
        "COMMAND: $($resolved.Source) $($Arguments -join ' ')"
        "EXIT_CODE=$exitCode"
        "STDOUT_LOG=$stdoutPath"
        "STDERR_LOG=$stderrPath"
        "----- STDOUT -----"
        $stdoutText
        "----- STDERR -----"
        $stderrText
    ) | Set-Content -Encoding UTF8 $logPath
    "EXIT_CODE=$exitCode" | Set-Content -Encoding UTF8 $exitPath
    Write-Host ("{0}: exit {1} (stdout: {2}; stderr: {3})" -f $Name, $exitCode, $stdoutPath, $stderrPath)
}

@(
    "DATE=$(Get-Date -Format o)"
    "REPOSITORY_ROOT=$(Get-Location)"
    "POWERSHELL_VERSION=$($PSVersionTable.PSVersion)"
    "POWERSHELL_EDITION=$($PSVersionTable.PSEdition)"
    "PROCESS_ARCHITECTURE=$([System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture)"
    "HEAD=$(& git rev-parse HEAD 2>&1)"
    "GIT_STATUS_BEGIN"
    (& git status --short 2>&1)
    "GIT_STATUS_END"
    "FILESYSTEM_DRIVES_BEGIN"
    (Get-PSDrive -PSProvider FileSystem | Select-Object Name,Root,Free,Used | Format-Table -AutoSize | Out-String)
    "FILESYSTEM_DRIVES_END"
) | Set-Content -Encoding UTF8 (Join-Path $OutputDirectory "checkout.log")

Invoke-Captured -Name "go-version" -Executable "go" -Arguments @("version")
Invoke-Captured -Name "go-env" -Executable "go" -Arguments @("env", "GOTOOLCHAIN", "GOTOOLDIR", "GOCACHE", "GOOS", "GOARCH", "GOMOD", "GOPROXY", "GOFLAGS")
Invoke-Captured -Name "go-list" -Executable "go" -Arguments @("list", "./...")
Invoke-Captured -Name "compile-only" -Executable "go" -Arguments @("test", "-x", "./...", "-run", "^$", "-timeout=300s")
Invoke-Captured -Name "paramarray-focused" -Executable "go" -Arguments @("test", "./internal/interpreter", "-run", "^TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation$", "-count=1", "-v")
Invoke-Captured -Name "argument-planner-focused" -Executable "go" -Arguments @("test", "./internal/interpreter", "-run", "^(TestPlanHostProcedureArgumentPositionsSharesProcedureRules|TestSourceAndHostArgumentPlanningStayInLockstep)$", "-count=1", "-v")
Invoke-Captured -Name "interpreter-package" -Executable "go" -Arguments @("test", "./internal/interpreter", "-count=1")
Invoke-Captured -Name "root-package" -Executable "go" -Arguments @("test", ".", "-count=1", "-timeout=300s")
Invoke-Captured -Name "cleanup-transfer-race-focused" -Executable "go" -Arguments @("test", ".", "-run", "^TestHostArgumentTransactionRejectedCleanup(TransferSerializesWithRetry|RetryAllowsReentrantCallbackWithoutDeadlock)$", "-count=100", "-timeout=300s", "-v")
Invoke-Captured -Name "windows-recovery-root-focused" -Executable "go" -Arguments @("test", ".", "-run", "^TestWindowsRecoveryLeaseMarkerRootRejectsReplacement$", "-count=1", "-v")
Invoke-Captured -Name "full-test-json" -Executable "go" -Arguments @("test", "./...", "-json", "-timeout=300s")
Invoke-Captured -Name "full-test-plain" -Executable "go" -Arguments @("test", "./...", "-count=1", "-timeout=300s", "-v")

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
