# Development status — Open Len Error Variant and Empty coercion (2026-12-20)

- Branch: `main`.
- Added `TestOpenLenErrorVariantFailsTypeMismatchAcrossModes` using `CVErr(13)` for Input, Output, Append, and Random.
- Expected conversion failure: Error Variant -> Integer raises VBA error 13 (Type mismatch).
- Added `TestOpenLenEmptyCoercesToZeroAcrossModes` for the same modes.
- Expected conversion: Empty -> Integer 0; Len range validation then raises VBA error 5.
- Both tests assert failure before stream creation and file-number registration.
- Normative basis: MS-VBAL §5.5.1.2.9, §5.5.1.2.11, and §5.4.5.1.
- Test execution remains pending; no passing claim is made.
- Test commit: `120eec65b7bd4625937e9171729de1404d0ad947`.
- Next: audit numeric/string Len coercion boundaries and verify Open argument evaluation/validation precedence.
