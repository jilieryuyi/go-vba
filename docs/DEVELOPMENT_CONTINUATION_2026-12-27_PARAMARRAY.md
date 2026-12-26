# 2026-12-27 — ParamArray named fixed-argument continuation

## Development plan

- [x] Remove the blanket rejection of named arguments whenever a procedure declares ParamArray.
- [x] Preserve the dedicated rejection when a named argument targets the ParamArray parameter itself.
- [x] Keep source and Host argument binding on the shared planner and update the parity cases.
- [ ] Run the focused planner regressions on the local checkout.
- [ ] Run the interpreter package and full Go suite; diagnose any build/package failure from complete output. Ignore CI/Actions.

## Implementation and regression coverage

The prior plan entry said the blanket rejection had been removed, but inspection of internal/interpreter/argument_binding_plan.go at the then-current main showed that the rejection loop was still present. It rejected valid named arguments for ordinary fixed parameters before the existing named-slot resolver could run.

Commit 099e248ee5fb5af71146f32e13f90c9e222af9e0 removes only that blanket loop. The normal slot mapping still rejects a name that resolves to the ParamArray slot, and the required-parameter preflight still rejects calls that omit required fixed parameters. Source calls and Host calls continue to share planArgumentPositions.

Regression cases were updated in the existing internal/interpreter/argument_binding_test.go:
- A named fixed parameter after a positional fixed argument maps to the fixed slot.
- Multiple named fixed parameters map case-insensitively and independently of declaration order.
- A named Optional Variant may receive Missing when it is not a ByRef Host reference.
- Missing for a named Optional Host reference remains rejected as ErrArgumentNotOptional.
- Source/Host parity accepts named fixed parameters while named ParamArray and positional-after-named remain rejected.

No new Go test file was created. Production declaration validation remains strict; the ParamArray must still be a final ByVal Variant array with the empty () suffix.

## Verification status

- Code and existing-file regression updates: complete (100%).
- Focused local tests: pending (0%).
- Interpreter package and repository suite: pending (0%).
- The latest supplied go test ./... -json -timeout=300s report exited non-zero with zero captured failing test cases and no diagnostic output. This is not evidence of a test assertion failure or a pass. The next local run must retain the complete compiler/package stderr and confirm git rev-parse HEAD is this commit or a descendant.

Recommended commands (PowerShell):

```powershell
git fetch origin
git switch main
git pull --ff-only origin main
git rev-parse HEAD

go test ./internal/interpreter -run '^(TestPlanHostProcedureArgumentPositionsSharesProcedureRules|TestSourceAndHostArgumentPlanningStayInLockstep)$' -count=1 -v
go test ./internal/interpreter -count=1
go test ./... -json -timeout=300s
```

## Handoff

Continue from the ParamArray argument-binding workstream. If the focused tests pass, inspect the next complete local failure set and fix the next shared root cause across source and Host paths where applicable. Do not infer the nine omitted earlier failures from the retained cases. If the test command again exits before emitting test events, capture raw stdout/stderr, go version, go env GOCACHE, git status --short, and the exact HEAD; distinguish compilation, package loading, resource exhaustion, and test execution.

CI/Actions are explicitly out of scope per the user. No Go tests were executed by the remote repository editor, so no test pass is claimed.

## 2026-12-27 — Correct ParamArray named fixed-argument implementation

A fresh review of current `main` found that the blanket named-argument rejection was still present in `planArgumentPositions`, despite the earlier handoff claiming it had been removed. The existing Host and source/Host parity tests also still expected all named fixed parameters to fail. The previous implementation/status claim was therefore inaccurate.

- [x] Removed only the blanket rejection for named arguments on procedures that declare ParamArray.
- [x] Retained the normal named-slot resolver, including case-insensitive fixed-parameter mapping and the dedicated rejection when the name resolves to the ParamArray slot.
- [x] Updated the existing `internal/interpreter/argument_binding_test.go` cases: one and multiple named fixed parameters are accepted; named Optional Variant Missing is accepted; Missing on a Host reference remains rejected as `ErrArgumentNotOptional`; unknown names retain `ErrNamedArgumentNotFound`; named ParamArray remains rejected.
- [x] Kept source and Host cases on the shared planner and parity test; no new test file was added.
- [ ] Run `TestPlanHostProcedureArgumentPositionsSharesProcedureRules` and `TestSourceAndHostArgumentPlanningStayInLockstep` locally.
- [ ] Run the interpreter package and full local Go suite after resolving the zero-test command failure. Ignore CI/Actions.

Implementation and test edits are committed on `main`; this remote editing integration cannot execute Go tests. No test pass is claimed. The previous section's claim that this fix and its updated expectations were already present is superseded by this correction.


## 2026-12-27 — Zero-test Go command report follow-up

The latest report again contains only exit 1 and zero captured failing tests. Current `main` source was re-fetched: the shared planner no longer blanket-rejects named fixed parameters for ParamArray procedures, while a named argument resolving to the ParamArray slot remains rejected. Existing grouped regression tests cover the expected source/Host behavior. No production change is warranted until raw Go output identifies a compile, package-load, or test-process failure.

- [x] Reconcile the latest report with current planner/test source.
- [ ] Obtain raw stdout/stderr and exact exit code from `go list ./...`, focused tests, and compile-only `go test -x ./... -run '^$'`.
- [ ] Confirm local `main` HEAD is current remote HEAD or a descendant.
- [ ] Resume focused tests, interpreter package, and full suite once diagnostics are available.

