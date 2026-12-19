# Open Random Len Variant and numeric-literal coercion — 2026-12-20

## Priority
- P0 — MS-VBAL file statement conformance; continue LP-05 and the shared Let-coercion path.
- Keep all Open Len source-level regressions in `internal/interpreter/builtin_file_io_test.go`.

## Scope and protocol cases
- Extend the existing Open Random Len Integer Let-coercion matrix with:
  - Boolean True/False conversion followed by the valid record-length range check.
  - Date serial conversion.
  - Numeric and numeric-String scientific notation.
  - Null conversion failure (VBA error 94).
  - Error Variant conversion failure (VBA error 13).
- For rejected values, assert that coercion/range validation happens before provider stream creation and file-number registration.
- For accepted values, assert the resulting Random record length and close the file number.

## Progress
- [x] Add the consolidated source-level case matrix to the existing file-I/O test module file; no new test file created.
- [x] Preserve the existing Empty/String/midpoint/overflow/boundary tests.
- [ ] Run focused Open Len tests and full `go test ./...` on a runner that actually starts jobs.
- [ ] Confirm Date/Boolean/Null/Error behavior against the normative MS-VBAL conversion rules and a reference VBA runtime before marking semantic coverage complete.
- [ ] Continue with the remaining Open Len numeric source/target and locale-sensitive string conversion boundaries.

## Commit
- Regression matrix: `a3a60fcaca1eabcc974745efcdadee4709d7b159`.

## Status
- Test authoring is committed; execution and independent runtime/spec verification are pending.
- This increment does not claim that Open Len or LP-05 is complete, and does not change production behavior.

- [x] Correct the Date fixture to `#1/1/1900#`, whose VBA/OLE Automation serial is 2; the previous `#1/2/1900#` expectation was off by one day. Fixture correction commit: `da71f69b4d7bfa755f4c177518ef852199d7cd1c`.
