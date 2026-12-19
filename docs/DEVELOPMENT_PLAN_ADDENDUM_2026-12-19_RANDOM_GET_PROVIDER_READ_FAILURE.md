# Development Plan Addendum — 2026-12-19 Random Get Provider Read Failure

## Priority and scope

- Priority: P0 language-protocol/file-I/O boundary audit (MS-VBAL §6.1.2.5.1.3 Random/Binary EOF behavior; host stream errors are a separate provider contract).
- Scope: a Random-mode Get whose provider returns a partial byte count together with a non-EOF I/O error, followed by retry after provider recovery.

## Progress

- [x] Reuse the existing `prefixThenErrorReadVBAStream` helper and add the regression to `internal/interpreter/get_put_file_test.go`.
- [x] Verify the non-EOF provider error is not converted into physical EOF.
- [x] Verify the previous EOF state is preserved for both prior false and prior true states.
- [x] Verify Loc remains the last successfully completed record, rather than publishing the partially read record.
- [x] Restore the provider and retry the same explicit record; verify the full record bytes, Loc, EOF, and cursor.
- [ ] Execute focused and full Go tests with actionable runner output.
- [ ] Extend provider fault injection to seek failure, zero-progress reads, and errors accompanying a full byte count.

## Status

Implementation behavior is unchanged; this increment adds a regression for an existing state distinction. The test is committed but has not yet been executed. No passing test result is claimed.

## Protocol boundary

MS-VBAL EOF semantics concern whether a complete record can be read. A provider-specific I/O error is not silently equated with physical EOF. This test records the intended boundary in the Go stream adapter and does not assert that every provider error has identical retry/rollback behavior.

## Test ownership

All Random/Binary Get/Put record and byte-transfer tests remain grouped in `internal/interpreter/get_put_file_test.go`.
