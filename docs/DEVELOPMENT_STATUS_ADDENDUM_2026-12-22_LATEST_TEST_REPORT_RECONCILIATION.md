# 2026-12-22 — Latest Go test report reconciliation

## Scope
- Repository: `jilieryuyi/go-vba`
- Branch: `main`
- Inspected head before this documentation update: `508320b3bafa4344dc3e2b70fc0ab95e3c0530bf`
- User-reported command: `go test ./... -count=1 -v -timeout 10s`
- CI is explicitly ignored and was not queried.

## Findings against current main
- The Implements qualified-class test no longer indexes parameter zero from empty parameter slices. The panic-producing assertion had been removed; the independent parameter identity test remains.
- The CoClass default identity test now expects the structural validator to reject the raw local-vs-qualified identity conflict, and separately tests resolver rejection without registering the intentionally invalid root.
- Windows Event Sink tests use the current nullable `unsafe.Pointer` representation and SAFEARRAY bound callback signatures.
- The cited interpreter test compile errors are absent in current main: recovery tests use `releaseRetryRecoveryReference`, Err.Raise uses `LongLong`, execution-frame tests import `strings`, and file tests call `Loc`.
- The Implements project-scope precedence correction is already recorded in the main-branch implementation history.
- The multi-level Property Get chain remains the only named behavioral failure requiring exact-head reproduction. Current code resolves each public parameterless getter hop in the owning class module and falls back to project class declarations when member/type names collide. The existing test asserts intermediate Child and Leaf identities before classifying the final default-member invocation.

## Plan
- [x] Reconcile stale panic, CoClass fixture, Windows ABI, and interpreter compile diagnostics against current main.
- [x] Preserve the same-module test grouping; no test files were added.
- [ ] Reproduce and isolate the multi-level Property Get assertion against the exact inspected head.
- [ ] Run focused package tests and the full Go test command in a Go-capable checkout.
- [x] Ignore CI entirely.

## Verification boundary
GitHub source inspection only. This session did not execute Go commands. No passing test result is claimed. The supplied report does not identify its tested commit SHA, so source-level differences must not be represented as a verified user-side pass.

## Follow-up: 4-failure report

- Branch changes committed:
  - `48ded3485b67e0e75a5c09b7ce398c9f65ce2924` — discard the complete physical statement after an out-of-range numeric line label.
  - `964c62590f9e0d1558759d7085dbc8b890c59e8a` — reject an empty `Write #` field list.
  - `69a99d4c270b8df04a5e87a70677699f7231458c` — pass the owning `*project.Module` into the Implements conformance test helper.
- Existing grouped parser tests cover both reported parser cases; no new test file was created.
- The CoClass, Windows Event Sink, and interpreter compile diagnostics were compared with current main and do not match the checked-in test/source versions.
- Exact-head Go test execution remains outstanding. This report does not claim that the suite passes. CI was not inspected.

## Follow-up: parser regression report with Width failure

- Commit `ddbe75e226f46bdd4fbfa14e39296d2c025538bb` hardens three parser paths:
  - `Width` dispatch is unconditional and missing `#` is diagnosed.
  - `Write #` and `Input #` reject a missing value/target after a trailing comma.
  - Out-of-range numeric line labels discard the remainder of the physical line through newline.
- Regression tests remain in the existing parser test file.
- The Windows, Semantic, and Interpreter compile errors shown in the report were compared against current main and are stale relative to the checked-in source.
- Go tests were not executable in this source-editing session. Do not infer a passing test result. CI was not inspected.

## Follow-up: Windows SAFEARRAY bounds test build error

- Commit `63f3f0cfcb016c0f3c2c0f744e0651ac2845c079` updates the Windows-only SAFEARRAY bounds test callbacks to use `unsafe.Pointer` output/buffer parameters, matching `automation_safearray_windows.go`.
- The parser source at current main already has explicit Width dispatch/missing-marker rejection, Write trailing-field rejection, and full-physical-line recovery for invalid numeric labels. Repeated test output for those cases should be checked against the exact current main commit rather than patched blindly.
- Semantic and Interpreter source checks also show the previously reported LongLong, strings import, project.Module helper argument, and Loc API corrections already present.
- No Go tests were executed in this session; no pass is claimed. CI was not inspected.

