# Session handoff — Automation panic payload preservation (2026-12-08)

## Completed

- Added AutomationPanicError with the original panic payload in Value.
- Error-valued payloads are exposed by Unwrap, retaining errors.Is/errors.As behavior.
- CloneOwnedAutomationValue now preserves non-error panic payload types instead of reducing them to formatted text.
- Added a combined regression: structured non-error panic in a later clone, earlier acquired reference Release panic, retryable cleanup, and idempotent retry.
- Documented the implementation and current CI limitation.

## Validation state

Not verified. The workflow for production commit 48e493d9f5eab1389b5758eead01e297da4c58d9 failed before runner allocation on both Linux and Windows (runner_id=0, steps=[]). No Go command executed.

## Next work

1. Re-run or diagnose GitHub Actions runner allocation before claiming any test result.
2. Audit all recover boundaries around provider-supplied Clone, Retain, Close, and event callbacks for consistent typed panic preservation and retryable ownership cleanup.
3. Add focused tests for panic(nil), non-error panic payloads in nested SAFEARRAY/UDT branches, and concurrent RetryCleanup observation where a release callback panics.
4. Once the ownership boundary is stable, return to VBA language compatibility work; do not expand Office document-engine functionality in the language runtime.
