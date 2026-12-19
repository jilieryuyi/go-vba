# Development status — Open Len Null coercion (2026-12-20)

- Branch: `main`.
- Added `TestOpenLenRejectsNullWithInvalidUseOfNullAcrossModes` to `internal/interpreter/builtin_file_io_test.go`.
- Input, Output, Append, and Random source cases use `Len = Null`.
- Expected result: VBA runtime error 94 (Invalid use of Null) during required Integer Let-coercion, before Len range validation.
- Each case asserts no stream was created and no file number was registered.
- Binary mode is excluded because MS-VBAL §5.4.5.1 says the Len clause is ignored for Binary.
- Test execution remains pending; no passing claim is made.
- Test commit: `f8545e4f63d98b21d362496030c97aaace4f5b69`.
- Next: audit Error Variant-to-Integer conversion (expected Type mismatch under §5.5.1.2.9), then Empty and numeric/string coercion boundaries; verify exact runtime mapping with focused tests and CI.