- Follow-up commit `2ca18a009b513a0dd4207db5061fe00fe6364520` completed the callback audit across the entire Windows-only SAFEARRAY bounds test file, including all named output-buffer callbacks.

## Follow-up: repeated report checked against latest main

- The latest report repeats three Parser failures, the Semantic Implements helper argument error, the older SAFEARRAY callback signatures, and Interpreter helper/import/API errors.
- Current main source checks show the Parser guards are present; Semantic passes a resolved `*project.Module`; all SAFEARRAY output callbacks use `unsafe.Pointer`; and Interpreter's `releaseRetryRecoveryReference` helper exists in the shared `class_byref_test.go`. The two helper identifiers quoted in the report are not used by current main.
- The report therefore appears to come from a stale or different checkout. Please run the command at the exact current main HEAD before further source edits; otherwise patches would duplicate already-committed fixes.
- The panic/timeout stack is truncated, so its cause cannot be diagnosed from the excerpt. No Go tests were run in this session; CI was not inspected.

## 2026-12-22 — File I/O test compile compatibility

- [x] Updated the three open-file-preservation assertions in `internal/interpreter/get_put_file_test.go` to inspect the existing `ctx.openFiles` map directly; the removed `EvaluationContext.IsFileNumberOpen` API is not part of current main.
- [x] Removed two obsolete `.(*memoryVBAStream)` assertions because `memoryFileSystem.files` is already typed as `map[string]*memoryVBAStream`.
- [ ] Full Go test/build execution remains pending; no claim of passing tests.
- CI remains intentionally ignored.

## 2026-12-22 — Follow-up test helper correction

- [x] Added `executeFileSourceResult` alongside the existing fatal-on-error helper for the single source-level Get test that must assert `io.ErrUnexpectedEOF`.
- [x] Corrected the two call sites that incorrectly treated the void `executeFileSource` helper as returning an error.
- [x] Rechecked current main: obsolete `IsFileNumberOpen` calls and `*memoryVBAStream` type assertions are absent.
- [ ] Parser regressions and panic/timeout still require a fresh run at the exact latest main revision. Source guards exist, but this environment cannot execute Go tests.
- CI remains ignored.

## 2026-12-22 — Repeated stale test report reconciliation

- [x] Rechecked current `main` after the repeated report. The reported `IsFileNumberOpen`, concrete-stream type assertion, and void-helper-as-error call sites are absent from the current `get_put_file_test.go`; the result-returning helper is present.
- [x] Rechecked parser dispatch and guards: `Width` dispatch is unconditional by case-insensitive lexeme; `Write` dispatches when followed by `#`; missing trailing fields produce diagnostics; out-of-range numeric labels discard the rest of the physical line.
- [x] Rechecked the current semantic test and Windows SAFEARRAY callback test files against the previously reported incompatible signatures; the earlier fixes remain present.
- [ ] The same failures in the report do not match the current `main` source snapshot. Do not layer duplicate fixes onto already-correct code. Obtain the test checkout's `git rev-parse HEAD`, `git status --short`, and complete untruncated output (including panic/timeout stack) before diagnosing remaining failures.
- [ ] Full Go test execution remains unverified in this environment. CI remains intentionally ignored.

## 2026-12-22 — Default-member ParamArray fixture correction

- [x] Fixed the synthetic `TestDefaultMemberAcceptsArguments` signatures to model VBA ParamArray parameters with `Passing: ast.ByVal`. The parser explicitly assigns ByVal for ParamArray, while the semantic validator correctly rejects a malformed AST that leaves the default ByRef mode.
- [x] Updated all 11 ParamArray fixtures in that existing semantic test; no new test file was added.
- [x] Rechecked the reported Windows SAFEARRAY test: lower/upper-bound callbacks and element callbacks use `unsafe.Pointer` in the current main source.
- [x] Rechecked the reported Interpreter test: `IsFileNumberOpen`, invalid concrete-stream assertions, and void-helper error assignments are absent; `executeFileSourceResult` is present.
- [ ] Full `go test ./... -count=1 -v -timeout 10s` remains unverified because Go tests cannot be executed in this environment. CI remains intentionally ignored.
- [ ] Any remaining panic/timeout or other failures require the complete, untruncated test output from the latest main revision.

## 2026-12-22 — Repeated ParamArray failures after fixture correction

