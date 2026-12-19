# DBCS Random String Put/Get integration — 2026-12-19

## Priority
- P0 — LP-02 ANSI/DBCS codec integration and LP-03/LP-06 String wire-format coverage.

## Scope
- Exercise the configured host text codec through actual source-level Random `Put` and `Get`, not only the standalone serializer helpers.
- Verify the two-byte Random String descriptor, multibyte payload, record extent, cursor movement, and malformed payload assignment behavior.
- Keep all Get/Put tests in `internal/interpreter/get_put_file_test.go`.

## Progress
- [x] Reuse the existing `testDBCSFileTextCodec` fixture; no new codec or test file.
- [x] Add source-level Random scalar String Put/Get round-trip for `"中"`, asserting the two-byte descriptor, DBCS bytes, provider-allocated record extent, decoded value, and next-record stream position.
- [x] Add malformed DBCS Get integration coverage, asserting the destination variable remains unchanged and the complete record read position is observable.
- [ ] Run the focused test and `go test ./...` on an actionable runner.
- [ ] Compare descriptor length units and malformed DBCS behavior against a VBA-compatible reference runtime. Current byte-count descriptor behavior is an implementation choice pending reference evidence, not a settled MS-VBAL interpretation.

## Validation
- Test commit: `40679aae535eba83ddd38d7278cfcdf91187e7fd`.
- CI execution is pending; no test pass is claimed.

## Exit criteria
Implementation, source-level integration regressions, normative mapping, reference-runtime evidence, and executable test results must be recorded separately. This increment does not close LP-02, LP-03, or LP-06 and does not establish overall 100% protocol coverage.
