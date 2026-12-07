# Malformed multi-counter Next recovery

Date: 2026-12-07

## Change

Hardened parser recovery for malformed multi-counter `Next` clauses.

- `Next j,,i` now reports the missing middle counter and still carries `i` to the enclosing `For` parser.
- `Next ,i` now reports the omitted innermost counter while preserving the following outer counter.
- Repeated commas are consumed as malformed counter slots rather than leaking punctuation into the enclosing statement parser.
- Added table-driven source-level regressions asserting the nested loop AST remains intact, the statement following the loops is preserved, and exactly one `PAR123` diagnostic is emitted.

The change is limited to parser error recovery. It does not broaden the accepted VBA grammar or claim Office differential compatibility.

## Commits

- Parser recovery: `b204725c5a556d26f745dee657daa6267f06c160`
- Leading omitted counter preservation: `f9bed714c3946cc6804db80a15125c5a8184ecfe`
- Regression tests: `5ace1d8a70d2833762b7590ebe2019e56b4f611d`

## Verification

No local Go toolchain execution is available in this session. No push workflow run was returned for the final test commit at the time of this record. Therefore gofmt, focused tests, full `go test ./...`, race, vet, and Windows Automation remain unverified.