- [x] Rechecked `DefaultMember.AcceptsArgumentCount`: it accepts a valid trailing ParamArray when the fixed required-parameter count is satisfied, and validates ParamArray as ByVal Variant array.
- [x] Rechecked `DefaultMember.AcceptsArguments`: positional placeholders after the fixed arguments are consumed as ParamArray slots (including omitted placeholders); the fixed required parameter must still be assigned.
- [x] Rechecked the three reported cases in `TestDefaultMemberAcceptsArguments`: all ParamArray fixtures now explicitly set `Passing: ast.ByVal`; the test block contains no remaining ParamArray fixture with implicit ByRef.
- [x] Rechecked current main Windows SAFEARRAY and Interpreter test sources: the three reported old compile-error patterns are absent.
- [ ] The same semantic failures plus the old Windows/Interpreter compile errors remain inconsistent with the current main source. Do not weaken ParamArray semantic validation or repeat already-applied fixes without evidence. Require the actual test checkout's commit SHA and `git status --short`.
- [ ] No Go test execution is available here; no pass claim. CI remains ignored.


## 2026-12-22 — Latest main build-report reconciliation

- Inspected branch: `main`, HEAD `c9ecb634afc327181c9b61f6edd2d2581a462bf4`.
- [x] Confirmed the fixed-dimension ParamArray fixture uses `ast.ArrayBound`, not the nonexistent `ast.ArrayDimension`.
- [x] Confirmed the prior Interpreter fixture/helper and `runtime.Single` float32 repairs are already recorded in the development plan and committed; the latest report's visible examples should not be patched again blindly.
- [x] Confirmed the latest SAFEARRAY late-cleanup fix compares the `uintptr` handle to zero (commit `b129bd1c1a2589386d2d33d7f9d27fc846102391`).
- [ ] Obtain the full untruncated compiler output and panic/timeout stack from the exact current HEAD before diagnosing anything beyond these visible diagnostics.
- [ ] Continue the already-planned invocation-scoped Windows TypeLib GetDocumentation seam and partial-BSTR-output cleanup regression in the existing TypeLib test file.
- No Go tests were executed here; no pass is claimed. CI was ignored.


## 2026-12-22 — Follow-up: 29-failure report repair

- Checked current `main` at the start of this pass: `b6149c5a7dbb1ebf6bee6b73f6b7a8cc6837c994`.
- [x] Repaired the actual first Semantic failure: a local variable named `customer` shadowed class module type `Customer` in the implicit default Property Get test. Renamed it to `customerValue` consistently. Commit: `6687eabd40debf35f0ba46d110406f27d4a9b117`.
- [x] Repaired an actual current Interpreter compile error omitted in the truncated excerpt: `int64` array lower bound passed to an `int32` element index. Added explicit checked-domain conversion in the existing binary codec test. Commit: `2fd0d0fe85ab67b962049ccd94ddfa6c991a9a63`.
- [x] Compared visible Windows SAFEARRAY callback signatures, handle null checks, and Single test values with current main; the source already has the corrected `unsafe.Pointer`/uintptr ABI and float32 arguments.
- [ ] The other two SEM015 examples do not match an obvious same-name local variable in current fixtures (`recordValue`, `customerValue`). Need a fresh exact-HEAD reproduction before modifying resolver semantics.
- [ ] The compiler output and panic/timeout stack are truncated; request/retrieve complete output before addressing unseen failures.
- No Go tests or cross-builds were executed in this GitHub-only pass; no pass is claimed. CI was ignored.


## 2026-12-22 — Follow-up: repeated 28-failure report

- Inspected current `main` from HEAD `7eab4271d5f9e1e2b6fccc12acca581f267ce846`.
- [x] Updated `ResolveTypeReference` to consult the project class-type namespace before classifying a same-spelled imported non-type as SEM015. Commit: `85400b4f48fd3ed5d3f25ea2147c24ce59dce5e5`.
- [x] Fixed Interpreter binary codec test API mismatches: array index now uses `int`, fixed-width String validation uses `encodeVBAFileDynamicArrayWithFixedStringSize`, and the VBA Long fixture explicitly converts int64 to int32. Commit: `113e0c604caf02dfaf1dfe1a322fd6c93b5f1012`.
- [x] Fixed duplicate `childValue` declaration in the maximum-rank UDT test by renaming the decoded local. Commit: `d8ca4954eb0393a30c59a8ec876e2e7415fb3c7d`.
- [x] Current Windows SAFEARRAY test files already use the expected uintptr descriptor and unsafe.Pointer callback ABI; no stale callback edits were reapplied.
- [ ] Need fresh exact-HEAD reproduction to verify the resolver correction covers all three Property Get tests; no Go test runner is available in this GitHub editing session.
- [ ] Need the complete non-truncated remaining build errors and panic/timeout stack before safely addressing unshown failures.
- No Go tests or cross-builds were executed; no pass is claimed. CI was ignored.


