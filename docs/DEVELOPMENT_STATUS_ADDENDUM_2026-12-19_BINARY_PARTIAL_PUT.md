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

## Normative Random record remainder clarification

- [x] Re-audit the existing `TestRandomFileRecordPutPreservesExistingBufferRemainder` rather than adding a duplicate.
- [x] Clarify its comment: retaining existing bytes is this implementation's behavior and matches the VBA Put statement documentation's description of the file buffer.
- [x] Preserve the distinction that MS-VBAL §5.4.5.11 specifies the remaining bytes as undefined. Do not claim deterministic fill bytes as a language-protocol requirement.
- References:
  - [MS-VBAL §5.4.5.11 Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf): Random Put's remaining bytes are undefined; overlong data raises error 59.
  - [VBA Put statement documentation](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement): describes the gap as padded with existing file-buffer contents.
- Classification: the implementation preserves existing bytes, but this test is a compatibility/implementation-behavior regression, not proof of an MS-VBAL-mandated padding value.
- [ ] Continue auditing source-level Random Put serialization and error precedence against the MS-VBAL static/runtime semantics, including the `record-number` Let-coercion and record-length boundary.

## Random Put record-number Long coercion boundary

- [x] Audited the existing `TestFileRecordNumberUsesLongLetCoercion`: midpoint-to-even coercion is already exercised for Random Put/Get and Binary Put/Get; Seek has separate coercion and range coverage.
- [x] Added source-level Random Put rejection coverage for `0.4` (coerces to zero, invalid 1-based record) and `2147483648` (outside positive VBA Long range).
- [x] Added the upper midpoint `3.5` case, proving ties-to-even selects record 4 (complementing the existing `2.5` to record 2 case).
- [x] Verify rejected arguments leave file bytes, stream cursor, and Loc unchanged.
- Classification: language-level argument coercion/range validation coverage, not provider-contract testing.
- [ ] CI execution pending; this GitHub edit path has not run local Go tests.

## Random Seek to implicit Put continuation

- [x] Extended `TestRandomPutExplicitRecordSetsNextImplicitRecord` to cover `Seek #` followed by `Put #` with an omitted record number.
- [x] Assert the seek-selected record is written, the following physical record boundary is reached, and `Loc` reports the completed record.
- Coverage classification: Random file-pointer / implicit record selection behavior. The complementary Seek-to-implicit-Get path was already covered by `TestRandomSeekSetsCurrentRecordForImplicitGet`.
- [ ] CI execution pending; no local Go test run was performed through the GitHub file-edit workflow.

## Random Open Len Integer coercion

- [x] Added `TestOpenRandomLenUsesIntegerLetCoercion` in `internal/interpreter/builtin_file_io_test.go`.
- [x] Covers `Len = 1.5` → 2, `Len = 2.5` → 2, and `Len = 3.5` → 4, asserting VBA Integer midpoint-to-even Let-coercion before Random record-length configuration.
- Protocol basis: MS-VBAL §5.4.5.1 requires the Len expression to be Let-coercible to Integer in the inclusive range 1..32767; Binary ignores the Len clause. Existing tests already cover boundaries 1 and 32767, invalid 0 and 32768, and Binary ignoring an unresolved expression.
- [ ] CI execution pending; no local Go test run was performed through the GitHub file-edit workflow.

## Open Len must Let-coerce to Integer (protocol fix)

- [x] Corrected `executeOpenFile` in `internal/interpreter/context.go` to use `runtime.CInt`, not `runtime.CLng`, for the `Len` expression.
- [x] Added `TestOpenRandomLenUsesIntegerOverflowSemantics`: `Len = 32767.5` rounds to 32768 under banker’s rounding, then overflows the VBA Integer range with error 6 before the provider is opened or a file number is registered.
- [x] Existing midpoint cases (`1.5`, `2.5`, `3.5`) continue to assert ties-to-even; existing range tests cover 1..32767 and Binary ignoring Len.
- Protocol basis: MS-VBAL §5.4.5.1 requires Len to be Let-coercible to declared type Integer, not Long, and then be in the inclusive range 1..32767. §5.5.1.2.1 defines numeric coercion and overflow behavior.
- [ ] CI execution pending; no local Go test run was performed through the GitHub file-edit workflow.

