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
