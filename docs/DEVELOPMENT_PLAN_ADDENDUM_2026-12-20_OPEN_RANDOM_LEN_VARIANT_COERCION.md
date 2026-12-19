# Open Random Len Variant and numeric-literal coercion — 2026-12-20

## Priority
- P0 — MS-VBAL file statement conformance; continue LP-05 and the shared Let-coercion path.
- Keep all Open Len source-level regressions in `internal/interpreter/builtin_file_io_test.go`.

## Scope and protocol cases
- Extend the existing Open Random Len Integer Let-coercion matrix only for source/target combinations not already covered.
- Existing Boolean True/False, Null (VBA error 94), Error Variant (VBA error 13), Empty, ordinary numeric String, and numeric midpoint coverage was audited; do not duplicate those cases.
- Cover Date serial and numeric/scientific-notation inputs, including numeric Strings with fractional midpoint values.
- For rejected values, assert that coercion/range validation happens before provider stream creation and file-number registration.
- For accepted values, assert the resulting Random record length and close the file number.

## Progress
- [x] Add the consolidated source-level case matrix to the existing file-I/O test module file; no new test file created.
- [x] Preserve the existing Empty/String/midpoint/overflow/boundary tests.
- [ ] Run focused Open Len tests and full `go test ./...` on a runner that actually starts jobs.
- [ ] Confirm Date/Boolean/Null/Error behavior against the normative MS-VBAL conversion rules and a reference VBA runtime before marking semantic coverage complete.
- [ ] Continue with the remaining Open Len numeric source/target and locale-sensitive string conversion boundaries.

## Commit
- Regression matrix: `a3a60fcaca1eabcc974745efcdadee4709d7b159`.

## Status
- Test authoring is committed; execution and independent runtime/spec verification are pending.
- This increment does not claim that Open Len or LP-05 is complete, and does not change production behavior.

- [x] Correct the Date fixture to `#1/1/1900#`, whose VBA/OLE Automation serial is 2; the previous `#1/2/1900#` expectation was off by one day. Fixture correction commit: `da71f69b4d7bfa755f4c177518ef852199d7cd1c`.

- [x] Add numeric-String fractional midpoint cases (`"1.5"` -> 2 and `"2.5"` -> 2) to the existing Open Len test function, verifying Integer banker's rounding through the source-level Open statement. Commit: `a7a7e53ec2a336810dd2ca47ce4a63fb4525ca17`.
- [x] Extend the same consolidated source matrix with exponent-form numeric literals and numeric Strings at both midpoint values (`1.5E0` and `2.5E0`), asserting midpoint-to-even coercion. This is an incremental regression expansion; execution remains pending.
- [ ] Execute the focused test and full suite; CI remains queued, so no pass is claimed.


## 2026-12-20 — Open mode/access acceptance and defaults

- [x] Extend the existing `internal/interpreter/builtin_file_io_test.go` source-level suite to cover all ten valid explicit mode/access pairs: Input/Read, Output/Write, Append/Write, Append/Read Write, and all three access values for Binary and Random.
- [x] Cover the implied access defaults for all five modes and the omitted-mode default of Random with Read Write access.
- [x] Strengthen invalid Input/Output/Append mode-access source cases to assert exact VBA error 54 (Bad file mode), and verify rejection occurs before provider creation or file-number registration.
- [x] Keep all cases in the existing file-I/O module test file; no new test file.
- [ ] Run focused Open tests and full `go test ./...`; queued CI runs have not yet supplied an executed runner result.
- [ ] Continue the normative audit of Open's Lock behavior and mode/access operation permissions (Get/Put/Input/Print/Seek/Width/Lock/Unlock), keeping those separate from Open static validation.
- Normative basis: MS-VBAL §5.4.5.1 Open Statement, static semantics and mode/access operation matrix: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/29a62f38-5bf6-4e08-9dae-0094e377058b
- Test commits: `fcd4f8b5576fb007c257305a2fb7eef0db54e45e`, `9827311e41a007c4de7225b335dd90cb7f54589e`.
- Status: source-level regression cases are committed; execution remains unverified. This closes only the tested Open mode/access static-semantics matrix, not all of LP-05 or overall language protocol coverage.


## 2026-12-20 — Enforce the complete Open mode/access operation matrix

