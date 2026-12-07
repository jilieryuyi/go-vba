# 2026-12-08 — Contain DispatchReference callback panics

## Change

Host implementations of `DispatchReference.Read` and `DispatchReference.Write` are callbacks across the runtime/adapter boundary. They now execute through panic-containment helpers and report `DispatchReferenceCallbackPanicError` rather than unwinding through the VBA runtime.

`Read` callback panics abort binding before a reference cell is published. `Write` callback panics are treated as potentially partial writes: the current binding is already included in the compensation set, so rollback attempts to restore it as well as earlier destinations. Compensation retries also use the guarded write helper.

The error preserves an error-valued panic payload through `Unwrap`, so callers can use `errors.Is` and `errors.As` where applicable. Non-error panic values remain available through the typed error's `Value` field.

## Regression coverage

- `TestBindAutomationDispatchReferencesContainsReadCallbackPanic`
- `TestAutomationDispatchReferenceSetCompensatesWriteCallbackPanic`
- `TestAutomationDispatchReferenceSetRetryCompensationContainsWritePanic`

The write-panic tests deliberately mutate caller storage before panicking and verify compensation restores the current and earlier destinations. A separate retry test verifies that a panic during compensation is retained as a pending obligation and can be retried after the callback recovers.

## Validation

Changes and tests were committed. Formatting and Go test execution have not been performed locally. CI status must be checked; runner allocation failures and unavailable logs are not evidence of passing tests.