## 2026-12-22 — Follow-up: 26-failure report

- Starting HEAD: `ce060adf8193d593bebdc7bc3cceaaf008f09639`.
- [x] Renamed indexed Property Get fixture variable `record` to `recordValue` because VBA identifiers are case-insensitive and it shadowed class type `Record`. Commit: `0ea9c4a95aeb37c567401f7c5b30e6e660b88778`.
- [x] Changed unresolved `ReferenceAlias.Module.Member` Get targets to remain unresolved when referenced module/member lookup fails, rather than emitting SEM030. Commit: `05ef21ea0b0777f50c9eb607507039f62e782c41`.
- [x] Corrected visible Windows test compile errors in SAFEARRAY/VARIANT pointer null checks, negative Currency fixture conversion, and SAFEARRAY dimension comparison. Commits: `ed44fc856aa77f887b7a97dad3ce974cb64a6168`, `b8929acd67acdd5aca327348391ac2be9eb9e956`, `fd25439c6b8b5a4c0460c059c7fc07b9636096e3`.
- [x] Current Interpreter binary codec and UDT test files already contain prior fixes; did not reapply stale edits.
- [ ] Verify the reported implicit Customer SEM015 on exact current HEAD. The visible fixture's declaration is `customerValue As Customer`; the resolver's project-class fallback is present, but local test execution is unavailable here.
- [ ] Need complete truncated compiler output and panic/timeout stack.
- No Go tests/cross-builds were executed. No pass is claimed. CI was ignored.


## 2026-12-22 — Follow-up: repeated 26-failure report reconciliation

- Starting HEAD: `6f405375d41702d87e201ac25c6db790f5614cf6`.
- [x] Fixed missing-module Get target classification: allow a visible `ProjectReferenceSymbol` alias through to the explicit project-reference resolver, but preserve real local/value shadowing. Commit: `d6ffe0141aba7a813e3c1bfeabf567fdbb03164c`.
- [x] Fixed missed inline SAFEARRAY uint64 pointer check in the Windows VARIANT test. Commit: `bd41277e27b674cfcff2d2c866a16bd8ff2db092`.
- [x] Confirmed current checked-in source already fixes reported TypeLib overflow/dimension comparisons and Interpreter array-index, fixed-string encoder, Long conversion, and UDT duplicate declaration errors.
- [ ] Reproduce SEM015 for `Record` and `Customer` on exact current HEAD; the current fixtures use `recordValue`/`customerValue`, and the project class-type fallback exists. Repeated output has not been verified against the latest source.
- [ ] Need complete remaining compiler diagnostics and panic/timeout stack.
- No Go tests or cross-builds executed. No pass claimed. CI ignored.


## 2026-12-22 — Follow-up: 25-failure report

- Latest source fixes: explicit reference alias lookup now consults the resolver alias map and preserves value-shadowing; commits `d78681fc`, `b77f6507`.
- Project Class Module names are resolved directly from the project type namespace before imported/sibling layers after module-local lookup; commit `d6acd64e`. This addresses the reported `Record`/`Customer` SEM015 path and should allow Property Get target checks to classify correctly; requires Go test verification.
- Reported Windows/Interpreter compiler errors conflict with current source: the exact TypeLib and VARIANT sites use integer zero/comparable dimensions, Interpreter uses `int(test.bound.Lower)`, the fixed-string-size encoder, `runtime.Long(int32(value))`, and the UDT variable has a distinct name. The `int32` index and old encoder signature in the report indicate an older checkout.
- No Go tests or cross-compiles executed. Panic/timeout stack and complete remaining failures not supplied. CI ignored.


## 2026-12-22 — Follow-up: UDT layout compile fixes

