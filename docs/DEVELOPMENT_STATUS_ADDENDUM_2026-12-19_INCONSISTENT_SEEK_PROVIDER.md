# LP-05 continuation — inconsistent successful Seek provider results — 2026-12-19

## Change

- [x] Add `inconsistentSeekResultVBAStream` to the existing `internal/interpreter/get_put_file_test.go`. It moves the backing cursor but returns an incorrect successful absolute-seek position once.
- [x] Add one consolidated Binary/Random Get regression proving that a mismatched successful seek is rejected before bytes are read or a VBA value is published.
- [x] Assert the failed operation restores the original cursor and preserves Loc/EOF state.
- [x] Retry after the provider resumes honoring the `io.Seeker` contract; verify the expected bytes/record, cursor-derived Loc, and EOF state.
- [x] Keep all cases in the existing Get/Put module test file; no additional test file.
- [ ] Obtain focused and full Linux/Windows test execution from Actions. Do not claim a pass while runners remain queued.

## Protocol classification

This is defensive validation of the Go `io.Seeker` provider contract. It protects the implementation of VBA Binary/Random Get positioning but does not itself add an MS-VBAL language feature or increase the protocol coverage percentage.

## Next LP-05 items

1. Audit malformed provider Seek return values for current-position queries and ensure negative results are rejected before VBA state changes.
2. Audit partial and impossible Write byte counts for Binary and Random Put, including whether provider mutations are observable and what retry guarantees are supportable.
3. Continue normative Random record length/padding and error-precedence review separately from host-provider behavior.

## Commit

- Test: `efef4dc65be02a2ea9e1565ccbff0bed7af438fd`.