- [x] Add one centralized `validateVBAFileOperation` policy for the MS-VBAL §5.4.5.1 matrix.
- [x] Enforce Get and Put permissions for Binary and Random APIs.
- [x] Enforce Input # and Line Input # permissions, including the specification's Binary-mode Read/Read Write cases.
- [x] Enforce Print # and Write # permissions for Output and Append.
- [x] Enforce Seek, Width #, Lock, and Unlock mode/access permissions.
- [x] Add one table-driven matrix test covering all 9 operations × 5 modes × 3 access values in the existing `builtin_file_io_test.go`; no new test file.
- [ ] Run focused file-I/O tests and the full Go suite. CI is still queued and has not produced runner logs; no test pass is claimed.
- [ ] Audit FileLen/LOF/EOF/Loc/FreeFile/Close and error precedence separately; they are not rows in the Open §5.4.5.1 operation matrix.
- [x] Add direct entry-point integration cases for Binary Input #, Binary Line Input #, and rejected Append Input #; verify rejected Input leaves the stream position unchanged.
- Implementation commits: `097fac83e511caaddb46723b170844cfcefe113e`, `cdf18496fcf060b15c4470566ad1bf98b60fd7db`, `8a8a80899a7624a92d15312d3becce17ab8ca528`, `09c184ddbad96088e1a97e21d35745cbb645cd75`, `b742a2e835570e34b185a481511561ca14f07fa8`, `38293450999dee3a5e9ff0523ef8d64bf4bccd58`, `1251c19804fb671aca282e061a3ddbf4d9b02af0`.
- Normative basis: [MS-VBAL §5.4.5.1 Open Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/29a62f38-5bf6-4e08-9dae-0094e377058b), operation/mode/access table.
- Status: implementation and matrix test are committed; execution is unverified. The policy test exercises the central matrix and entry points now call the policy, but end-to-end integration and CI remain outstanding.


## 2026-12-20 — Preserve FileLen's pre-Open snapshot failure

- [x] Capture the original Stat error alongside the pre-Open size snapshot on each open file handle.
- [x] When FileLen targets an open file whose pre-Open Stat failed, return that captured error rather than re-statting and reporting a live post-Open size that violates the snapshot contract.
- [x] Keep LOF as the current open-stream length query; add a regression case where Append modifies the file after a pre-Open metadata permission failure.
- [x] Verify the preserved host error still maps to VBA error 70 in the regression test.
- [x] Add the successful pre-Open snapshot case for Append: FileLen remains the original byte count after writes while LOF reports the live size.
- [ ] Run focused FileLen/LOF tests and full Go suite; Actions runner results are not yet available.
- Normative basis: MS-VBAL §6.1.2.5.1.2 FileLen: for an already-open file, the result is its size immediately before Open; Microsoft reference: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/filelen-function
- Implementation commits: `21474039d031d6b5e3d184ca7a4ffa3989fc4d5e`, `c9cc01403e0620bd4718edd08cadfb333d358aac`, `fefd45d11c82f0ae6d00676b5ce353c257d9ef64`, `0f93f59b0f949c71d5828a6283fc7aa1cf2c7169`.
- Status: source and regression test committed; runtime/CI execution remains unverified.


## 2026-12-20 — Correct Random-mode Loc regression semantics

- [x] Cross-check Loc against Microsoft's VBA reference: Random mode reports the number of the last record read from or written to the file; Seek only changes the next record position.
- [x] Correct the existing regression assertion that incorrectly expected Loc to follow a Seek target.
- [x] Extend the consolidated file-I/O test to verify initial Loc=0, Seek does not change Loc, successful Get updates Loc, a subsequent Seek preserves the previous completed record, and successful Put updates Loc.
- [ ] Run focused Random Get/Put/Loc tests and the full Go suite; CI jobs remain queued without runner logs.
- Normative reference: https://learn.microsoft.com/en-us/office/vba/Language/Reference/user-interface-help/loc-function
- Implementation commits: `d46062ca09dd610226e0718cf969b167d2a443f3`, `4ecb0b5d86d30d2f6df68fa96b9e410f9e43a57d`.
- Status: regression correction committed; runtime/CI execution remains unverified.


## 2026-12-20 — Align Random EOF regression with the last-Get contract