## Open Len source-category coercion coverage

- [x] Added `TestOpenRandomLenUsesLetCoercionForEmptyAndString` in the existing file-I/O test module.
- [x] An uninitialized Variant (`Empty`) coerces to numeric zero, then fails the Open Len 1..32767 constraint before the provider is opened.
- [x] Numeric String values are accepted and coerced to Integer; non-numeric String values raise Type mismatch (13), also before opening the provider.
- [x] Together with the preceding midpoint and overflow cases, coverage now exercises numeric rounding, Integer overflow, Empty, numeric String, invalid String, and Binary's ignored Len clause.
- Protocol basis: MS-VBAL §5.4.5.1 requires Let-coercion to Integer; §5.5.1.2.4 defines String-to-numeric parsing and error 13/6; §5.5.1.2.11 defines Empty-to-numeric as zero.
- [ ] CI execution pending; no local Go test run was performed through the GitHub file-edit workflow.


## Invalid provider Write byte-count contract

- [x] Added invalidWriteCountVBAStream and TestWriteFileNumberRejectsInvalidProviderByteCountsWithoutStateChanges to the existing internal/interpreter/builtin_file_io_test.go.
- [x] Cover negative byte count (-1) and count larger than the supplied buffer (5 for 4 bytes).
- [x] Assert the API reports zero accepted bytes, returns an invalid-count error, and leaves file contents, underlying cursor, and Loc unchanged.
- [x] Keep this provider-contract test in the existing file-I/O module test file; no new test file.
- [ ] Execute focused/full Go tests on a functioning runner; source edit alone is not passing evidence.
- Test commit: 1116f56c681a63000a8968627f62b5379cadfafc.
- Classification: host-provider contract hardening, not an MS-VBAL language feature and not counted toward protocol coverage.
- Next: return to normative LP-05 Random Put serialization/error-precedence audit, especially the interaction among record-number coercion, overlong record error 59, and stream/Loc state on rejected operations.


## Put unopened-file error precedence

- [x] Reordered executePutFile so the evaluated file number is checked for an open handle before the data expression is evaluated.
- [x] Added TestPutRejectsUnopenedFileBeforeEvaluatingDataExpression to the existing internal/interpreter/builtin_file_io_test.go. The source deliberately uses a division-by-zero data expression and verifies Err.Number remains 52 for the unopened file.
- [x] Kept coverage in the existing file-I/O test module; no new test file.
- [ ] Run focused and full Go tests on a functioning runner; no passing result is claimed from GitHub file edits alone.
- Protocol basis: MS-VBAL §5.4.5.11 Runtime Semantics lists error 52 for a file number that is not currently open before defining record-number coercion and mode-specific writes.
- Implementation commit: f695ba557659fcd397fdcc3501accac5a7cc42c3.
- Regression commit: ed1124974ce7e8f7c4d4364fff4b7b553163f5d4.
- Classification: language-level Put runtime error precedence; contributes to protocol conformance coverage, pending executable verification.


## Get unopened-file error precedence

- [x] Moved Get's open-file-number validation immediately after file-number evaluation, before target variable lookup, array sizing, or UDT layout resolution.
- [x] Added TestGetRejectsUnopenedFileBeforeResolvingTarget in the existing internal/interpreter/builtin_file_io_test.go. An unallocated dynamic array target would otherwise fail later validation; with an unopened file, Err.Number must be 52.
- [x] Kept Get regression beside Put/file-I/O error-precedence tests; no new test file.
- [ ] Run focused and full Go tests on a functioning runner; no passing result is claimed from source commits alone.
- Protocol basis: MS-VBAL §5.4.5.12 Get Statement runtime semantics requires the file number to identify an open file; unopened file error 52 takes precedence over target-specific read processing.
- Implementation commit: a390c6cddf9a1b2e8b8baf3ba7f847a0a0fe6d1d.
- Regression commit: 96bbd00417e16f3864bf553660e52c983f2caf4f.
- Classification: language-level Get runtime error precedence; protocol coverage pending executable verification.


## Seek unopened-file error precedence