- Commit `8e312ddea4b4149d943235c4c7a55c6c0c550a05` fixes UDT layout tests' int64-to-int32 conversions for VBA Long and the two negative MinInt32 uint32 bit-pattern constants.
- Current Windows TypeLib/VARIANT source no longer contains the reported overflow, dimension mismatch, or pointer-vs-nil expressions; likely stale checkout/log relative to current main.
- Project-reference SEM030 and class-type SEM015 still require focused reproduction on exact current HEAD; no tests executed in this GitHub-only pass. Panic/timeout stack still missing. CI ignored.


## Windows pointer compile follow-up

- Fixed `unsafe.Pointer == 0` to `unsafe.Pointer == nil` in `automation_safearray_late_cleanup_windows_test.go` and the relevant VARIANT callback in `automation_variant_windows_test.go`.
- Confirmed integer pointer representations (`uintptr` and `uint64`) retain zero comparisons.
- Commits: `51f2b503e92e293e4c5bc9548c547a48f5e8ff02`, `21d27ff415c0f8b52b50883e686d5d962b40f996`.
- Latest reported UDT compile failures are already corrected in current main source; likely report/checkout mismatch. Reference SEM030 still needs a focused run on exact current HEAD. No Go tests/cross-builds executed; CI ignored.


## Nested / qualified Get-target follow-up

- Qualified module lookup now ignores non-value symbols when deciding whether a local declaration shadows `Module.Member`; value declarations still shadow. Commit: `f01b379cef18a50b1841ac0f4bb97265dcccf1f8`.
- Nested UDT forbidden-type traversal now recurses with the UDT-owning scope and reference resolver rather than the consumer's root context. This retains the imported project's type namespace while inspecting nested UDT fields. Commit: `d39c8c1b28b454baab5c92824be59dbd8d043086`.
- Updated With-relative UDT array test fixtures to supply valid upper bounds; prior empty bounds caused SEM018 and invalidated the intended nested-member test. Commit: `085ef539527b6fa1cb42398ae0e01d24c180c837`.
- Current main already contains the Windows unsafe.Pointer nil comparisons and UDT int32/MinInt32 conversions. The corresponding reported compiler errors therefore appear to come from a checkout older than the current main.
- No Go tests or cross-compiles executed; no pass claimed. CI ignored. Full panic/timeout stack still needed.


## Qualified module visibility / go vet follow-up

- `ResolveQualifiedModuleMember` now accepts `DefaultAccess` standard-module members in addition to Public/Global. Explicit Private remains excluded. This addresses the qualified-module test fixture where the module-level variables omit an explicit access modifier. Commit: `880afbd2b804cc1297697861b16b758374ad5372`.
- Corrected `fmt.Errorf` formatting for `VBAFileMode` in `internal/interpreter/context.go` from `%s` to `%v`. Commit: `dda7dc9b7512cd0c462557d2735baaf0c5a0ac27`.
- The With-relative UDT array fixtures and recursive imported UDT scope propagation were already corrected in commits `085ef539527b6fa1cb42398ae0e01d24c180c837` and `d39c8c1b28b454baab5c92824be59dbd8d043086`. The reported SEM018 and Windows pointer errors reflect source older than the current main state; current files contain complete array bounds and nil pointer comparisons.
- No Go tests, vet, or cross-compiles were executed in this pass. CI ignored. Full panic/timeout stack remains unavailable because the report is truncated.


## 2026-12-22 — With-relative imported UDT Get-target follow-up

- [x] Reconciled the latest report against current main: the VBAFileMode %s vet issue was already corrected to %v in commit dda7dc9b7512cd0c462557d2735baaf0c5a0ac27.
- [x] Identified an uncovered resolution path: Get-target UDT field lookup used the consumer project's ProjectScopes even when the receiver UDT was imported. This caused imported UDT array members and their nested Object leaves to remain unclassified.
- [x] Added resolveGetTargetUDTField in the existing internal/semantic/file_statement_diagnostics.go; it resolves the field declaration and field type in the UDT owner's project scopes/reference resolver. Both member access and UDT-array call classification now use this owner-aware path. Commit: 82ab4de695405bd34c570c3d4cb0a5ae24194579.
- [x] Corrected fixed-array bounds in the two existing nested/imported UDT Get fixtures by supplying explicit lower and upper bounds. This removes the unrelated SEM018 fixture error that masked the intended SEM031 assertion. Commit: 6ace7ad074e89d2b9d9f8f6c4a5d70d72996f070.
- [x] Kept regressions in the existing internal/semantic/project_test.go; no new test file created.
- [ ] Run focused semantic tests and go test ./... -count=1 -v -timeout 10s on the updated exact HEAD; this GitHub editing session has no Go execution result, so behavior is not yet runtime-verified.
- [ ] Obtain the complete non-truncated output and panic/timeout stack if any failures remain. CI is intentionally ignored.
- Progress: source-level fix and fixture correction committed; runtime verification pending.


