# Development status — Open Len Boolean coercion across sequential write modes (2026-12-20)

- Branch: `main`.
- Added `TestOpenSequentialLenBooleanCoercionAcrossWriteModes` to `internal/interpreter/builtin_file_io_test.go`.
- Covers Output and Append with both True and False source expressions.
- Expected conversion: True -> -1; False -> 0; both fail the 1..32767 range check and map to VBA error 5.
- Verifies no provider stream is created and no file number is registered.
- Test execution: pending; CI runner is still queued and no pass is claimed.
- Test commit: `c93936064823ab42d52bcb648b88444ceb1b157f`.
- Next: validate Null and Error Variant operands against the exact MS-VBAL conversion/error precedence before adding assertions; then expand numeric boundary and provider failure-atomicity coverage.
