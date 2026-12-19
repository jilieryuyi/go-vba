# Development status — Open Random Len coercion matrix — 2026-12-20

- [x] Continued directly on `main`.
- [x] Added Boolean, Date, scientific-notation, Null, and Error Variant Open Random Len cases to the existing `internal/interpreter/builtin_file_io_test.go` file.
- [x] Rejected-value cases assert the expected VBA error and that no stream/file-number registration occurs.
- [x] Accepted-value cases assert the resulting record length and close the file.
- [x] Added the corresponding incremental plan record in `docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-20_OPEN_RANDOM_LEN_VARIANT_COERCION.md`.
- [ ] Focused and full Go test execution: pending; do not infer success from committed tests.
- [ ] Normative/reference-runtime confirmation for the newly covered coercion cases: pending.
- [ ] Overall MS-VBAL protocol coverage: not 100%; LP-05 remains in progress.

## Commits
- Tests: `a3a60fcaca1eabcc974745efcdadee4709d7b159`.
- Plan addendum: `8b87b5ac3f9b4e33214a7c7b341619c91fe7e563`.

## CI
- The latest previously observed push workflow for `ebea5803d9228b688acae2f156490a89543529dd` was Queued; both jobs had no assigned steps. This is infrastructure/runner state, not a passing test result.
- Recheck Actions for the new commits and record the actual job state before claiming validation.

- [x] Corrected the Go-quoted scientific-notation String fixture before CI validation; correction commit: `a097c8796a6d967e3e119f277966f3150cdbc85a`.

- [x] Follow-up audit found Boolean, Null, and Error Variant cases were already covered in the existing file-I/O suite; narrowed the new matrix to the previously unrepresented Date/scientific-notation cases. Commit: `4a08ce97b5b97e0ff6f5d764d8b2707422a2df17`.

- [x] Corrected the Date serial test fixture from 2 January 1900 to 1 January 1900 for serial 2. Commit: `da71f69b4d7bfa755f4c177518ef852199d7cd1c`.

- [x] Added source-level numeric-String midpoint coverage for Open Random Len: `"1.5"` and `"2.5"` both coerce to Integer 2 (banker's rounding). Existing module test file reused; no new file. Commit: `a7a7e53ec2a336810dd2ca47ce4a63fb4525ca17`.
- [ ] Focused and full test execution pending an available runner.


## 2026-12-20 — Open static-semantics audit and next LP-05 gate

- [x] Re-audit `main` source tests: `TestOpenSourceAcceptsEveryNormativeModeAccessPair` covers all ten explicit valid mode/access pairs, all five implicit access defaults, and the omitted-mode Random/Read Write default.
- [x] Confirm `TestOpenSourceRejectsModeAccessCombinations` exercises invalid Input/Output/Append access through the source parser/interpreter and asserts VBA error 54 before provider creation or file-number registration.
- [x] Confirm the centralized `validateVBAFileOperation` matrix covers Get, Put, Input, Line Input, Print, Write, Seek, Width, Lock, and Unlock across five modes and three access values; direct Binary Input/Line Input entry-point integration cases are present.
- [x] Keep all these cases consolidated in `internal/interpreter/builtin_file_io_test.go`; no test file was added.
- [ ] Focused file-I/O tests and full Go suite remain unverified. Push run #25778 (run ID `50510468834`) for HEAD `cba4f8b03273f872fec023ac35a2dc91373613af` is queued; both Go 1.23 and Windows native Automation jobs have no steps/logs. Do not claim a test pass.
- [ ] Next LP-05 work: finish the separate Open lock-clause audit (including omitted/default Shared behavior and restrictive-lock capability/error precedence), then continue FileLen/LOF/EOF/Loc/FreeFile/Close conformance and source-level error precedence.
- Status: Open mode/access static-semantics matrix is covered at source/test level; execution evidence is pending. LP-05 and overall 100% protocol coverage remain in progress.


## 2026-12-20 — Open default Shared lock regression

- Added `TestOpenDefaultsToSharedLockWithoutProviderLockingCapability` to the existing `internal/interpreter/builtin_file_io_test.go`.
- Source-level cases cover omitted Lock and explicit `Lock Shared` across Input, Output, Append, Binary, and Random. Each runs against a legacy `FileSystemIO` provider without the optional `FileSystemIOLocking` interface and asserts Open succeeds with `VBAFileShared` stored on the handle.
- No new test file was created. Test commits: `af6a237a` (initial case matrix), `1c26164d` (corrected source Lock clause syntax).
- Validation remains pending; do not treat committed test source as a passing test. The previously inspected CI run #25874 was queued without job steps/logs; inspect the latest push run after this test commit.
- Next: audit restrictive Open Lock provider failure/error mapping, then continue FileLen/LOF/EOF/Loc/FreeFile/Close. LP-05 remains in progress; no overall 100% protocol coverage claim.


## 2026-12-20 — Restrictive Open Lock source failure regression

- Extended `TestOpenLockRequiresOptionalProviderCapabilityOnlyWhenExplicit` in the existing `internal/interpreter/builtin_file_io_test.go` with a VBA source-level `Open ... Lock Read` case against a legacy provider lacking `FileSystemIOLocking`.
- The test asserts the restrictive request fails before provider stream creation and file-number registration. The direct API case also asserts no stale file handle is registered.
- No test file added. Test commit: `2ceeba56`.
- Validation pending; source committed does not imply test pass. Test commit `2ceeba56` triggered Actions run #25881 (ID `50516293621`); Go 1.23 and Windows native Automation are both queued with no steps/logs. No test pass is claimed.
- Remaining: validate exact provider failure-to-VBA error mapping and continue LP-05 FileLen/LOF/EOF/Loc/FreeFile/Close boundaries. Overall protocol coverage remains unmeasured; 100% is not claimed.