## Follow-up: 100-failure report — imported UDT and qualified module Get targets

- [x] Imported indexed UDT-array Get targets: the previous helper rebuilt scopes for the referenced project on demand. Those scopes did not contain the finalized reference-import layers from project analysis. The Get-target resolver now reuses the canonical `ProjectExportView.scopes` and graph-cached nested resolver by project identity. Commit: `0b4fad617539c2d760f0e3ba0bb5130793b715fd`.
- [x] Applied the same canonical owner-context lookup to recursive SEM031 traversal so nested imported UDT fields resolve in the declaring project's complete namespace.
- [x] Qualified-module fixture: the Storage module's variable declaration omitted an access modifier, which makes module variables Private by default. Updated this existing test fixture to Public so it validly tests cross-module `Storage.Payload`/`Storage.Count` access and the intended single SEM031. Commit: `e235a07d0557958070e2f1f83bad96a880a540f0`.
- [x] The reported `internal/interpreter/context.go:5011` vet error is stale relative to current main: the format verb is already `%v` for `VBAFileMode` (original fix `dda7dc9b7512cd0c462557d2735baaf0c5a0ac27`). No duplicate edit made.
- [x] Updated the incremental development plan in `docs/DEVELOPMENT_PLAN.md`. Tests remain grouped in `internal/semantic/project_test.go`; no new test files.
- [ ] Run the three named focused Semantic tests and the full `go test ./... -count=1 -v -timeout 10s` on exact current main. This GitHub editing session cannot execute Go commands; do not infer test success from source changes.
- [ ] If failures remain, capture the complete 100-failure output and full panic/timeout stack; the supplied excerpt lists only three failures.
- CI intentionally ignored. Runtime verification remains pending.


## Repeated 157-failure report — additional source-level hardening

- [x] Added an owner-reference fallback for unqualified UDT field types in `resolveGetTargetUDTField`: after the canonical owner scope lookup fails, resolve an exported UDT through the owning project's `ResolveUnqualifiedType` graph. Commit: `92a7d8e7de36ab561fe326facfbbdea485cc15b7`.
- [x] Changed `ResolveQualifiedModuleMember` to validate the target using the owning project's `ModuleSymbol`, then inspect the module's local declarations. This avoids rejecting a standard module solely because a cached child scope has an unexpected kind; class modules are still rejected. Commit: `fe3ed8a972c4f56e37300f4b5a77bcf0c27d23da`.
- [x] Preserved the existing `internal/semantic/project_test.go` test grouping; no additional test file created. Existing qualified-module fixture on current main explicitly marks the test variables Public.
- [ ] Runtime verification of `TestAnalyzeProjectSemanticsChecksImportedIndexedUDTArrayGetTargetTypes`, `TestAnalyzeProjectSemanticsChecksWithRelativeImportedUDTArrayGetTargets`, and `TestAnalyzeProjectSemanticsChecksQualifiedModuleGetTargets` is pending. This session cannot resolve GitHub from the local shell to run Go, so no passing result is claimed.
- [ ] Full 157-failure details and complete panic/timeout stack remain outstanding; only the last three test failures were supplied.
- CI ignored as requested.


## Follow-up: 158-failure report — declaration-scope and module-scope lookup

