# Development Status Addendum — 2026-12-19 Get Non-EOF Provider Errors

## Plan checkpoint

- Parent plan: LP-05 (file-pointer, EOF, and failure semantics) and LP-03 (Binary/Random Get behavior).
- Priority: P0 state-transition correctness; provider-specific error characterization remains distinct from normative VBA EOF rules.
- Test ownership: all Binary/Random Get/Put cases remain in `internal/interpreter/get_put_file_test.go`.

## Progress

- [x] Add one table-driven regression for Binary and Random Get when the stream provider returns a partial payload and a non-EOF error (`io.ErrClosedPipe`).
- [x] Verify the original provider error is preserved and the consumed prefix is returned only by the low-level file API.
- [x] Verify the error does not set VBA EOF; EOF represents incomplete reads caused by physical EOF, not arbitrary provider failures.
- [x] Verify Binary Loc reflects bytes consumed, while Random Loc remains at the last completed record.
- [x] Verify the underlying stream cursor reflects the actual consumed prefix.
- [x] Verify a later non-EOF provider failure clears an earlier physical-EOF state for both Binary and Random Get, while retaining each mode's Loc and cursor semantics.
- [x] Cover a provider that repeatedly returns (0, nil): Binary and Random Get surface `io.ErrNoProgress`, do not set EOF, and preserve Loc and the underlying cursor.
- [x] Verify a non-EOF provider failure after a prior successful Get preserves the last completed Loc in both Binary and Random modes while exposing only the physically consumed prefix and cursor.
- [x] Cover Binary Get with an explicit 1-based Position under partial physical EOF, checking consumed-byte Loc/cursor and successful retry at a different Position clears EOF.
- [x] Cover source-level Binary `Get #, position, variable` truncation: destination remains unchanged while Loc, EOF, and the physical cursor reflect the partial read.
- [x] Keep related tests in the existing Get/Put module test file; no additional test file beyond this focused status record.
- [x] Cover zero-byte Binary Get in implicit and explicit-position forms: EOF is cleared without consuming bytes, and the prior Loc is retained.
- [x] Cover Random Get after an incomplete explicit record: Loc remains at the last complete record, and a subsequent omitted-record Get retries that record, clears EOF, and advances only after success.
- [x] Cover invalid Random record numbers (zero, negative, and beyond VBA Long range) without changing EOF, Loc, or stream cursor; a valid record starting at physical EOF sets EOF while retaining the last completed Loc.
- [x] Cover Binary Get at exact physical EOF and beyond EOF using explicit 1-based positions; both return an empty payload with EOF=true, retain the last Loc, and expose the actual seek position.
- [x] Exercise Random Get truncation at every possible partial-prefix length for a four-byte record, verifying the destination remains unchanged and EOF/Loc/cursor reflect the incomplete read.
- [ ] Run the focused test and `go test ./...` on a functioning runner; runtime execution is not yet verified.

## Contract distinction

This test characterizes how non-EOF host-provider errors map to interpreter state. It does not claim that arbitrary provider errors are defined by MS-VBAL. Normative EOF behavior remains tied to the language's file statement rules and physical end-of-file conditions.

## Status

Regression added and committed; execution pending. CI queue/failure does not block the next protocol item and is not counted as a pass.
