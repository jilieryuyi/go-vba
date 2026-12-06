# Native Invoke scope-lease enforcement

Date: 2026-12-07

## Audit result

The Windows/amd64 `InvokeNativeAutomationDispatch` entry point already acquires `scope.BeginUse()` before preparing native parameters and defers the release until after the synchronous `SyscallN`, ByRef write-back, EXCEPINFO processing, and result decoding. This means a concurrent `scope.Close()` waits for the complete native call lifetime. The prior handoff note suggesting that this protection was still future work was stale; the protection was already present in the implementation.

## Change

Added a narrow `nativeAutomationInvokeSyscallN` function seam and `TestInvokeNativeAutomationDispatchHoldsScopeLeaseUntilSyscallReturns`. The deterministic Windows test blocks the native Invoke seam, starts scope.Close, confirms Close remains blocked while the syscall is active, then releases Invoke and verifies Close completes with an empty registry.

This test makes the already-implemented lifetime contract explicit and protects it against regressions without invoking a real COM server.

## Verification

Windows/amd64 execution is pending a runner. The test is committed but has not been executed here. No Windows test pass is claimed.