- [x] `resolveGetTargetUDTField` now tries the imported UDT symbol's `DeclarationScope.LookupAll` for visible enum/UDT/class type symbols after owner `ProjectScopes.ResolveTypeReference` fails. This provides a lexical declaration-owner fallback without flattening arbitrary value symbols into types. Commit: `98fda28ff766315a0fa409fc4c75f644e523be88`.
- [x] `ResolveQualifiedModuleMember` now uses the indexed `ProjectScopes.Modules` entry and requires `ModuleScope`; class scopes remain excluded. It no longer depends on a second `Project.LookupLocal` lookup. Commit: `3a42486116a9f422bc8bfb8b81bbf566f49bcf1f`.
- [x] The imported indexed UDT-array fixture now has complete explicit bounds for both dimensions (`0 To 1`), matching the already-correct With-relative fixture. Commit: `f46d607602b6f310feb130f5c0aabdaa1bfba365`.
- [x] Updated incremental development plan. Tests remain consolidated in `internal/semantic/project_test.go`; no new test files.
- [ ] Runtime verification of the three named failures and the complete suite remains pending. This environment has Go installed but no repository checkout; the available GitHub editing path does not execute repository tests. Do not infer success from source inspection.
- [ ] Full 158-failure listing and panic/timeout stack remain outstanding; only three failures were included in the report.
- CI intentionally ignored.


## Follow-up: 154-failure class/member and qualified-module report

- [x] `ResolveTypeReference` no longer lets same-named local value members shadow sibling-module UDT types; class symbols are resolved from the project type namespace first. Commits: `87aca5b0ed79cd2e7a59312914b07bd48bab9e94`, `274b5158e9aefe43280fabf1d10e421ace84f964`, `b14693e55c687b11960508c1ddf2be8bb7e25fb6`.
- [x] Qualified standard-module Get-target expression classification uses the target standard module's own local declaration group and checks Default/Public/Global visibility. Missing/private module members are known non-variable expressions, avoiding false SEM030. Commit: `caca3bcbc12a708cc1a1c3fd65b5a40eb4cb2cba`.
- [x] Imported class member type fallback uses `getGetTargetProjectContext` to preserve canonical owner scopes and nested project-reference resolution. Commit: `f3bb0dee6de489b6b716207d1481f4b7e2f73e11`.
- [ ] Runtime tests are not run in this session. The GitHub source editing connector does not execute Go tests, and a local checkout is unavailable. The changes require focused and full-suite verification.
- [ ] Full 154 failure list and panic/timeout stack remain outstanding.
- Existing test file retained; no new test files. CI ignored.


## Follow-up: 153-failure ambiguity, class UDT and qualified-module report

- [x] `ResolveTypeReference` now checks inherited type declarations separately from local value declarations, preserving the UDT type when a class member has the same name. Commit: `7edf08788e476715907b234ac2cd55b44bcc74bb`.
- [x] Added `DiagnoseEnumValuesWithReferences`; ambiguous imported identifiers no longer generate a secondary SEM029 on top of SEM013. Commits: `cff85049f910008c2bffd4a17947f6362802bf40`, `a88a8fb9b25f5497990651fc035e41864bca09`.
- [x] Qualified-module receiver shadowing is limited to same-module values; inaccessible or absent qualified module members are left unresolved and do not generate SEM030. Commits: `6fa65ce578918df86bc4a31b9fc0019f55e4bc0c`, `36a30fedca7cc8865fe5653109ae72bb8edde97f`.
- [ ] Runtime verification is pending. This session has no local repository checkout; GitHub source editing does not execute Go tests.
- [ ] Full 153 failures and panic/timeout stack remain outstanding.
- Existing semantic test file retained; no new test files. CI intentionally ignored.


## Repeated 154-failure report — root-cause verification

- The same three leading failures remain after the preceding source commits. No claim of a successful fix or test pass is made.
- Enum: SEM013 and SEM029 use the same resolver/sentinel in the current source; investigate a duplicate validation path or stale test checkout before further code changes.
- Class/UDT: class modules are indexed as project-level `ClassSymbol` and `ClassScope`; public standard-module UDTs are copied into `ProjectMembers`. Runtime inspection of the tested scope chain is still required.
- Qualified module: direct module-scope member lookup and access checks are present; because all fixture targets use the same span, the aggregate SEM030 does not reveal which member generated it.
- Required next evidence: test checkout HEAD (`git rev-parse HEAD`), focused test output, and complete panic/timeout stack. Tests remain in `internal/semantic/project_test.go`; CI ignored. No Go tests were executed in this session.


## 153-failure follow-up — parameter defaults, enum ambiguity, inherited types and Get target classification