- [x] Moved Seek's open-file-number validation directly after file-number evaluation and before evaluating the position expression.
- [x] Added TestSeekRejectsUnopenedFileBeforeEvaluatingPosition in the existing internal/interpreter/builtin_file_io_test.go; the position expression deliberately divides by zero and Err.Number must remain 52.
- [x] Corrected the Err.Number assertions in the earlier Put/Get precedence tests to use the existing parseFileIOBuiltinExpr test helper (the previous helper name did not exist).
- [ ] Run focused and full Go tests on a functioning runner; no passing result is claimed from source commits alone.
- Protocol basis: MS-VBAL §5.4.5.3 Seek Statement explicitly raises error 52 for a file number that is not currently open before specifying evaluation and Let-coercion of the position expression.
- Implementation commit: 51bc70aecb689727d0c7e8bd7c383dca0ee7c920.
- Regression-test commit: 93268308e737950406918325deaf9e102ceb6a2e.
- Test-helper correction commit: 13f28dbde3334c95e2426eb6dcaf32b3732a4c37.
- Classification: language-level Seek runtime error precedence; protocol coverage pending executable verification.


## Sequential file statement error precedence audit

- [x] Input # now checks that the file number is open before resolving destination variables.
- [x] Write # and Print # now check that the file number is open before evaluating output expressions.
- [x] Added TestSequentialFileStatementsRejectUnopenedHandleBeforeExpressions with Input target-resolution and Write/Print division-by-zero regressions in the existing file-I/O test file.
- [ ] Run focused and full Go tests; CI runs are queued and no passing result is claimed.
- Protocol basis: MS-VBAL §5.4.5.6, §5.4.5.8, and §5.4.5.10 specify Error 52 for a file number that is not currently open before the statement's data processing.
- Implementation commit: be5266b39910aeb18060a5794bdb9e196d6796b0.
- Regression-test commit: a75a5ad15dd8fbc8e2d9c8ea4c6967c8c8c621b2.
- Classification: language-level file-statement runtime error precedence; protocol coverage pending executable verification.


## Width unopened-file error precedence

- [x] Moved Width's file-handle validation immediately after file-number evaluation and before evaluating the line-width expression.
- [x] Added TestWidthRejectsUnopenedFileBeforeEvaluatingLineWidth in the existing file-I/O test file; a divide-by-zero width expression must not override Error 52 for an unopened file.
- [x] Audited Lock/Unlock execution order: both check the open file handle before range expressions; for Input/Output/Append modes, the specification treats the range as absent and the implementation deliberately does not evaluate it.
- [ ] Continue validating Width's 0..255 range and Binary/Random no-op behavior against its primitive implementation; run focused/full tests and wait for CI execution.
- Protocol basis: MS-VBAL §5.4.5.7 Width Statement specifies Error 52 for a non-open file number before evaluating/Let-coercing line width, then Error 5 for values outside 0..255. MS-VBAL §5.4.5.4 Lock Statement specifies the open-file check before range evaluation and suppresses ranges for sequential modes.
- Width implementation commit: a989c133ca13a01357ec3911842bfd6c8e15c077.
- Width regression-test commit: 6393e26539f196f96760fd86c51092fcde622cf2.
- Classification: language-level Width error precedence; protocol coverage pending executable verification.


## Open duplicate file-number error precedence

- [x] After evaluating/coercing the pathname and file number, executeOpenFile now checks whether the number is already associated before evaluating Len.
- [x] Added TestOpenRejectsDuplicateFileNumberBeforeEvaluatingLen. The second Open uses the already-open number with Len = 1 / 0; Err.Number must be 55, the original association must remain intact, and the second path must not be created.
- [x] Kept the regression in internal/interpreter/builtin_file_io_test.go with the other file-I/O protocol tests.
- [ ] Run focused and full Go tests; CI results must be checked before marking executable verification complete.
- Protocol basis: MS-VBAL §5.4.5.1 Runtime Semantics (duplicate in-use file number raises Error 55; Len clause is separately validated and ignored in Binary mode).
- Implementation commit: 3e88fcb1d3c47c805cb2aa07150d0e046c95e31b.
- Regression-test commit: 29477e74a3da6eeb5ce2d64ac3ed1a0bd177893b.
- Classification: language-level Open runtime error precedence; protocol coverage pending executable verification.


## Close unopened file-number semantics

