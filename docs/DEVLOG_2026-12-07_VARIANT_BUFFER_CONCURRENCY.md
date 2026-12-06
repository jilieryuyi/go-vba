# VARIANT buffer concurrency and Invoke lifetime

Date: 2026-12-07

## Concurrent cleanup test

Added `TestNativeAutomationVariantArgBufferClearSerializesWithScopeClose`.

A native VariantClear callback is blocked while `buffer.Clear()` is active. A concurrent `scope.Close()` attempts the registered cleanup. The buffer mutex serializes the two operations, so the slot is cleared once. A subsequent scope.Close remains idempotent.

## Synchronous Invoke lifetime review

Reviewed `InvokeNativeAutomationDispatch` and its synchronous `syscall.SyscallN` call. The implementation retains the parameter buffer, result VARIANT, EXCEPINFO, argument-error storage, IID storage, dispatch pointer, and scope through the native call. ByRef write-back and EXCEPINFO completion occur before result decoding.

The scope owns native argument and result memory. Therefore the caller must not close it concurrently with an in-flight Invoke. The next hardening step is a scope-use lease that makes this lifetime rule enforceable rather than relying solely on caller discipline.

## EXCEPINFO cleanup

EXCEPINFO cleanup is registered with the scope before the COM call. Failure-path explicit cleanup errors are joined into the Invoke error; the registered cleanup remains available for scope.Close retry. On ByRef/fill error paths, immediate EXCEPINFO cleanup errors are not separately returned, but the registered scope callback retains the cleanup obligation and can report a failure during scope.Close.

## Validation

Windows/amd64 test added but not executed in this session. No test pass is claimed.