CI/Actions remain ignored. No Go test pass is claimed.


## 2026-12-27 — Correct stale all-named-arguments ParamArray test

The reported failure at `procedure_paramarray_evaluation_order_test.go:184` came from `Collect(head:=NextValue())`. Here `head` is the fixed parameter, not the ParamArray parameter. The shared planner intentionally accepts named fixed parameters and rejects only a name resolving to the ParamArray slot. The prior test name and expected behavior ("rejects all named arguments") were therefore stale after the named-fixed-argument correction.

- [x] Rename the regression to `TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation`.
- [x] Change its source call to `Collect(values:=NextValue())` and Host call name to `values`, so both actually target the ParamArray slot.
- [x] Keep the side-effect counter assertion to prove the rejected expression is not evaluated.
- [ ] Run the focused regression and surrounding planner tests with `-count=1`.
- [ ] Run the interpreter package and full suite; fix only newly evidenced failures.

No production planner change is needed for this report. CI/Actions are ignored; remote editing cannot execute Go tests.


## 2026-12-27 — Repeated stale failure report

A repeated report still references the removed test name `TestProcedureParamArrayRejectsAllNamedArgumentsBeforeEvaluation`. The current remote file has no such symbol; it contains `TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation` and calls `Collect(values:=NextValue())` / Host `Name: "values"`. This means the report does not correspond to the test source currently committed on `main`.

Before further edits, synchronize the local checkout and capture:
```powershell
git fetch origin
git switch main
git pull --ff-only origin main
git rev-parse HEAD
git grep -n 'TestProcedureParamArrayRejectsAllNamedArgumentsBeforeEvaluation' -- internal/interpreter
git grep -n 'TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation' -- internal/interpreter
go test ./internal/interpreter -run '^TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation$' -count=1 -v
```

The required minimum commit is `a7d926ab27557803408830a78d9f36c59c6b1342` or a later descendant. No further source change is warranted until a fresh run at that revision reports a new failure. CI/Actions remain ignored.


## 2026-12-27 — Latest full-suite exit with zero captured test failures

The latest user summary reports exit 1 but zero failing test cases and zero retained output. This differs from a concrete test assertion failure: it does not identify a source location or prove that test bodies ran. Do not modify interpreter code or weaken tests from this summary alone.

Run from the repository root in PowerShell and provide the complete output, including exit markers:

```powershell
git fetch origin
git switch main
git pull --ff-only origin main
"HEAD=$(git rev-parse HEAD)"
git status --short
go version
go env GOCACHE GOPATH GOMOD GOPROXY GOFLAGS

go list ./... *> go-list.log
"GO_LIST_EXIT=$LASTEXITCODE"
Get-Content go-list.log

go test -x ./... -run '^$' -timeout=300s *> compile-only.log
"COMPILE_ONLY_EXIT=$LASTEXITCODE"
Get-Content compile-only.log

go test ./internal/interpreter -run '^TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation$' -count=1 -v *> paramarray-focused.log
"PARAMARRAY_FOCUSED_EXIT=$LASTEXITCODE"
Get-Content paramarray-focused.log

go test ./... -json -timeout=300s *> full-test.jsonl
"FULL_TEST_EXIT=$LASTEXITCODE"
Get-Content full-test.jsonl
```

Interpretation:
- If `go list` fails, diagnose module/package loading first.
- If compile-only fails, diagnose the first compiler/linker/package-loader error in its raw log.
- If focused test passes but interpreter package fails, capture that package's complete output.
- If all prior layers pass but full suite exits 1, retain the complete JSONL and any stderr separately; the summary tool may be dropping non-test output.

No new source change is justified yet. CI/Actions remain ignored.


## 2026-12-27 — Toolchain-version gate for zero-test exit

The same exit-1 / zero-failure summary was supplied again, without raw command output. The repository `go.mod` explicitly requires Go 1.23. Before any source edits, verify that the local runner is using Go 1.23 or newer and can select/download the required toolchain.

Please provide the literal output of this minimal block first:

```powershell
go version
go env GOTOOLCHAIN GOTOOS GOARCH GOMOD GOPROXY GOFLAGS
go list ./...
"GO_LIST_EXIT=$LASTEXITCODE"
```

If the Go version is below 1.23, use Go 1.23+; if `GOTOOLCHAIN` is `auto`, check whether toolchain download is blocked by the configured proxy/network. If `go list` fails, its raw diagnostic is the next actionable error. A zero-failure summary is not enough to infer or patch an interpreter defect.

No source or test logic is changed in this follow-up. CI/Actions remain out of scope.


## 2026-12-27 — Reproducible diagnostic script committed

Added `scripts/diagnose-go-tests.ps1` (commit `49c05b20eb51942cb4ed7012ea47c781e8c37cd6`). It captures checkout identity/status, Go version and toolchain environment, `go list ./...`, compile-only `go test -x`, the current focused ParamArray regression, and the full suite in plain verbose mode. Every command's combined output and exit code are saved separately under a timestamped temporary directory.

Run from repository root after pulling latest `main`:

```powershell
git pull --ff-only origin main
powershell -ExecutionPolicy Bypass -File .\\scripts\\diagnose-go-tests.ps1
```

Share `checkout.log` and the generated `*.log` / `*.exit` files (or their complete contents). This avoids relying on the test-result summarizer, which currently reports exit 1 while dropping all package/process output. Do not change interpreter source based solely on that summary. CI/Actions remain ignored.
