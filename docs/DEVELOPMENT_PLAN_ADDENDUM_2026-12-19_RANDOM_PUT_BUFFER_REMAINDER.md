# Development Plan Addendum — 2026-12-19 Random Put Buffer Remainder

## Priority and scope

- Priority: P0 language-protocol conformance, file I/O (MS-VBAL §5.4.5.11 Put Statement).
- Scope: Random-mode `Put` with a payload shorter than the configured record length.
- Normative behavior: a short Random-mode write consumes the configured record length for positioning; MS-VBAL §5.4.5.11 explicitly says the remaining bytes written are undefined. It does not require preserving old bytes or zero-filling the remainder.
- Compatibility reference: the Microsoft VBA Put help describes the unused suffix as existing file-buffer contents. Treat that as user-facing/runtime compatibility guidance, not as a normative MS-VBAL guarantee.

## Progress

- [x] Audit `PutFileRecord`: it writes only the serialized payload and extends the logical file extent to the record boundary without overwriting an existing suffix.
- [x] Add regression coverage to the existing `internal/interpreter/get_put_file_test.go` module test file.
- [x] Cover short writes to two consecutive pre-existing records, asserting untouched suffix bytes and exact next-record cursor positions.
- [x] Add a source-level Random Put String case, verifying the two-byte length descriptor, payload, and untouched pre-existing record suffix.
- [x] Add a source-level Random Put Variant String case, verifying VarType + two-byte string length + payload, exact preservation of the pre-existing record suffix, and Get round-trip.
- [x] Add a source-level Binary Put ordinary String case at an explicit byte position, verifying raw bytes without a length descriptor, untouched trailing bytes, and the resulting byte cursor.
- [x] Correct the implementation comment to distinguish MS-VBAL's undefined remainder bytes from the legacy VBA help's existing-buffer behavior; preserving existing bytes is an implementation compatibility choice, while newly allocated bytes remain provider-owned.
- [ ] Execute the focused regression and `go test ./...` with actionable runner output.
- [x] Audit existing provider-specific resize/write failure and partial-write visibility tests; record these as host-stream failure semantics, not VBA guarantees.
- [ ] Capture reference VBA behavior for pre-populated record suffixes and records extending beyond EOF before treating existing-buffer preservation as a compatibility requirement.

## Status

Implementation behavior unchanged; a missing protocol regression was added. The new test has not yet been executed locally or by CI, so no passing result is claimed. CI failures or unavailable runners do not block the next protocol task.

## Test ownership

All Random/Binary Get/Put record and byte-transfer cases remain grouped in `internal/interpreter/get_put_file_test.go`. No new test file was introduced.

## References

- [MS-VBAL §5.4.5.11 Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca) — normative: bytes remaining in a short Random record are undefined.
- [Microsoft VBA Put statement reference](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement) — compatibility guidance: unused Random record suffix is described as existing file-buffer contents; variable-length strings carry a two-byte length descriptor.
- [Visual Basic Put Statement reference](https://documentation.help/MS-VBA-Constants/vastmput.htm)
