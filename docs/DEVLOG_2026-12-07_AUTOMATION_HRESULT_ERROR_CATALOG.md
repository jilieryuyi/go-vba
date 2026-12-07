# Error(number) Automation HRESULT catalog coverage (2026-12-07)

## Change

Added `TestErrorFunctionMapsKnownAutomationHRESULTsToVBACatalog` in `internal/interpreter/err_object_test.go`.

The table verifies that VBA's `Error(number)` resolves well-known negative Automation HRESULT values through the runtime's HRESULT-to-VBA-number mapping and then returns the canonical VBA catalog description:

- `DISP_E_EXCEPTION` -> error 440, Automation error.
- `DISP_E_TYPEMISMATCH` -> error 13, Type mismatch.
- `DISP_E_DIVBYZERO` -> error 11, Division by zero.
- `REGDB_E_CLASSNOTREG` -> error 429, ActiveX component can't create object.
- Positive VBA error number 440 resolves to the same catalog description.

This is a regression/compatibility test for the existing mapping path; no runtime behavior was changed.

## Commit

- `e74600cdf1b127404aafd012bf59ff5ab72301d7`.

## Verification

Workflow lookup: [{"id":47783615377,"name":"Go","status":"completed","conclusion":"failure","run_number":13249,"jobs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47783615377/jobs","logs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47783615377/logs","workflow_id":434664864}]. No local Go test or race run was performed in this tool session. If a push run is present, its job results must be checked before reporting validation.

## Interpreter host-boundary regression coverage

Added two tests to `internal/interpreter/runtime_errors_test.go`:

- `TestMapExecutionErrorClassifiesWrappedAutomationHRESULTAndPreservesHostMetadata`: a wrapped `DISP_E_TYPEMISMATCH` inside a HostError with no explicit VBA number maps to error 13 / Type mismatch, while preserving Source, HelpFile, HelpContext, native cause, and the original HRESULT interface.
- `TestMapExecutionErrorExplicitHostNumberOverridesAutomationHRESULT`: an explicit host VBA error number (91) and description remain authoritative over the wrapped HRESULT, while the underlying native cause and HRESULT remain inspectable.

Commit: `84c22c53191572b0e4d588fdec07b2b2ce99cf09`.
## CI result for interpreter-boundary tests

GitHub Actions run `47783860589` (#13254) concluded `failure` in both Go Test and Windows native Automation jobs. The jobs API returned `steps: null` and no usable logs, so the failure cause is unknown and cannot be attributed to these new tests. A failed-job rerun request was accepted: `{"success":true}`; this is not evidence of a passing rerun. No local Go test/race run was performed.

## End-to-end Resume Next host failure test

Added `TestOnErrorResumeNextMapsHostAutomationFailureIntoErrObject` to `internal/interpreter/host_member_test.go`. A test host object's `Fail` member returns a HostError carrying `DISP_E_TYPEMISMATCH`; VBA code invokes it under `On Error Resume Next` and then reads `Err.Number`, `Err.Description`, `Err.Source`, `Err.HelpFile`, and `Err.HelpContext`. The assertions require error 13 / Type mismatch and preservation of all host metadata. This exercises the actual statement execution and Err-object path, rather than only calling the mapping helper. Commit: `1302f43fb2771b2f0b24c5dcb117dfd7e8313f22`.

## CI result for Resume Next integration test

GitHub Actions run `47784129490` (#13259) failed in both Go Test and Windows native Automation jobs. The jobs API returned `steps: null` and no usable logs, so the cause remains unknown. Failed-job rerun request response: `{"success":true}`; acceptance is not a passing result. No local Go test/race run was performed.

## Err.Clear lifecycle after a handled host HRESULT

Added `TestHostAutomationErrorHandlerErrClearRetainsLastErrorDescription` to `internal/interpreter/host_member_test.go`. It exercises a host member returning `DISP_E_TYPEMISMATCH` under `On Error GoTo Handler`, verifies the handler sees VBA error 13 and its canonical description, then calls `Err.Clear`. The test requires `Err.Number` to become zero while the `Error()` function continues to expose the last error description, and confirms `Resume Next` reaches the following statement. This pins down the distinction between clearing the current Err object and retaining the last raised error description. Commit: `26026e9ee509f7c2922035cc40bd4c8f8cbdb838`.

## Host HRESULT handler re-entry guard

Added `TestHostAutomationErrorHandlerFailureDoesNotReenterHandler` to `internal/interpreter/host_member_test.go`. A host object raises a mapped Automation type mismatch; the configured VBA handler then fails with an unknown identifier. The test requires the handler's own failure to propagate as `ErrUnknownIdentifier`, rather than recursively re-entering the same handler. Commit: `f8c8a7c60a7e838f4e6d644f622c9af0e5e87655`.

## CI result for handler re-entry guard

GitHub Actions run `47784490319` (#13267) failed in both Go Test and Windows native Automation jobs. Step summaries returned an empty list and the log download endpoint returned BlobNotFound for both jobs. This is an infrastructure/log-retention retrieval failure from the available API, not evidence of a particular test failure. Failed-job rerun request: `{"success":true}`; this only confirms request acceptance. No local tests were run.