- [x] Close # now ignores each valid file number that is not currently open, continuing through the remainder of a comma-separated file-number list.
- [x] Added TestCloseIgnoresUnopenedFileNumbersAndContinuesList and TestCloseSingleUnopenedFileNumberIsNoOp in the existing file-I/O test file.
- [x] The tests verify no Error 52 is raised and later open file numbers in the same Close list are still closed.
- [ ] Run focused and full Go tests; no executable verification is claimed until CI jobs complete.
- Protocol basis: MS-VBAL §5.4.5.2 Close and Reset Statements: an unopened file number in the list has no action taken; currently open numbers are processed and disassociated.
- Implementation commit: 39bd0b93f5fb56b0b57fc457465d4b5fc10d6de0.
- Regression-test commit: 864ba404591f638c5f82e819b40080a9e9ca4640.
- Classification: language-level Close runtime semantics; protocol coverage pending executable verification.


## Open Output/Append path-association guard

- [x] OpenFileNumberWithLock now rejects Output or Append when the exact path string is already associated with any currently open file number, returning ErrFileAlreadyOpen (VBA Error 55) before the provider is invoked.
- [x] Added TestOpenOutputAndAppendRejectAlreadyAssociatedPath to the existing file-I/O test file. It verifies both modes reject a path opened under another file number, preserve the original association, do not open the second number, and do not truncate/change the existing file contents.
- [ ] Run focused and full Go tests; CI remains the authoritative execution signal and is currently queued.
- Protocol basis: MS-VBAL §5.4.5.1 requires Append/Output path specifications not to identify an external file already associated by a prior Open. Path identity currently uses the provider-facing path string; provider-specific alias/canonical-path equivalence remains a host integration concern.
- Implementation commit: 1285db0028e6f76f810a3c23ab6d6db094650d65.
- Regression-test commit: be00421f92d491ad947d09d96916a235d401b21f.
- Classification: Open path association semantics; canonicalization/alias behavior requires a separate host-provider policy decision.


## Reset statement integration coverage

- [x] Audited statement dispatch: `Reset` delegates to `CloseAllFiles`, which iterates the VBA file-number range deterministically, attempts every open stream, joins close errors, and retains failed associations for retry.
- [x] Existing provider-level tests cover deterministic close order, all-handle attempts, joined failures, and retry behavior retaining/releasing locks correctly.
- [x] Added `TestResetClosesAllFilesAndReleasesLocks` to `internal/interpreter/builtin_file_io_test.go`; it opens Binary and Random files, locks ranges, executes the language-level Reset statement, and asserts all handles and provider locks are cleared.
- [ ] Focused/full Go tests and CI execution remain pending; no pass claim made.
- Protocol classification: Reset integration coverage; no implementation change was needed because the statement already delegates to the tested CloseAllFiles lifecycle.
- Regression-test commit: fffea4a0c46f39c8737a004cfa695ad434d0583a.


## Sequential Lock/Unlock shared-provider reference coverage

- [x] Added `TestSequentialLockRangesShareWholeFileProviderLockUntilLastUnlock` in the existing file-I/O test file.
- [x] The test acquires two distinct VBA ranges on one sequential Output file, confirms both map to one provider whole-file lock, unlocks one exact range without releasing the shared provider lock, then verifies `Unlock #n` clears all interpreter ranges, provider reference counts, and provider locks.
- [ ] Focused/full Go tests and CI execution remain pending.
- Protocol/runtime coverage classification: sequential-mode whole-file locking with distinct VBA Lock/Unlock pairing identities; this adds regression coverage without changing runtime behavior.
- Regression-test commit: 02585aa79d53228e9b46519ec7ed46175225eb3d.


## Lock single-position default-bound coverage

- [x] Added `TestLockSinglePositionDefaultsToOneByteOrRecord` in `internal/interpreter/builtin_file_io_test.go`.
- [x] Verifies a one-argument `Lock #n, position` is normalized to the inclusive single-position range `(position, position)`, and that the identical one-argument Unlock releases both interpreter and provider state.
- [ ] Focused/full Go tests and CI execution remain pending.
- Protocol/runtime coverage classification: optional Lock/Unlock range-bound defaults; this is regression coverage for existing normalization behavior, not a runtime behavior change.
- Regression-test commit: 14533ba6717890f2076387b2120173ec584119f9.