- [x] Suppress secondary optional-default diagnostics for expressions whose referenced identifier is already diagnosed as ambiguous: `4021f4dd97ec4fb8e328a9be29e4928c7b928090`.
- [x] Align ambiguity detection with `ResolveExpression`, the same walker used by project-reference binding: `13c0dc3bb59cca46130a5bd96c40231f5246cde4`.
- [x] Search inherited type namespaces layer-by-layer, ignoring nearer value-only groups: `72dbce5d498a11c073a0f9d62e2af6dba04d8d6f`.
- [x] Preserve variable classification for known qualified-module members when type resolution fails, avoiding a secondary SEM030: `197c3e5df1a723f0cfda344454731f1c9911197c`.
- [ ] Focused and full Go tests remain unexecuted in this session; do not interpret source commits as a passing test result. Further Enum SEM029 / qualified-module SEM030 reproduction needs complete focused output and panic stack.
- Existing test file retained; CI ignored.


## 150-failure follow-up — With lexical receiver references

- [x] Root cause found in `ResolveStatements`: per-node de-duplication collapsed the same With receiver AST node reused by separately rewritten leading-dot member expressions. `bindWithRelativeGetTarget` now clones the inserted receiver expression tree for each implicit member, so each source occurrence has independent node identity. Commit: `3105a4c982120b02ab67fb26f06d0009f40ce978`.
- [ ] Verify the two reported With tests (expected counts 7 and 3) with focused Go tests.
- [ ] Parameter-default SEM026 remains reported alongside SEM013 even though current `main` has a guard calling the same resolver and ambiguity sentinel used by SEM013 generation. This is inconsistent for the same AST identifier and resolver; check test checkout HEAD and focused output before making another code change.
- No Go tests executed in this session; no passing status claimed. CI ignored; tests remain in `internal/semantic/project_test.go`.


## Repeated 150-failure report — follow-up code changes

- [x] `ResolveStatements` now preserves each statement expression occurrence instead of de-duplicating by AST node identity. This directly addresses the reported 1-versus-7 and 1-versus-3 With receiver counts. Commit: `f48122200c2caf012db1d723e3e7c5d8c1af6e72`.
- [x] Added module-local post-binding precedence for declaration diagnostics: when SEM013 is emitted for an ambiguous identifier at a span, a secondary SEM026 at that span is discarded. Commits: `f3fae90456299eedf51cb8b3dafbac7ebe041963`, `efdd0ae328f4fa6d8fecb153327c88dde5ec933d`.
- [ ] Verify the two With regressions and `parameter_default` focused case. No Go tests executed here; no pass claim. Full 150-failure list and panic/timeout stack not supplied. CI ignored.


## 2026-12-22 — repeated report compared with current main

The newly repeated output is byte-for-byte the same three failure signatures recorded before commits `f481222`, `f3fae90`, and `efdd0ae`. The current `main` source was re-fetched and confirms:

- `internal/semantic/resolution.go`: `ResolveStatements` has no AST-node de-duplication map or final unique pass; each expression occurrence appends `ResolveExpression` results.
- `internal/semantic/project_analysis.go`: after `DiagnoseProjectReferenceBindings`, declaration diagnostics are filtered module-locally so SEM026 at a span with SEM013 is removed.
- Current `main` HEAD remains `816defbad0ba24200c46661c8d34da961cf7d663`.

Therefore this output does not demonstrate execution of the current `main` source; it strongly indicates the test workspace is still on an older checkout (or is testing a different worktree). No additional speculative source edit was made. Required next evidence: `git rev-parse HEAD`, `git status --short`, then the focused three-test command after `git pull origin main`. Full-suite panic/timeout remains untriaged until its stack is provided from the current HEAD. Go tests were not run in this session; CI ignored.


## 149-failure report — nested With reference count recheck

The report now names `TestResolveStatementsBindsNestedWithRelativeReferences` and still reports 1 reference for the nested and control-flow cases. Fetched `main` (`internal/semantic/resolution.go`, `file_statement_diagnostics.go`) already has occurrence-based `ResolveStatements` traversal and receiver cloning for implicit member expressions. Those code paths imply the expected receiver occurrences should be visited. Since the reported counts still match the pre-fix behavior, the exact tested worktree must be identified before another source change: collect `git rev-parse HEAD`, `git status --short`, and `git log -1 --oneline`, then run the three focused tests. The panic/timeout stack is not present in this report. No Go tests run here; CI ignored.
