# Development Status Addendum — 2026-12-19 Random Put Short-Write Recovery

## Plan checkpoint

- Parent plan: LP-03 (Random/Binary Put behavior) and LP-05 (file-pointer and failure semantics).
- Priority: P0 language-protocol behavior; P1 host-provider failure characterization.
- Test ownership: keep all Random/Binary Get/Put tests in `internal/interpreter/get_put_file_test.go`.

## Progress

- [x] Cover a provider returning a short byte count with a non-nil error (existing `TestRandomPutPartialWriteDoesNotAdvanceToNextRecord`).
- [x] Add coverage for the Go `io.Writer` short-write case where the provider returns a short byte count and nil error; require the interpreter to surface `io.ErrShortWrite`.
- [x] Verify the accepted prefix is visible after failure, the stream remains at the actual accepted-byte position, and Random `Loc` is not advanced for an incomplete record.
- [x] Retry the same Random record and verify the complete retry overwrites the partial prefix, advances to the next record boundary, and publishes the completed record in `Loc`.
- [x] Add the matching Binary-mode short-write case: verify actual accepted-byte `Loc`/cursor semantics, then retry at the same explicit byte position and verify the final payload.
- [x] Characterize full-count-plus-error provider results for Random and Binary Put: accepted payload bytes and `Loc` are retained, while the provider error is returned and no Random next-record seek is attempted.
- [x] Reject negative and over-reported provider write counts for both Binary and Random Put without changing file bytes or publishing a new `Loc`.
- [x] Reuse the existing provider wrapper and existing module test file; no new test file.
- [ ] Execute focused tests and `go test ./...` with actionable runner output.

## Contract distinction

The partial-write visibility and retry assertions characterize the current host stream-provider contract; they are not presented as normative VBA requirements. The language-level contract remains that a successful Random `Put` consumes one complete record and updates the record position. Provider errors and partial writes are implementation failure behavior and must remain separately tracked.

## Status

Implementation test added; runtime execution is unverified. CI failures or unavailable runners do not block the next protocol task and are not counted as passing tests.
