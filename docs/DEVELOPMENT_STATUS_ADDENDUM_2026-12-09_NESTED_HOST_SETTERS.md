# Development status addendum — nested Host setter ByRef failures

Date: 2026-12-09

- Added Property Let regression: indexed setter receives a ByRef index through an intermediate VBA procedure; Host mutates that index and returns a mapped Automation error; outer `On Error GoTo` captures all five Err fields and resumes.
- Added Property Set regression: setter receives an Object ByRef through an intermediate VBA procedure; Host changes the caller's object reference to Nothing and returns a mapped Automation error; outer handler captures the mapped error and resumes.
- Both tests assert the correct Automation invocation kind and that completed ByRef mutations remain visible after the callback error.
- Test commit: `341db08c48ba897bb9c64db36a9507e67348d610`.
- Verification is pending actual Go 1.23 Linux/Windows runner execution. No passing result is claimed.

Next: test handler ownership when the intermediate procedure has its own enabled handler, then inspect ByRef reference lifetime/revocation after procedure activation returns.
