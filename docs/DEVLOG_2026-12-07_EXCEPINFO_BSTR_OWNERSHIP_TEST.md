# 2026-12-07 — COM event EXCEPINFO description ownership regression

## Change

- Added `TestNativeAutomationEventExceptionInfoOwnsDescriptionBSTR` to the Windows/amd64 native event sink tests.
- The regression exercises the generic callback-error path through `nativeEventSetExceptionInfoFromError`, verifies the failure SCODE, reads the allocated description BSTR using the Automation length API, and checks that the original callback error remains represented.
- The test releases the returned description BSTR, matching the COM caller's ownership obligation. It also checks that unrelated optional EXCEPINFO fields remain NULL/zero for a plain Go error.

## Scope

This is a regression-only change. It does not alter event dispatch behavior or claim that all EXCEPINFO fields, HRESULT precedence, deferred fill-in, or native TypeLib import are complete.

## Verification

The test is Windows/amd64-only. No local Windows runner is available in this session, and source publication alone is not evidence of compilation or test success. Run:

```powershell
go test ./internal/runtime -run '^TestNativeAutomationEventExceptionInfoOwnsDescriptionBSTR$'
go test ./...
go test -race ./...
go vet ./...
```