- [x] Verify the authoritative MS-VBAL/VBA wording: for Random and Binary files, EOF remains False until the last executed Get cannot read an entire record; seeking beyond EOF alone does not set EOF.
- [x] Correct the contradictory read-only Random seek regression that previously expected EOF=True immediately after Seek beyond the file.
- [x] Extend the regression to assert EOF=False after Seek, EOF=True only after an incomplete Get, and unchanged LOF throughout.
- [ ] Run focused Random/Binary EOF tests and the full Go suite; GitHub Actions runner availability still needs verification.
- Normative references: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/ (EOF function semantics, §6.1.2.5.1.3); https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/eof-function
- Implementation commit: `257cd7f48e3dbe6cffa25853bc16087ceb9e0e69`.
- Status: regression corrected and committed; runtime/CI execution remains unverified.


## 2026-12-20 — Sequential Line Input EOF boundary coverage

- [x] Audit sequential EOF calculation against the stream cursor and file length, including the Line Input CR lookahead path.
- [x] Add table-driven regressions for empty files, unterminated final lines, LF and CR terminators, CR lookahead with a following line, and empty lines before remaining data.
- [x] Assert EOF immediately after each consumed line so CR lookahead cannot silently consume the first byte of the next line or report EOF too early.
- [ ] Run focused and full Go tests; Actions execution is still pending runner availability.
- Implementation commits: `a074534caad47c2e98a11c9a62f4c543e4976edc` (test coverage), `1cca178baaae1c5e57850a15383105a80c8fdf8c` (fixture escape cleanup).
- Status: boundary regressions committed. No production behavior change was made because the audited CR lookahead path restores a non-LF byte and EOF is derived from the resulting stream cursor.


## 2026-12-20 — Clear deferred Input read errors after lookahead rollback

- [x] Reproduce the legal Reader case where Read returns one byte together with `io.EOF`, then Input # performs CR lookahead and seeks back to preserve the next field's first byte.
- [x] Clear the deferred read error whenever Input # successfully rewinds a lookahead or delimiter byte; otherwise the next field could observe a stale EOF before rereading the restored byte.
- [x] Apply the state reset to every backward-seek path in `readInputFieldFileNumber`, including CRLF probes and non-delimiter lookahead.
- [x] Add a regression in the existing `builtin_file_io_test.go` using the existing data-plus-error stream helper; verify both quoted first field and following unquoted field are read intact.
- [ ] Run focused file-I/O tests and the full Go suite; Actions runner execution remains to be checked.
- Normative context: [MS-VBAL §5.4.5.10 Input Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/f41b8636-a3f5-4501-b1a9-78058017c232) requires fields to be consumed in order from the current file pointer; Microsoft documents Input # field delimiters and EOF behavior.
- Implementation commits: `8b8556902a460514fcaa543591e10069b5b1b8e4`, `92a569eb1d39c9b82e3d0f15490fc4aacdc22f31`; regression commit: `5a427b6935bf8f1a2468e4599d17f99cfcd3626f`.
- Status: fix and regression committed; runtime/CI verification is pending.

- Follow-up regression expansion: the same deferred-EOF/CR-rewind scenario now runs through quoted String, numeric, and unquoted String field parsers in the existing consolidated test file. The fixture uses actual CR bytes (not the two-character backslash-r sequence). Commits: `5ab948df578ecf55a73cb89aef9b562f997c0329`, `939a2015343e28a7c76837c445a61daf7df037af`, `2617a0c75dfad4e764177858aa22797b8e90c080`.

## 2026-12-20 — Input # unquoted String delimiter semantics

- [x] Compare the String branch against MS-VBAL §5.4.5.10: an unquoted String field consumes characters through the next comma; CR/LF are not field terminators in this branch.
- [x] Correct `readInputFieldFileNumber` so physical line endings remain part of an unquoted String field until a comma is consumed.
- [x] Raise Input past end of file when an unquoted String field reaches EOF before its required comma delimiter.
- [x] Add regressions in the consolidated `internal/interpreter/builtin_file_io_test.go`: multiline unquoted String content through comma, following field boundary, and unterminated field EOF.
- [ ] Run focused and full Go tests; Actions runner execution is pending.
- Normative source: [MS-VBAL §5.4.5.10 Input Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/f41b8636-a3f5-4501-b1a9-78058017c232). The Microsoft VBA Input # reference also describes comma-delimited fields and Input past EOF behavior.
- Implementation commit: `c4dd210ae21bced38ed6eb1816b00a4060189973`; regression commits: `2d8fd362e69a68e597fa55695b5a0f62a783588f`, `7e84e962fd5c35aea2853f8d9a8606a50bbab504`.
- Status: implementation and regression tests committed; runtime/CI verification pending.

