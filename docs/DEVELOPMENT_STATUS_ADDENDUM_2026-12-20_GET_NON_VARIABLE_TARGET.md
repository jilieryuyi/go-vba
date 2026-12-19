# Development status addendum — Get non-variable target (2026-12-20)

- [x] Continued directly on `main`.
- [x] Added `TestBinaryGetRejectsNonVariableTargetBeforeReading` to the existing `internal/interpreter/get_put_file_test.go` module test file.
- [x] The source regression parses `Get #151,, 1 + 2`, requires the destination to be rejected as non-assignable, and verifies the open handle remains registered and the stream position/payload remain unchanged.
- [x] Updated `docs/DEVELOPMENT_PLAN.md` and added a focused plan addendum.
- [ ] Focused and full Go test execution remain pending; no local execution was performed and no pass is claimed.
- [ ] Continue Get static-semantics coverage for Object/class destinations and recursively incompatible UDT declarations.
- [ ] Continue broader file-I/O clause audit after the Get target boundary.

## Commits

- Test: `7cab19ca5e80227ff45ef3969825cbe4fddea9af`.
- Main plan update: `73fae4594d9252be7ec55c514a831904a0550a7c`.
- Plan addendum: `2ee4df46eccec1116beff50ed016c3b47923a4ec`.

## CI

- Push run #25982 (ID `50521675614`) for the test commit is queued. Both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` are queued with no conclusion yet.
- Subsequent plan documentation runs #25983 and #25984 are also queued.
- This is runner queue state, not a pass or a source failure. Recheck job steps/logs before reporting validation.

## Protocol coverage

- Scope: MS-VBAL §5.4.5.12 variable-expression destination classification; non-variable expression rejection is now explicitly represented.
- Object/class static exclusions and recursively incompatible UDT layouts remain open.
- LP-05 and overall language-protocol coverage remain in progress; 100% coverage is not claimed.
- Test organization constraint preserved: no new test file was created.

## 2026-12-20 — Get Object destination exclusion

- [x] Add Object-variable destination regression in `internal/interpreter/get_put_file_test.go`.
- [x] Verify rejection occurs before stream consumption; file handle and bytes remain unchanged.
- [x] Confirmed by source inspection that `executeGetFile` validates supported destination layout/value size before provider read; Object has no supported fixed file representation.
- [ ] Named-class declaration-level exclusion and recursive UDT compatibility remain to be audited.
- [ ] Focused and full Go/Windows CI execution remain pending.
- Test commit: `e17d73d6c6f21a11cf6a9fbe318377958dda7ef3`.

## 2026-12-20 — Nested UDT identity preservation

- [x] Extended the existing nested UDT Binary Get/Put source test to assert the decoded `Nested` member's `UserDefinedTypeIdentity` equals the registered child layout identity.
- [x] Kept the assertion in the existing module test file.
- [ ] Focused/full tests remain unverified because recent Actions runs #25982–#25988 are queued and their jobs have not started.
- Test commit: `d4aeeaacbec6f0da420ad3a41e10927f24b848ea`.

## 2026-12-20 — UDT array Get identity failure atomicity

- [x] Extended the existing mismatched UDT-array Get regression with a four-byte payload.
- [x] Asserted rejection preserves the open file, cursor position (0), and original bytes.
- [x] Kept the case in `internal/interpreter/get_put_file_test.go`.
- [ ] Test execution awaits GitHub Actions runners; no pass claimed.
- Test commit: `5edcf4e62baa096b2bc9a04fcc65a367f1670095`.

## 2026-12-20 — Dynamic UDT array nested identity

- [x] Dynamic UDT array Random Get/Put regression now uses a child UDT with an explicit declaration identity.
- [x] Asserted the decoded nested `Position` field retains that identity for each array element.
- [x] No new test file.
- [ ] Execution pending CI runner availability; no pass claimed.
- Test commit: `00cbe28f289c9f9000e40941612ed28df2dc9f9e`.

## 2026-12-20 — Atomic rejection of nested UDT identity mismatch

- [x] Added a Random dynamic-UDT-array Put regression with a mismatched nested `Coordinate` declaration identity.
- [x] Confirmed by assertions that a rejected Put leaves pre-existing file bytes and cursor unchanged and leaves the file open.
- [x] Test remains in the consolidated `get_put_file_test.go`.
- [ ] CI execution pending; not yet reported as passing.
- Test commit: `32612d21e4eeb190a23aae1d9718f9bdaaf49b4c`.

## 2026-12-20 — Fixed nested UDT-array Put identity rejection

- [x] Added Binary and Random subtests for a valid parent UDT containing a fixed array whose child UDT declaration identity is incompatible with the registered layout.
- [x] Asserted failure leaves existing bytes unchanged, cursor at its initial position, and file open.
- [x] No new test file; consolidated in `get_put_file_test.go`.
- [ ] CI pending; execution has not been confirmed.
- Test commit: `de0deb8dcd90fcf61651da03afcfedae65efdabf`.

## 2026-12-20 — Three-level nested UDT Put coverage

- [x] Added Binary and Random cases where the root and intermediate UDT identities match, but the third-level nested value identity differs.
- [x] Confirmed test assertions cover unchanged bytes, cursor position zero, and open-file state on rejection.
- [x] Reused the existing consolidated Get/Put test file.
- [ ] CI/test execution pending.
- Test commits: `5e0a7e4b8e7c5dbead601382789cff525bb659b2`, `fbd57499ff4018bbac8a22f00e52226c25ed2476`.

## 2026-12-20 — Three-level nested UDT Get coverage

- [x] Added Binary and Random cases with malformed fixed-String data in the third nested UDT level.
- [x] Asserted that leaf, middle, and root destination fields are not partially committed.
- [x] Asserted source bytes unchanged, stream reaches the end of the complete malformed payload, and file remains open.
- [x] Kept all Get/Put tests in the consolidated module test file.
- [ ] CI/test execution pending.
- Test commit: `1ad8dbbdef6c85d80091acf679845f3a67c130b7`.

## 2026-12-20 — Mixed nested/fixed-array Put coverage

- [x] Added Binary and Random failure-atomicity cases for a declaration identity mismatch inside a fixed UDT array nested under an ordinary UDT field.
- [x] Confirmed assertions cover unchanged bytes, unchanged initial cursor, and open-file state.
- [x] Kept the test in `internal/interpreter/get_put_file_test.go`.
- [ ] CI/test execution pending.
- Test commit: `3a50ea0c62779f1f298c9055f0e516b810190641`.

