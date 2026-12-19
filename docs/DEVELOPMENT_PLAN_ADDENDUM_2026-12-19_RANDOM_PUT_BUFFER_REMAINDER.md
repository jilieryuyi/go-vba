# Development Plan Addendum — 2026-12-19 Random Put Buffer Remainder

## Priority and scope

- Priority: P0 language-protocol conformance, file I/O (MS-VBAL §5.4.5.11 Put Statement).
- Scope: Random-mode `Put` with a payload shorter than the configured record length.
- Normative behavior: a short Random-mode write advances on record-length boundaries; the bytes between the supplied payload and the next record boundary are the existing file-buffer contents, not an instruction to clear the remainder. The legacy Visual Basic Put reference describes this as padding from the existing file buffer; MS-VBAL defines the record-boundary behavior.

## Progress

- [x] Audit `PutFileRecord`: it writes only the serialized payload and extends the logical file extent to the record boundary without overwriting an existing suffix.
- [x] Add regression coverage to the existing `internal/interpreter/get_put_file_test.go` module test file.
- [x] Cover short writes to two consecutive pre-existing records, asserting untouched suffix bytes and exact next-record cursor positions.
- [ ] Execute the focused regression and `go test ./...` with actionable runner output.
- [ ] Extend the matrix to provider-specific resize/write failures and partial-write rollback/visibility semantics, strictly separating normative VBA behavior from the host stream contract.

## Status

Implementation behavior unchanged; a missing protocol regression was added. The new test has not yet been executed locally or by CI, so no passing result is claimed. CI failures or unavailable runners do not block the next protocol task.

## Test ownership

All Random/Binary Get/Put record and byte-transfer cases remain grouped in `internal/interpreter/get_put_file_test.go`. No new test file was introduced.

## References

- [MS-VBAL §5.4.5.11 Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca)
- [Visual Basic Put Statement reference](https://documentation.help/MS-VBA-Constants/vastmput.htm)