## 2026-12-20 — Numeric Input # EOF boundary

- [x] Compare numeric-field scanning with MS-VBAL §5.4.5.10: numeric input continues until a terminating non-numeric character is read; an EOF encountered while scanning for that terminator is Input past end of file (error 62).
- [x] Correct typed numeric Input # parsing to return `ErrInputPastEnd` when EOF arrives before a terminating character instead of silently accepting a truncated final field.
- [x] Add consolidated regressions for an unterminated final numeric token and for a comma-terminated numeric field followed by a String field.
- [ ] Run focused/full Go tests; CI runner execution remains pending.
- Normative source: [MS-VBAL §5.4.5.10 Input Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/f41b8636-a3f5-4501-b1a9-78058017c232).
- Implementation commit: `8d7498c58821b5f8ef4d180295988551c99abb19`; regression commit: `6c661ea7b5e4680aa3281d782dd12d48ab3d0659`.
- Status: implementation and regression tests committed; runtime/CI verification pending.


## 2026-12-20 — Open static-semantics audit and next LP-05 gate

- [x] Re-audit `main` source tests: `TestOpenSourceAcceptsEveryNormativeModeAccessPair` covers all ten explicit valid mode/access pairs, all five implicit access defaults, and the omitted-mode Random/Read Write default.
- [x] Confirm `TestOpenSourceRejectsModeAccessCombinations` exercises invalid Input/Output/Append access through the source parser/interpreter and asserts VBA error 54 before provider creation or file-number registration.
- [x] Confirm the centralized `validateVBAFileOperation` matrix covers Get, Put, Input, Line Input, Print, Write, Seek, Width, Lock, and Unlock across five modes and three access values; direct Binary Input/Line Input entry-point integration cases are present.
- [x] Keep all these cases consolidated in `internal/interpreter/builtin_file_io_test.go`; no test file was added.
- [ ] Focused file-I/O tests and full Go suite remain unverified. Push run #25778 (run ID `50510468834`) for HEAD `cba4f8b03273f872fec023ac35a2dc91373613af` is queued; both Go 1.23 and Windows native Automation jobs have no steps/logs. Do not claim a test pass.
- [ ] Next LP-05 work: finish the separate Open lock-clause audit (including omitted/default Shared behavior and restrictive-lock capability/error precedence), then continue FileLen/LOF/EOF/Loc/FreeFile/Close conformance and source-level error precedence.
- Status: Open mode/access static-semantics matrix is covered at source/test level; execution evidence is pending. LP-05 and overall 100% protocol coverage remain in progress.


## 2026-12-20 — Open default Shared lock provider compatibility

- [x] Add a source-level table-driven regression for omitted Lock and explicit `Lock Shared` across Input, Output, Append, Binary, and Random modes.
- [x] Run each case against a legacy `FileSystemIO` provider that does not implement optional `FileSystemIOLocking`; verify Open succeeds and the registered handle records `VBAFileShared`.
- [x] Keep the cases in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests and the full Go suite; Actions runner execution remains pending and no pass is claimed.
- [ ] Continue LP-05 with restrictive Open Lock provider failures/error mapping, then FileLen/LOF/EOF/Loc/FreeFile/Close clause-level gaps.
- Status: default/explicit Shared compatibility has source-level regression coverage; runtime validation remains pending. Overall protocol coverage remains unmeasured and below the 100% target until LP-01 clause accounting is complete.


## 2026-12-20 — Restrictive Open Lock source failure

- [x] Extend the existing Open lock capability regression through source parsing/execution: a VBA `Open ... Lock Read` request against a legacy provider lacking `FileSystemIOLocking` must fail.
- [x] Assert the unsupported restrictive lock fails before provider stream creation and file-number registration.
- [x] Keep the case in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests and the full Go suite; Actions run #25881 (ID `50516293621`) is queued with Go 1.23 and Windows native Automation jobs lacking runner steps/logs, so no pass is claimed.
- [ ] Validate host-provider error mapping for restrictive lock failures against MS-VBAL/runtime behavior; continue LP-05 file-query and Close boundaries.
- Status: source-level failure-path coverage added; runtime validation and exact VBA error mapping remain open.
