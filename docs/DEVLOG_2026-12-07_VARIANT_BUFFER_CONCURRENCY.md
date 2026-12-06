# VARIANTARG buffer cleanup concurrency and Invoke lifetime review

Date: 2026-12-07

## Concurrency regression

Added `TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose`.

The test blocks the first VariantClear callback while a direct `buffer.Clear()` is active, then starts `scope.Close()`. The buffer mutex must serialize the scope-owned cleanup behind the first clear. Exactly one native VariantClear is expected, and another scope.Close must remain idempotent.

This verifies that concurrent callers do not clear the same VARIANT slot twice. It does not authorize closing a call scope while COM Invoke is actively using its argument pointers.

## Invoke lifetime review

Reviewed `InvokeNativeAutomationDispatch`. The implementation keeps the parameter buffer, result VARIANT, EXCEPINFO, argument-error storage, IID storage, dispatch pointer, and scope alive across the synchronous COM syscall. ByRef write-back and EXCEPINFO completion happen before result decoding.

The call scope remains the owner of argument and result storage. Callers must keep it open until Invoke returns.

## Follow-up

- Document and, if practical, enforce the no-concurrent-scope-close-during-Invoke precondition.
- Audit explicit EXCEPINFO cleanup versus its registered scope cleanup. Ensure cleanup failures are not discarded on early error paths.
- Run Windows/amd64 tests on an allocated runner; no execution result is claimed here.
