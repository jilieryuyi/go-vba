# LP-05 continuation — Binary partial Put state and retry — 2026-12-19

## Change

- [x] Add `TestBinaryPutPartialWriteTracksAcceptedBytesAndCanRetry` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Exercise an explicit-position Binary Put where the provider accepts a prefix and returns a nil error; verify the interpreter normalizes the short count to `io.ErrShortWrite`.
- [x] Assert only accepted bytes are visible, Loc reflects the end of the accepted prefix, and the stream cursor is not advanced to the requested end.
- [x] Restore the normal provider and retry at the same explicit position; verify the final bytes, Loc, and cursor.
- [x] Keep Binary and Random Get/Put/Seek tests in the existing file-I/O module test file.

## Classification

This is host-provider contract/error-path coverage. The partial physical write cannot be rolled back generically through `io.Writer`; the implementation reports the short write and records the accepted byte extent. This test does not claim an additional MS-VBAL feature or increase the language-protocol coverage percentage.

## CI

- Test commit: `ea7f1eff0a9496b039a84e05f4b70dfdbc4262fb`.
- [ ] Await focused/full Go tests and Windows native Automation on Actions. No local execution result is available from this GitHub-only edit path; do not claim a pass without runner logs.

## Next

1. Add invalid `io.Writer` byte-count tests (negative and greater-than-buffer) and verify no fabricated Loc update.
2. Review the difference between partial count plus non-nil error and partial count plus nil error for Binary and Random Put.
3. Return to normative LP-05 Random record padding, record length, and error precedence after provider-contract tests.
