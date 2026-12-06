# COM reference cleanup through AutomationResourceScope

Date: 2026-12-07

## Regression coverage

Added a scope-level retry test for IUnknown, IDispatch, and generic interface wrappers.

Each case registers the owned wrapper with an AutomationResourceScope, injects a panic into the first native Release attempt, and verifies:

1. The first scope Close surfaces the original panic cause.
2. The wrapper retains its pointer and the cleanup obligation remains reachable from the scope.
3. A second scope Close retries Release and succeeds.
4. The pointer is cleared only after successful Release.
5. Further scope Close calls are idempotent and do not invoke Release again.

This complements the direct-wrapper Close retry tests by verifying the full ownership path used by Automation calls.

## Validation

Windows/amd64-only test committed. Execution remains pending because the current GitHub Actions jobs fail before runner assignment (runner ID zero and no test steps).
