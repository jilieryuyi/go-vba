# Development Log — Native Windows BSTR

## Implemented

Added the Windows-only `NativeAutomationBSTR` wrapper:

- Allocate counted UTF-16 strings with `SysAllocStringLen`.
- Read returned strings using `SysStringLen` and copy exactly that many UTF-16 code units.
- Release with `SysFreeString`.
- Register native allocations with `AutomationResourceScope`.
- Make Close idempotent and serialize read/release access.

The portable `AutomationBSTR` remains the conversion boundary. The native wrapper is build-tagged for Windows and does not introduce a third-party dependency.

## Tests and CI

Added Windows-only tests for allocation/read/free, embedded NUL and supplementary-plane characters, and resource-scope cleanup. Added a Windows Go 1.23 CI job to run formatting, tests, and vet.

The current GitHub Actions environment is failing before either Ubuntu or Windows runners start (jobs have no steps and runner_id=0). Consequently, neither native Windows execution nor the full test suite has been verified by Actions yet.

## Ownership contract

The wrapper owns the BSTR until Close or scope cleanup. Pointer exposes a borrowed pointer for synchronous native calls only; callers must not free it or retain it after the wrapper lifetime. Native COM APIs that take ownership must be handled explicitly by transferring or disowning the relevant cleanup obligation.

## Next

Build native VARIANT storage around this wrapper and resource scope. Then add SAFEARRAY creation/access and a Windows IDispatch::Invoke implementation with explicit interface-reference ownership.
