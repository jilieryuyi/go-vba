## 2026-12-20 — MS-VBAL 3.0 §4.2 module conformance audit

- [ ] Verify module-header grammar separately for procedural and class modules, including required/optional class attributes and exact line boundaries.
- [ ] Verify static semantics: attribute-name/value extraction, last-attribute-wins behavior, defaults for omitted class attributes, and module name from VB_Name.
- [ ] Verify the 31-character module-name maximum and project-wide case-insensitive distinct module names.
- [ ] Verify project-module constraints on VB_GlobalNameSpace and VB_Creatable; keep library-project exceptions distinct from source-project rules.
- [ ] Separate module-header conformance from implementation-specific designer/host metadata, which is outside the core module-body grammar.
- [ ] Add parser tests to the existing parser test file and project/scope tests to existing project semantic test file; do not create one-file-per-rule tests.
- [ ] Map every assertion to §4.2 production/static-semantic bullet and mark only after executable validation.
- Status: audit checklist created from the current published specification; no §4.2 criterion is yet claimed complete.
- Source: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/4599fae2-3f41-4e70-968e-2398741f446b

## 2026-12-20 — Re-baseline protocol coverage against current MS-VBAL revision 3.0

- [ ] Treat Microsoft's published MS-VBAL revision 3.0 (published 2026-08-18) as the normative baseline; do not assume older clause inventories are complete.
- [ ] Build a clause-level traceability matrix covering lexical/physical/logical/conditional-compilation grammars, syntactic grammar, static semantics, runtime semantics, and required intrinsic behavior.
- [ ] For every clause, record applicability (core normative vs implementation-defined/host-dependent), implementation location, consolidated test location, and evidence; distinguish implemented, tested, partially covered, missing, and not applicable.
- [ ] Derive a reproducible denominator and report measured protocol coverage separately from task/checklist completion.
- [ ] Prioritize missing normative core language behavior; keep tests for each module consolidated in its existing test file.
- [ ] Recheck Linux and Windows CI after the current ParamArray regression batch; repair actionable failures before marking verification complete.
- Status: newly added audit work; overall protocol coverage remains unmeasured and the 100% target is not yet demonstrated.
- Reference: Microsoft Learn, [MS-VBAL VBA Language Specification](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d5418146-0bd2-45eb-9c7a-fd9502722c74), published revision 3.0 dated 2026-08-18.

## 2026-12-20 — Semantic ParamArray skipped-element parity after fixed arguments

- [x] Extended the existing `TestDefaultMemberAcceptsArguments` table in `internal/semantic/project_test.go` with a skipped first ParamArray element after a supplied required fixed parameter, followed by a supplied variadic value.
- [x] Added a second case with multiple skipped ParamArray elements after the fixed prefix; verifies that skipped positions do not satisfy or erase the required fixed parameter.
- [x] Kept related semantic regressions in the existing module test file.
- [ ] Run focused semantic tests and `go test ./...`; inspect Linux and Windows Actions execution/logs and repair failures.
- Status: regression committed; runtime and CI verification pending. MS-VBAL coverage remains unmeasured; 100% remains the target.
- Test commit: `6e4d8dc1e1688aecdfde909477e6ac7a56259a4f`.

## 2026-12-20 — Default-member ParamArray required-prefix boundary

- [x] Extended the existing `TestDefaultMemberAcceptsArguments` table in `internal/semantic/project_test.go` with two negative cases: a required fixed parameter omitted before a ParamArray, and a comma placeholder incorrectly occupying that required parameter.
- [x] Preserved the existing positive case proving a supplied required fixed parameter may be followed by an empty ParamArray.
- [x] Kept all regressions in the existing semantic module test file; no new test file.
- [ ] Run focused semantic tests and `go test ./...`; inspect Linux and Windows Actions logs and repair actionable failures.
- Status: regression committed; execution and CI validation pending. Overall MS-VBAL protocol coverage remains unmeasured; 100% remains the target.
- Test commit: `1377a3e64766070e0d22ca586bfca51083c11a41`.

## 2026-12-20 — Default-member ParamArray named-call restriction

- [x] Audited the semantic default-member validator against the shared invocation planner and VBA ParamArray rule: when a signature declares ParamArray, every argument must be positional, including arguments mapped to preceding fixed parameters.
- [x] Updated `DefaultMember.AcceptsArguments` to reject named arguments for any ParamArray-bearing signature, before argument mapping.
- [x] Consolidated regression coverage in `internal/semantic/project_test.go`: named ParamArray rejection, named fixed-parameter rejection with a ParamArray tail, and acceptance of an omitted ParamArray placeholder.
- [ ] Run focused semantic tests and `go test ./...`; inspect Linux and Windows CI logs and repair failures.
- Status: implementation and regression committed; test/CI execution pending. Protocol coverage percentage is not yet measured; 100% remains the target.
- Commits: `4cf7a4a87155ed5e7a35005e0c9db631ec29140f`, `ba3c306368bb46b2560e8a346f700bc84af9c745`.

## 2026-12-20 — Default-member ParamArray omitted-element semantics

- [x] Cross-checked the semantic default-member argument validator against the already-corrected interpreter behavior and MS-VBAL ParamArray omitted-element rule: comma placeholders skip elements rather than materializing Missing values.
- [x] Updated `DefaultMember.AcceptsArguments` so positional omissions consumed by a ParamArray are accepted and skipped; required fixed parameters remain subject to ordinary validation.
- [x] Expanded the existing `internal/semantic/project_test.go` table with lone, interior, and post-fixed-parameter omitted ParamArray placeholders, multiple skipped/supplied elements, and named-ParamArray rejection; no new test file.
- [ ] Run focused semantic tests and `go test ./...`; inspect Linux and Windows Actions logs and repair actionable failures.
- Status: implementation and regression committed; execution/CI verification pending. Overall VBA protocol coverage remains unmeasured; 100% remains the target.
- Commits: `265cb766d989882b7336deb9d523edab87a62899` (tests), `ca893bb8ceaaf5ab59e8561f0d738aed60ad1600` (fix).

## 2026-12-20 — ParamArray calls reject all named arguments

- [x] Cross-checked Microsoft VBA Help: procedures declaring ParamArray require every call argument to be positional, not merely the ParamArray tail itself.
- [x] Updated the shared source/Host argument planner to reject any named argument whenever the target signature contains ParamArray, before expression evaluation or Host reads.
- [x] Added a source-level side-effect regression to `internal/interpreter/procedure_paramarray_evaluation_order_test.go`.
- [x] Added Host bridge named-argument rejection to the consolidated ParamArray regression; run focused/full tests when CI runners execute.
- Status: shared planner rule and source regression committed; Host and CI verification pending.
- Commits: `345a3e976a67728fc1e2ff610ef848617885b0fd`, `e7390c4aaef2f0f22bfab289cc8a96c3f689e063`.
- Reference: Microsoft VBA Help, "A procedure with a ParamArray argument cannot be called with named arguments"; MS-VBAL 5.6.13.1.

## 2026-12-20 — ParamArray omission propagation across invocation bridges

- [x] Audited the Project and Host invocation bridges after introducing the skipped-element sentinel; found both had independent ParamArray packing paths.
- [x] Updated `invokePublicProcedureWithParent` to omit the sentinel from packed ParamArray values.
- [x] Updated Host-to-Project argument conversion to preserve Missing markers for omitted ParamArray positions.
- [x] Added consolidated regressions to `internal/interpreter/procedure_paramarray_evaluation_order_test.go` for source calls, Project invocation, and Host invocation.
- [ ] Run focused tests and `go test ./...`; check Linux and Windows CI execution and logs.
- Status: all three interpreter entry paths have explicit implementation and regression coverage; execution/CI verification remains pending.
- Commits: `da9877890edfaf54a936173ddafe4cc2fd0c63f2`, `2182a393a0657dff366846aec8411af9d34440e6`, `f6f1970058d6e2ad020840b49e99574eacc123be`.

## 2026-12-20 — Correct ParamArray omitted-element semantics

- [x] Normative audit found the previous rejection rule was incorrect: VBA permits comma placeholders in ParamArray calls to skip elements; Microsoft documents `MySub Arg1, Arg2, 7,, 44` as supplying selected ParamArray values.
- [x] Replaced the incorrect rejection with an explicit internal omitted-ParamArray sentinel; skipped placeholders are not evaluated and do not become array elements.
- [x] Updated the existing `internal/interpreter/procedure_paramarray_evaluation_order_test.go` regression to assert two supplied expressions are evaluated and the resulting ParamArray contains two elements.
- [x] Updated planning, preflight and execution paths to preserve the sentinel through validation and packing.
- [ ] Audit every consumer of shared source/Host argument positions for sentinel compatibility.
- [ ] Run focused and full tests; inspect Linux and Windows CI. No pass is claimed until jobs actually execute.
- Status: implementation and regression correction committed; Host consumer audit and runtime/CI verification remain open.
- Commits: `a29021b2cdb9cf8d20101a951c6b570ea9748c5f`, `e3b411a672a042e9eede67efc45d2331b4c84390`, `4423c22a71773f405cb4ec89c8218ad1be8e0fa1`, `5f1f9ce58541d38e0412d1371a1fe7ab80055800`.
- Normative references: MS-VBAL 5.3.1.5 and 5.6.13.1; Microsoft VBA Help, "A procedure with a ParamArray argument cannot be called with named arguments".

## 2026-12-20 — Source-level ParamArray omitted-element preflight

- [x] Confirmed the parser preserves an omitted call argument as `ast.MissingExpression`; the argument planner rejects omissions mapped to ParamArray elements.
- [x] Historical note: the initial test premise that an omitted ParamArray placeholder must be rejected was incorrect and has been superseded by the later `Correct ParamArray omitted-element semantics` entry. The original rejection test was replaced with a skip-element test.
- [ ] Execute the focused test and `go test ./...`; inspect Linux and Windows Actions jobs and repair actionable failures.
- [ ] Continue MS-VBAL §§5.6.2–5.6.3 audit for named arguments, Optional placeholders, ParamArray expansion and default-member invocation; maintain clause-level evidence.
- Status: superseded; see the later corrected ParamArray omission implementation and tests. Overall protocol coverage remains unmeasured; 100% remains the target.
- Test commit: `e727893df38fccf705738ecd8b2a3dbb6b8a750d`.

## 2026-12-20 — Explicit receiver-expression type resolution

- [x] Add `ProjectAnalysis.ResolveReceiverType` for statically explicit receiver forms: typed scalar identifiers, parenthesized receiver expressions and `New ClassName`.
- [x] Require `NewExpression` to resolve to a concrete class owned by the current project; reject foreign project identity, non-class, unresolved and late-bound forms.
- [x] Add `ProjectAnalysis.CanInvokeDefaultMemberForExpression` to compose receiver-expression resolution with default-member actual-argument validation without mutating AST nodes.
- [x] Extend the existing `internal/semantic/project_test.go` for `New`, parenthesized identifiers, foreign-project `New`, and unresolved function-call receivers.
- [ ] Add member-chain and function/property-return receiver resolution only when member visibility, accessor selection, and call argument binding can be validated without guessing.
- [ ] Connect expression receiver resolution to source-level implicit-default-member binding while preserving explicit `obj(index)` calls and argument queues.
- [ ] Audit named-argument/ParamArray/Optional rules against the normative VBA language specification.
- [ ] Verify Linux and Windows CI. Latest run remains queued; no test pass is claimed.
- Status: explicit receiver expression resolver and API regressions committed; automatic implicit member binding and full protocol conformance remain open.
- Commits: `e34996f1b7ec3bf48502c29db36efc4c1973087e` (expression receiver resolver), `8de04e0491929880f0fd8aa088184c1747f676fa` (tests).

## 2026-12-20 — Declared receiver type resolution for default-member calls

- [x] Add `ProjectAnalysis.ResolveIdentifierType` to resolve declared scalar identifier types from module or procedure scope, preserving nearest-scope shadowing.
- [x] Reject unresolved/untyped identifiers, ambiguous names, unsupported symbol kinds and array variables/parameters; do not infer Variant/Object late-bound receivers.
- [x] Add `ProjectAnalysis.CanInvokeDefaultMemberForIdentifier` to compose identifier type resolution, concrete project-class gating and actual argument-list validation.
- [x] Add consolidated regressions in `internal/semantic/project_test.go` for module variables, procedure parameters/locals, arrays, untyped identifiers and concrete default-member argument checks.
- [ ] Integrate this call-site predicate into traversal/binding of real `MemberExpression` and zero-argument simple-value contexts; do not rewrite explicit `CallExpression`/index arguments.
- [ ] Extend receiver inference to safe member chains and function/property return values only after their resolution semantics are modeled; preserve unresolved Object/Variant/external receivers for late binding.
- [ ] Audit VBA specification rules for named arguments, ParamArray and default-property invocation contexts.
- [ ] Verify Linux and Windows CI jobs; latest Actions remain queued and no passing test result is claimed.
- Status: declared scalar identifier receiver path is available as a semantic API with regression coverage; automatic source-expression binding remains open.
- Commits: `77171c3b75d8a45bbb098c09bdc64127d30d8898` (receiver type resolution), `bc1350bfea19a8c0ac58f999ec7057c8259322ad` (receiver type tests), `56b829333d3622114929939b9bd5a7251d568b95` (call-site composition), `3de4fcd3f203c470333d9fd80b08f5850ee36f5b` (integration-gate tests).

## 2026-12-20 — Default-member named-argument gate regression

- [x] Extend the concrete-class default-member test to exercise `CanInvokeDefaultMemberArguments` end to end with a case-insensitive matching named argument.
- [x] Verify the same API rejects an unknown named argument while preserving the concrete class type gate.
- [x] Keep regressions in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Implement actual expression receiver type inference and call-site binding. `ResolveExpression` currently intentionally leaves object member names unresolved; a signature predicate alone is not the binder.
- [ ] Audit named ParamArray and omitted-Optional argument rules against MS-VBAL/VBA language documentation.
- [ ] Await and inspect Linux/Windows CI. Runs through #26243 remain queued at the latest check; no test pass is claimed.
- Status: API-level end-to-end gate regression added; implicit default-member expression binding remains incomplete.
- Commit: `4cfff82195098af709b7ef67f907e3a5cfa4383e`.

## 2026-12-20 — Default-member actual argument-list validation

- [x] Add `DefaultMember.AcceptsArguments` for actual AST argument lists, not only argument counts.
- [x] Validate case-insensitive named-parameter matching, unknown names, duplicate assignments, required omissions, Optional omissions, positional ordering, excess positional arguments and ParamArray consumption.
- [x] Reject nil/malformed argument nodes and ambiguous/empty parameter names rather than silently treating them as valid calls.
- [x] Add `ProjectScopes.CanInvokeDefaultMemberArguments` using the existing concrete-project-class gate; argument AST nodes are inspected without mutation.
- [x] Keep the added regression matrix in `internal/semantic/project_test.go`.
- [ ] Audit the VBA specification for any permitted named-argument/ParamArray corner cases before treating this predicate as normative conformance.
- [ ] Integrate at the actual expression binder/evaluator boundary. The repository's current `ResolveExpression` documents that object member names are not resolved there; do not claim implicit member invocation is complete.
- [ ] Run focused/full Go tests and verify Linux and Windows Actions. CI runner queue is still congested; no passing test result is claimed until jobs complete.
- Status: argument-list validation API committed; semantic expression binding and full protocol audit remain open.
- Commits: `ae3b6a107b9fa4699b76aa7722e3fd0abb61c801` (argument validation), `59d6f47d55aeb33255766b153832199e6d046b61` (ambiguous parameter guard), `28fb51664d88254ba84ebb59ef81696dc7b41c55` (ProjectScopes API), `a8b84e622c53cc6c8fd0eddaeca9cb0eb229033d` (tests).

## 2026-12-20 — Concrete-class default-member type gate

- [x] Add `ProjectScopes.DefaultMemberForType` to expose default-member metadata only for a concrete `ClassInstanceType` whose class symbol and project identity belong to the current project.
- [x] Add `ProjectScopes.CanInvokeDefaultMember` to combine the concrete-class gate with signature argument-count compatibility.
- [x] Add regressions for concrete class, required-argument arity, Object, Variant, UDT, external and foreign-project types in the existing `internal/semantic/project_test.go`.
- [ ] Integrate into a real expression/use-site binder. Current semantic analysis still does not rewrite or bind arbitrary object member expressions, so this API is intentionally metadata-only and must not be mistaken for completed implicit invocation.
- [ ] Add parser/source-level cases for `obj`, `obj()`, `obj(index)`, and explicit named/positional calls once the expression binding boundary is implemented; preserve all explicit argument nodes.
- [ ] Verify focused/full Go tests and Windows native Automation CI. Latest observed runs remain queued; no test pass is claimed.
- Status: concrete project-class type gate and arity composition committed; use-site binding remains open. No protocol coverage percentage claimed.
- Commits: `6a8713d855a4ac885fa2c44ce84d8b3582167e97` (type gate), `6d3e698f1a0a66e3dabb6e696e0172e768c31f7f` (tests).

## 2026-12-20 — Default-member argument-list arity primitive

- [x] Add a signature-level `DefaultMember.AcceptsArgumentCount` predicate, separate from metadata candidate discovery.
- [x] Cover required, Optional, zero-parameter, and ParamArray signatures, including too-few/too-many arguments and malformed Optional/ParamArray combinations.
- [x] Keep the regressions in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Integrate this predicate into an expression/use-site binder that has a concrete statically known class receiver; the current `ResolveExpression` intentionally resolves lexical identifiers only and does not bind arbitrary object members.
- [ ] Preserve explicit argument queues and keep Object/Variant late binding unresolved; add integration cases only at the real binding boundary.
- [ ] Run focused/full Go tests and verify Ubuntu plus Windows native Automation CI. The latest Actions runs remain queued at the time of this update; no passing test result is claimed.
- Status: signature arity classification primitive and table-driven regressions committed. This does not yet perform implicit member invocation or complete MS-VBAL §5.6.2–5.6.3. Overall protocol coverage remains unmeasured; 100% remains the target.
- Commits: `e6174f8e754e0ff71b6551b907e3ada34cd8104c` (predicate), `d3d2691fdb696d71ebded20d646b55a757b09303` (invalid-signature guard), `fd0af10ba2a74013dfba799802219a99ad29dd51` and `a46a24c8edd3f4747e85d776b7c14f933ef3e58c` (tests).

## 2026-12-20 — Default-member candidate discovery versus call arity

- [x] Extend the existing default-member metadata table with a required-index Property Get, Optional-parameter Property Get, ParamArray Property Get, and Optional-parameter Function.
- [x] Assert candidate discovery remains independent of call-site arity: a Public Property Get/Function with parameters is still valid default-member metadata; the use site must separately determine whether its argument queue is compatible.
- [x] Keep all cases in `internal/semantic/project_test.go`; no new test file.
- [ ] Implement and test the distinct zero-argument compatibility rule at the actual simple-value evaluation/binding boundary; required parameters must block implicit zero-argument conversion, while Optional and ParamArray may accept it.
- [ ] Preserve explicit indexed/default invocation argument queues and keep Object/Variant late binding unresolved without a concrete class type.
- [ ] Execute focused/full Go tests and verify Ubuntu plus Windows native Automation CI; the runner queue is still preventing validation.
- Status: metadata/call-arity separation regression committed; no implicit call behavior is implemented by this test. Overall MS-VBAL coverage remains unmeasured; 100% remains the target.
- Test commit: `0e97f7fd2759ab4f56772e7fe2cca829aa5df65c`.

## 2026-12-20 — Nonzero radix dispatch-ID conformance regressions

- [x] Expand the existing consolidated semantic dispatch-ID test to cover negative decimal IDs and positive hexadecimal/octal IDs.
- [x] Include LongLong-suffixed decimal, hexadecimal, and octal forms, including negative radix values; assert every nonzero value remains an ordinary dispatch ID and does not publish default-member metadata or emit SEM050.
- [x] Reuse `internal/semantic/project_test.go`; no additional test file.
- [ ] Execute focused/full Go tests and inspect Ubuntu plus Windows native Automation CI; all recent Actions runs were still queued at the last check.
- Status: regression matrix committed; test execution and normative numeric-boundary audit remain open. No overall protocol coverage percentage is claimed.
- Test commits: `46ad0e8ec3968a1facc9a44f1f28ea967faca04b`, `aeb51fd4e7a706f3e0a57c61b1c3be0592ded6ce`.

## 2026-12-20 — LongLong radix-form member IDs

- [x] Extended the existing default-member metadata table in `internal/semantic/project_test.go` with hexadecimal `&H0^` and octal `&O0^` cases, complementing decimal `0^`.
- [x] Kept all cases in the existing semantic project test file; no test-file proliferation.
- [ ] Execute focused semantic tests and the full Go suite; Actions runs are still queued and do not constitute execution evidence.
- Status: regression cases committed in `7e646c6cba2407f288aa04f1b26ac667785346a9`; runtime validation pending.

---

## 2026-12-20 — VB_UserMemId LongLong integer suffix

- [x] Confirmed the VBA lexer accepts `^` as the LongLong numeric type-declaration character and preserves it in integer-literal tokens.
- [x] Extended `vbaIntegerAttributeValue` to normalize the LongLong suffix alongside `%` and `&` before parsing the integer value.
- [x] Added the `0^` regression to the existing `internal/semantic/project_test.go` default-member metadata table; no new test file.
- [ ] Execute focused semantic tests and full Go tests; inspect the push Actions runs and both Linux/Windows job logs.
- Status: implementation and regression committed; CI execution pending. This closes one literal-normalization case only; default-member binding semantics and overall MS-VBAL coverage remain open and unmeasured.

---

## 2026-12-20 — VB_UserMemId integer type-declaration suffix

- [x] Continued the default-member attribute literal audit and found that `vbaIntegerAttributeValue` accepted the Long suffix `&` but rejected the Integer suffix `%`, although both are integer type-declaration characters.
- [x] Normalize the trailing `%` as well as `&` before decimal/hex/octal parsing; preserve rejection of non-integer expressions and non-integer suffixes.
- [x] Added `0%` to the existing default-member metadata table in `internal/semantic/project_test.go`; no new test file.
- [x] Commits: implementation `07a7ad8d66a720af1d4f22a2ddf488bc0254ea1a`; regression `44bf149e84bd3dae845da78f1bc89e3cffd66013`.
- [ ] Verify push Run #26213 (ID `50563365353`) and inspect both Go 1.23 and Windows native Automation job outcomes/logs.
- Status: implementation and regression committed; CI validation pending. This closes an integer-literal normalization gap, not the broader default-member binding or late-bound receiver protocol. Overall MS-VBAL coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Default-member metadata audit correction and integer-literal coverage

- [x] Re-inspected current `main`: `internal/semantic/default_members.go` already defines typed `DefaultMember` metadata and validates class `VB_UserMemId` attributes against eligible Public Property Get / Function declarations.
- [x] Confirmed `BuildProjectScopes` indexes validated metadata after declaration indexing and `AnalyzeProjectSemantics` publishes `SEM050` diagnostics for invalid metadata.
- [x] Confirmed existing consolidated `internal/semantic/project_test.go` already covers valid Property Get / Function metadata, nonzero IDs, malformed values, missing/private targets, duplicate attributes, and multiple defaults.
- [x] Extended `TestBuildProjectScopesIndexesValidatedDefaultMembers` with hexadecimal zero, octal zero, explicit positive zero, and negative zero attribute literal forms; no new test file.
- [x] Committed test increment as `3615581852c1a0dc7dcf77606714d22414b5076f`.
- [x] Traced test commit to push Actions run #26207 (ID `50563193297`); checked both jobs. Go 1.23 Test and Windows native Automation remain `queued` with `steps=null`; queued jobs are not validation.
- [ ] Continue the clause-to-implementation audit for MS-VBAL default-member binding and late-bound Object/Variant receivers; do not infer a static receiver type where binding is unresolved.
- Status: prior claim that the typed default-member metadata model was missing was stale and is superseded by this audit. The new literal-form regression is committed but execution is pending. Overall MS-VBAL protocol coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Default-member attribute parser boundary

- [x] Audited the expression parser: postfix member/index/call nodes are explicit; it does not synthesize an implicit default-member access node.
- [x] Confirmed exported module attributes are retained as raw named attributes, including member-qualified names.
- [x] Extended the existing `TestParseModuleAttributes` case with `Attribute Item.VB_UserMemId = 0`; no new test file.
- [ ] Validate parser test and CI execution.
- [ ] Before semantic Get-target changes, define a typed interpretation for `VB_UserMemId = 0` and accessor signatures; do not mistake a raw attribute for proof that the expression is a variable lvalue.
- Status: parser preservation boundary now has explicit regression coverage. Default-member semantic classification remains open; overall MS-VBAL coverage remains unmeasured and 100% remains the target.

---

## 2026-12-20 — Indexed Property Get target diagnostic precedence

- [x] Strengthen the existing indexed Property Get/Let regression by making the Get return type Object.
- [x] Assert the indexed property is diagnosed as SEM030 (not a variable) with the original Get-target span.
- [x] Assert SEM031 is not also emitted: a callable property's return type must not be reclassified as variable storage.
- [x] Keep the regression in `internal/semantic/project_test.go`; no new test file.
- [ ] Run focused and full Go tests; inspect the push CI run and repair any actionable failures.
- [ ] Continue the MS-VBAL §5.4.5.12 matrix with default-member syntax only after confirming how the parser represents implicit/default member access; preserve unresolved late-bound cases.
- Status: stronger diagnostic-precedence regression committed; execution/CI validation pending. Overall protocol coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Imported UDT-array rank and nested-field resolution coverage

- [x] Extend the existing imported UDT-array semantic fixture with an Object-bearing element UDT.
- [x] Cover zero indices and excess indices for a fixed rank-1 UDT array; assert `ErrInvalidUDTArrayIndex`.
- [x] Cover indexed traversal into an imported UDT array element's nested `Payload` field and assert its resolved Object type.
- [x] Keep all related cases in `internal/semantic/project_test.go`; no new test file.
- [x] Commit as `d5606fbd3ff57f29cba5bbb8e50251a97b270fc6`.
- [ ] Obtain CI execution evidence; Run #26143 (`50557285217`) was still queued at the latest check.
- [ ] Continue auditing default-member and late-bound Get targets against MS-VBAL §5.4.5.12; do not infer a static type where binding is unresolved.
- Status: imported UDT-array rank and nested-path regression coverage committed; CI pending. Overall protocol coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Nested With over indexed UDT Get-target coverage

- [x] Extend the existing With-relative UDT regression with nested `With record.Lines(i)`.
- [x] Cover leading-dot `.Payload` (Object) and `.Count` (Long) under the nested receiver; expect the Object leaf to be diagnosed and the Long leaf to remain valid.
- [x] Keep the matrix in `internal/semantic/project_test.go`; no extra test file and no production behavior change.
- [x] Commit as `32e84c7913e5d50bd3a09a3bfd104a78cee8c016`.
- [ ] Validate through CI; the previous Run #26141 (`50557207502`) remained queued for Go Test and Windows Native Automation.
- [ ] Continue mapping Default Member and late-bound cases to the exact MS-VBAL §5.4.5.12 wording before changing classification behavior.
- Status: Nested With/indexed UDT regression committed; CI pending. Overall protocol coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — With-relative indexed UDT Get-target coverage

- [x] Extend the existing With-relative nested-UDT matrix with `.Lines(i).Payload` and the safe sibling `.Lines(i).Count`.
- [x] Assert exactly two forbidden Object-leaf diagnostics across direct and indexed paths, with the Get-target span preserved.
- [x] Keep all related coverage in `internal/semantic/project_test.go`; no new test file or speculative resolver change.
- [x] Commit as `fd77af0364b40dc5e387ed0319f2e4ae28814571`.
- [ ] Obtain CI execution evidence; prior Run #26139 (`50557114991`) still had both jobs queued when checked.
- [ ] Continue auditing default-member and late-bound target behavior against MS-VBAL §5.4.5.12.
- Status: With-relative indexed UDT target regression committed; CI pending. Overall protocol coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — With-relative nested UDT Get-target coverage

- [x] Add a semantic regression for a nested leading-dot target inside `With record`: `.Inner.Payload` (Object) versus `.Inner.Count` (Long).
- [x] Assert exactly one forbidden-type diagnostic and verify it retains the Get target span.
- [x] Keep the case in `internal/semantic/project_test.go`; no new test file and no runtime behavior change.
- [x] Commit as `b5df3cf0225d837621978a878fdb6b0807d41dc5`.
- [ ] Obtain CI execution evidence; Run #26137 (`50557001871`) remains queued for both Go 1.23 Test and Windows Native Automation.
- [ ] Continue Get-target audit for default-member and late-bound receiver boundaries, then map remaining MS-VBAL §5.4.5.12 requirements to explicit tests.
- Status: With-relative nested UDT target regression committed; validation pending. Overall MS-VBAL coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Imported indexed UDT-array Get-target coverage

- [x] Add a referenced-project UDT with a rank-2 array field of another imported UDT and exercise `order.Lines(i, j).Payload`.
- [x] Include the safe Long sibling leaf `order.Lines(i, j).Count`; assert exactly one forbidden Object-leaf diagnostic and the Get-target span.
- [x] Keep the regression in `internal/semantic/project_test.go`, alongside the existing Get-target matrix.
- [x] Commit as `099d4200229f99b7d0bc2c3785d215f23646c811`.
- [ ] Obtain CI execution evidence for the new test commit; the prior Run #26134 (`50556911478`) still has Go 1.23 Test and Windows Native Automation queued without steps.
- [ ] Validate the imported-array case, then continue reviewing unresolved/default-member/late-bound target cases against MS-VBAL §5.4.5.12.
- Status: imported rank-2 UDT-array nested-field regression committed; CI validation pending. Overall MS-VBAL coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Multidimensional and imported nested UDT Get-target coverage

- [x] Add a two-index Get array-element regression using an array of a UDT recursively containing Object, plus a safe UDT array control.
- [x] Add a loaded-project reference regression for `LibraryAlias.Types.OuterRecord`, with a nested imported UDT Object leaf and a safe Long leaf.
- [x] Assert exactly one forbidden-type diagnostic in each matrix and verify the complete Get target span.
- [x] Keep both cases in `internal/semantic/project_test.go`; no new semantic test file and no speculative implementation change.
- [x] Commit tests as `32e9e0048081d2558c3660c278fc4b60d595e932`.
- [ ] Obtain workflow run and execution evidence for this commit; immediate workflow lookup returned no run.
- [ ] Recheck Run #26132 (`50556800372`): Go 1.23 Test and Windows Native Automation are still queued with no steps; queued jobs are not validation.
- [ ] Continue protocol audit for imported UDT arrays and multidimensional array field paths, then explicitly test unresolved/default-member/late-bound target boundaries against MS-VBAL §5.4.5.12.
- Status: multidimensional and imported nested-UDT regression tests committed; execution pending. This is targeted clause coverage, not full §5.4.5.12 closure. Overall MS-VBAL coverage remains unmeasured; 100% remains the release target.

---

## 2026-12-20 — Indexed UDT-array Get-target field coverage

- [x] Add a regression for an indexed UDT array field followed by a nested field access: `order.Lines(index).Payload`.
- [x] Include a safe Long sibling field at `order.Lines(index).Count` and assert exactly one forbidden-type diagnostic with the Get-target span.
- [x] Keep the case in `internal/semantic/project_test.go`; no new test file and no runtime behavior change.
- [x] Commit test as `169e8535b6904baefd0b6591a49124f672506ed7`.
- [ ] Obtain workflow run and execution evidence for this commit; the immediate workflow lookup returned no run.
- [ ] Recheck Run #26130 (`50556732312`): both Go 1.23 Test and Windows Native Automation jobs remain queued with no steps. No validation pass is claimed.
- [ ] Continue with multidimensional array element targets and imported-project nested UDT/array field paths, then reconcile dynamic/default-member unresolved cases against the normative specification.
- Status: indexed UDT-array leaf-field test committed; execution pending. §5.4.5.12 is not closed and overall MS-VBAL protocol coverage remains unmeasured; 100% remains the target.

---

## 2026-12-20 — Nested UDT Get-target field path coverage

- [x] Extend the existing semantic Get-target regression file with a nested UDT path: `OuterRecord.Inner.Payload` where the leaf is Object, plus a Long control field.
- [x] Assert exactly one forbidden-type diagnostic and preserve the complete Get target span.
- [x] Keep the regression in `internal/semantic/project_test.go`; no additional test file or runtime behavior change.
- [ ] Obtain Actions execution evidence for source commit `f7533feb0abae5694e5f65a8aad7e57b9208224c`; the workflow lookup has not yet returned a run for this commit.
- [ ] Recheck earlier Run #26127 (`50556648994`): Linux Go 1.23 and Windows Native Automation jobs remain queued with no steps, so the prior array-element test is not yet validated.
- [ ] Next: exercise nested UDT paths across imported type ownership and array-valued intermediate fields; verify the latter remains unresolved until indexed, then test indexed element field resolution where AST semantics support it.
- Status: nested UDT leaf type regression committed; execution pending. This does not close all §5.4.5.12 cases. Overall protocol coverage remains unmeasured; 100% remains the release target.

---

## 2026-12-20 — Get array-element declared-type coverage

- [x] Extend the consolidated semantic Get-target matrix with indexed array-element destinations.
- [x] Cover an array of a UDT recursively containing Object, a safe scalar-only UDT array, and an Object array; assert exactly the two forbidden element types are diagnosed.
- [x] Preserve the existing `internal/semantic/project_test.go`; no new test file and no speculative runtime change.
- [x] Correct the index fixture to use the repository's actual AST `MissingExpression` node shape.
- [x] Trace source test commit `435190f333c2e5a33db44b5fb1cff408355be7c2` to push Actions run #26127 (ID `50556648994`).
- [x] Inspect Linux Go 1.23 job `155997465403` and Windows native Automation job `155997465582`; both remain `queued` with `steps=null` and no runner execution.
- [ ] Obtain actual execution evidence for focused semantic tests and the full Linux/Windows Actions jobs; queued jobs are not validation.
- [ ] Continue §5.4.5.12 matrix with multidimensional indices, nested UDT field paths, and unresolved/default-member late-bound boundaries; only implement behavior supported by normative semantics.
- Status: regression committed; execution pending. This closes test coverage for direct array element declared types, not the whole §5.4.5.12 clause. Overall MS-VBAL coverage remains unmeasured; 100% is still the target.

---

## 2026-12-20 — Main HEAD #26124 CI gate and next semantic coverage slice

- [x] Confirm the active development branch is `main`; latest observed HEAD before this plan update is `7f3bcb515ac5ede4241595367c425d7e8230b9ba` (`docs(status): record Property accessor Get target coverage`).
- [x] Reconcile the current Get-target work: recursive class/imported UDT Object detection, qualified standard-module target visibility (including Private member exclusion and receiver shadowing), and rejection of Property Get/Set accessors are represented in the consolidated `internal/semantic/project_test.go`.
- [x] Inspect push Actions run #26124 (ID `50556271406`) for that exact source HEAD.
- [x] Inspect both jobs: Windows native Automation (job `155996262838`) and Test (Go 1.23) (job `155996263012`) are `queued`, with `steps=null`; no runner has executed source or tests.
- [ ] Recheck run #26124 after runner allocation; inspect job steps and logs, repair concrete failures, and record exact test evidence. Queued is neither pass nor source failure.
- [ ] Next semantic slice: audit ambiguous qualified module-member resolution and default-member/late-bound Get destinations against MS-VBAL §5.4.5.12; add only demonstrated gaps to `internal/semantic/project_test.go` (do not create another semantic test file).
- [ ] Continue LP-01 clause-to-implementation/test/evidence matrix and close each normative clause with implementation mapping plus positive, negative, boundary, and error-state tests. Overall protocol coverage is unmeasured; 100% remains the release target, not a claimed percentage.
- [ ] Keep file-I/O tests consolidated in `internal/interpreter/builtin_file_io_test.go` and `internal/interpreter/get_put_file_test.go`; do not split same-module cases into new files.
- Status: current source changes await actual Actions runner execution. No test, race, vet, formatting, cross-compile, or Windows Automation pass is claimed.

---

## 2026-12-20 — Qualified module Get target visibility matrix

- [x] Extend the qualified standard-module Get-target regression with a Private Object variable.
- [x] Assert inaccessible Private members are not incorrectly resolved as externally visible module variables; existing exact diagnostic counts ensure only the public Object member is rejected and the public Long control is accepted.
- [x] Keep the expanded matrix in internal/semantic/project_test.go.
- [ ] Execute focused/full tests and inspect the implementation/test Actions runs; current runner queue remains the validation blocker.
- [ ] Continue with ambiguous module member names, local receiver shadowing, and property/default-member target semantics.
- Status: regression added; execution pending. This extends one targeted MS-VBAL §5.4.5.12 matrix, not full clause closure.

---

## 2026-12-20 — Qualified standard-module Get targets

- [x] Add MS-VBAL §5.4.5.12 coverage for qualified standard-module variable lvalues (ModuleName.Variable).
- [x] Verify a Public Object member is rejected as a forbidden Get destination while a Public Long member is accepted.
- [x] Resolve qualified module members through the existing project-scope visibility rules; preserve ordinary instance-member lookup when a local receiver shadows the module name.
- [x] Keep regression cases in internal/semantic/project_test.go; no new test file.
- [ ] Run focused semantic tests and inspect Linux/Windows Actions jobs for the exact implementation commit.
- [ ] Extend the matrix to private/inaccessible and ambiguous module targets, then continue property/default-member and late-bound semantics.
- Status: implementation and regression are committed; validation awaits Actions runner execution. Overall MS-VBAL coverage remains unmeasured; 100% is the target.

---

## 2026-12-20 — Get target recursive class-member UDT regression

- [x] Extend MS-VBAL §5.4.5.12 Get-target coverage from direct class Object members to a public class data member whose declared UDT recursively contains Object.
- [x] Add a safe sibling class UDT member and assert it does not produce a forbidden-target diagnostic.
- [x] Assert exactly one SEM031 diagnostic and preserve the Get target source span.
- [x] Keep all cases in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Execute the focused semantic test and full Go/Windows CI; implementation is committed but test execution is not yet evidenced.
- Test commit: `54263d34ee498baf037be26e97022c47e52a69bf`.
- [ ] Inspect the Actions run for this commit when the workflow appears; queued/no-runner states do not count as validation.
- Status: closes one recursive class-instance member target test gap only. Qualified module-member lvalues, dynamic/default-member binding, and remaining normative §5.4.5.12 cases remain open. Overall MS-VBAL coverage is unmeasured; 100% remains the target.

---

## 2026-12-20 — Main HEAD #26104 CI queue gate and Get-target continuation

- [x] Re-read the latest main HEAD `90f69aa3d853c0da4cd388e272f1c3c21541dcd3` and reconcile the newest semantic Get-target increment.
- [x] Inspect push workflow run #26104 (ID `50555308493`) for that exact HEAD.
- [x] Inspect both jobs: Linux `Test (Go 1.23)` (job `155993292455`) and Windows native Automation (job `155993292714`) remain `queued`, with no runner allocation and no executed steps.
- [x] Confirm the queue state is neither a source-level failure nor a passing validation; do not claim test, race, vet, formatting, cross-compile, or native Automation success.
- [ ] Recheck run #26104 when runner allocation changes; inspect job steps/logs and repair any concrete failures, then record the exact commit/run evidence.
- [ ] Keep the next §5.4.5.12 work focused on the remaining Get-target classes: qualified module-member lvalues, named-class declarations, property/default-member and late-bound destinations. Add cases to `internal/semantic/project_test.go` and the existing interpreter Get/Put test file only where the relevant module already owns tests.
- [ ] Continue LP-01 clause-to-implementation/test/evidence accounting. Overall MS-VBAL protocol coverage remains unmeasured; 100% is the target, not a claimed percentage.
- Status: CI runner allocation is still the immediate validation blocker. Runtime edits remain gated on actionable validation evidence; do not mistake queued jobs for successful tests.

---

## 2026-12-20 — Cross-project recursive UDT Get-target coverage

- [x] Audited the current MS-VBAL §5.4.5.12 Get-target classifier and the existing consolidated semantic regression suite.
- [x] Added a cross-project case where a Public imported UDT contains a nested UDT whose field is Object; Get into the outer imported UDT must emit exactly one SEM031 diagnostic.
- [x] Added a safe imported scalar UDT in the same procedure and asserted it does not produce a forbidden-target diagnostic.
- [x] Kept the regression in internal/semantic/project_test.go; no new test file.
- [ ] Execute the focused semantic test and full Go/Windows CI; repair any concrete compile/test failures. A queued workflow is not a pass.
- Test commit: 577fdcb08c88710e1ae91970bdb912c200dad129.
- CI: push run #26102 (ID 50555270018) was created for this commit and is currently queued; inspect jobs/logs when runners start.
- Status: closes one cross-project recursive UDT test gap only. Qualified module-member lvalues, property/default-member and late-bound targets remain open; overall MS-VBAL coverage remains unmeasured.


---

## 2026-12-20 — Main HEAD and Actions queue recheck

- [x] Confirm the target branch is `main`; current observed HEAD is `2c7d12c4d19ad2382c1b709ebfa91ad29a22a273` (`docs(plan): track module declaration reference diagnostics`).
- [x] Inspect the push workflow for run #26094 (ID `50554623521`) on that exact HEAD.
- [x] Inspect both jobs: Linux `Test (Go 1.23)` (job `155991132839`) and Windows native Automation (job `155991133137`) are `queued`; both have no assigned runner and an empty step list.
- [x] Confirm this is not a source-level test failure and not a successful validation; no formatting, test, race, vet, cross-compile, or native Automation result is available.
- [ ] Wait for an Actions runner to execute; then inspect actual step outcomes and logs, fix concrete failures, and record the resulting run/commit evidence.
- [ ] Keep the next runtime change behind actionable validation evidence rather than layering speculative edits on unexecuted file-I/O and interpreter changes.
- [ ] Resume LP-01 clause-by-clause inventory and P0 LP-02/LP-03/LP-05/LP-06 plus LP-08 revision-3.0 conformance work once the validation gate yields actionable results. LP-04 remains deferred pending normative/reference-runtime evidence.
- Status: CI runner allocation remains blocked. Overall MS-VBAL clause coverage is still unmeasured; 100% remains the target, not a claimed result. Continue consolidating same-module tests in the existing files.

---

## 2026-12-20 — Follow-up CI observation (runs #26011 and #26015)

- [x] Trace the latest source test increment `3a50ea0c62779f1f298c9055f0e516b810190641` (mixed nested UDT array identity) to push run #26011, ID `50522742206`.
- [x] Inspect run #26011 jobs: Linux `Test (Go 1.23)` and Windows native Automation are both `queued`; both have `steps=null` and no logs.
- [x] Inspect the subsequent documentation push run #26015, ID `50522917943`: both jobs are also queued with no steps.
- [ ] Do not stack speculative runtime edits on top of unexecuted interpreter/file-I/O tests. First obtain runner execution and use its diagnostics to select the next code repair or protocol gap.
- [ ] When Actions runs, inspect formatting, full tests/coverage, race, vet, Windows cross-compilation and native Automation outcomes; fix concrete failures and record run IDs/results.
- [ ] Continue clause-by-clause MS-VBAL inventory and implementation after the validation gate; overall protocol coverage remains unmeasured and the 100% target is open.
- Status: CI infrastructure queue remains the immediate blocker. No local test run or successful CI result is claimed in this update.

## 2026-12-20 — CI queue audit and validation gate

- [x] Reconcile the current main-branch file-I/O work against the existing plan; retain the consolidated module test files `internal/interpreter/builtin_file_io_test.go` and `internal/interpreter/get_put_file_test.go`.
- [x] Inspect the newest observed Go Actions run #25979 (ID `50521534646`): both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` are still `queued`, with `steps=null`; no source execution, pass, or failure can be inferred.
- [x] Recheck the Open duplicate-conflict test commit `79d40cf449439ad86bfbb99501dc8f04d9dec225`: run #25951 (ID `50519507746`) is also queued.
- [ ] Obtain an executable Actions run with job steps/logs; diagnose and repair any source, test, formatting, vet, or Windows Automation failures rather than treating runner starvation as a pass.
- [ ] Once runners are available, execute focused interpreter file-I/O tests, `go test ./...`, race, vet, gofmt, and Windows native Automation; record exact evidence.
- [ ] Resume the next MS-VBAL clause-driven gap after validation. LP-01 clause accounting and the overall 100% language-protocol target remain open; no protocol percentage or CI pass is claimed.
- Status: validation is infrastructure-blocked at this checkpoint. Continue adding tests only when they close a named protocol gap, and keep same-module cases in the existing test files.

## 2026-12-20 — Open duplicate-conflict error precedence

- [x] Add a collision case where the requested file number is already occupied and the requested path is associated with a different open file number.
- [x] Verify duplicate file-number validation wins before duplicate Output/Append path validation.
- [x] Verify both pre-existing associations and target file contents remain unchanged after rejection.
- [x] Reuse `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.4.5.1 Open validation ordering and file-number/path association errors; this test pins implementation error precedence where both constraints are violated.
- Test commit: `79d40cf449439ad86bfbb99501dc8f04d9dec225`.
- CI: prior runs #25949–#25950 were queued; this test commit's workflow status is pending observation.

## 2026-12-20 — Open path-conflict existing-mode matrix

- [x] Expand the existing Output/Append duplicate-path test across pre-existing Input, Binary, and Random associations.
- [x] Verify both Output and Append reject every already-associated path with VBA error 55.
- [x] Verify the original association remains registered, the attempted file number stays unopened, and rejected Output does not truncate existing contents.
- [x] Reuse `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.4.5.1 Open path-association restriction; six existing-mode/attempted-mode combinations now covered. This remains targeted Open coverage, not a complete clause audit.
- Test commit: `0038d1613fb46fc963011ea50c305f8e955eba6c`.
- CI: previous runs #25947–#25948 were queued; this commit's workflow status is pending observation.

## 2026-12-20 — Open provider nil-stream contract

- [x] Extend the existing Open provider fixture to model a provider returning `(nil, nil)`.
- [x] Verify Open rejects the invalid provider result with an explicit nil-stream error and does not register the requested file number.
- [x] Reuse `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: Open stream acquisition/provider contract and failed-open state atomicity; this validates an implementation boundary supporting the VBA Open statement, not a separately specified language clause.
- Test commit: `94da047615f44c70faef729e33266866e4303c43`.
- CI: latest observed prior run #25946 (`50519217022`) remained queued; the new test commit has not yet been observed in Actions.

## 2026-12-20 — Open same-path association mode matrix

- [x] Extend the existing Open/file-I/O test suite to cover additional Input, Binary, and Random associations to a path already open under another file number.
- [x] Verify both file-number associations remain registered and closing one does not remove the other.
- [x] Keep the test in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.4.5.1 Open path-association restrictions; supplements existing Output/Append duplicate-path rejection tests. This is a targeted mode matrix, not complete Open protocol coverage.
- Test commits: `bf2c59505c74223b666fdcd2c6e8c3bddeda4f2f`, `ccab6ad368d7edea1364df2317a316a8e9095f00`.
- CI: push run #25945 (`50519172964`) is queued; no job execution or result is available yet.

## 2026-12-20 — FreeFile scalar Variant Let-coercion matrix

- [x] Extend the existing public FreeFile built-in test with Boolean, numeric String, nonnumeric String, and Empty arguments.
- [x] Verify False and Empty coerce to Integer 0 and select range 0; numeric Strings "0" and "1" select ranges 0 and 1.
- [x] Verify True (Integer -1) and a nonnumeric String are rejected rather than silently selecting a range.
- [x] Reuse `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL FreeFile built-in argument semantics and Variant Let-coercion; scalar conversion cases only, not complete built-in or language-protocol coverage.
- Test commits: `52588b35ad14b90acb38f0c6ac8be97aa2ae85c7`, `77be0faee0c10b24518f807fd242043736504076`.
- CI: push run #25942 (`50519027545`) is queued; Go 1.23 and Windows native Automation have not started, so execution and pass/failure remain unverified.

## 2026-12-20 — FreeFile Integer-coercion midpoint boundaries

- [x] Extend the existing public built-in argument validation test with positive and negative halfway values.
- [x] Verify midpoint-to-even conversion maps 0.5 and -0.5 to range 0 (lowest free number 1).
- [x] Verify 1.5 and -1.5 round to out-of-domain Integer values and are rejected.
- [x] Reuse `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL FreeFile built-in argument semantics and Variant Let-coercion; midpoint/range boundary cases only, not complete built-in or language-protocol coverage.
- Test commit: `4955a290787a267af84a68953b011d9282eb0e53`.
- CI: push run #25939 (`50518884516`) is queued; Go 1.23 and Windows native Automation jobs have `steps: null`, so execution and pass/failure remain unverified.

## 2026-12-20 — Random Seek upper midpoint-to-Long coercion

- [x] Extend the existing Random Seek source-level coercion suite with the upper halfway operand 3.5.
- [x] Verify ties-to-even selects Long record 4 and that the subsequent Get reads the fourth record.
- [x] Keep Random and Binary midpoint cases together in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion and §5.4.5.3 Seek position; Random upper-midpoint boundary complements existing 2.5 coverage, not complete Seek or language-protocol coverage.
- Test commit: `118e01ad4db3a8dd3e1733bf1812947c4ab338d8`.
- CI: push run #25937 (`50518796648`) is queued; test execution and pass/failure remain unverified.

## 2026-12-20 — Seek decimal-to-Long banker's rounding boundaries

- [x] Add source-level Binary Seek coverage for halfway decimal operands 2.5 and 3.5.
- [x] Assert VBA Long conversion rounds ties to even (2.5 -> 2; 3.5 -> 4), rather than truncating or rounding away from zero.
- [x] Verify resulting zero-based stream offsets and 1-based logical Seek positions, with unchanged file length.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion and §5.4.5.3 Seek position; halfway rounding boundary only, not complete Seek or language-protocol coverage.
- Test commits: `4026ca076fa934c18fe4227cb3ac1bb4c7413464`, `a7f9d7ee18dd4cb01b902c7c3d6e80ad71c657c6`.
- CI: latest plan commit push run #25935 (`50518696225`) is queued; Go 1.23 and Windows native Automation jobs have `steps: null`, so neither test execution nor pass/failure is verified.

## 2026-12-20 — Seek non-numeric String coercion failure boundaries

- [x] Extend the existing Binary/Random Seek Variant-to-Long coercion matrix with a non-numeric String operand (`"not-a-number"`).
- [x] Assert the operand maps to VBA error 13 (Type mismatch) in both Binary and Random modes.
- [x] Reuse the existing state-preservation assertions for stream cursor, LOF, Loc, and prior incomplete-Get EOF state.
- [x] Keep all Seek coercion cases in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion and §5.4.5.3 Seek position; invalid String failure-path coverage only, not complete Seek or language-protocol coverage.
- Test commit: `e826ff386b306dbca960d6703b934f093c4347fc`.
- CI: push run #25931 (`50518533075`) is queued; Go 1.23 and Windows native Automation jobs have no runner steps yet, so execution and pass/failure remain unverified.

## 2026-12-20 — Random Seek numeric-String coercion success path

- [x] Extend the existing numeric-String Seek regression to source-level Random mode, reusing `internal/interpreter/get_put_file_test.go`.
- [x] Assert the String operand `"3"` is coerced to VBA Long record 3, with a 4-byte record length and resulting byte cursor 8.
- [x] Assert writable Random Seek extends the file to the third record extent (LOF 12) and publishes Loc 3.
- [x] Keep Binary and Random Seek coercion tests together in the existing file-I/O test file; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no test pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion and §5.4.5.3 Seek position; Random success-path extension only, not complete Seek or language-protocol coverage.
- Test commit: `71adc64c7865b825b277258b493b6d05ddf75692`.
- CI: push run #25928 (`50518404415`) is queued; Go 1.23 and Windows native Automation jobs both have `steps: null`, so execution has not started and no pass/failure is inferred.

## 2026-12-20 — Seek numeric-String coercion success path

- [x] Add source-level Binary Seek coverage for numeric String position `"3"`.
- [x] Assert CLng-compatible coercion succeeds and moves the stream to zero-based byte offset 2.
- [x] Assert Seek does not change the file length.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused/full/race/vet/formatting and Windows Native Automation; no validation pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion and §5.4.5.3 Seek position; success-path coverage only.

## 2026-12-20 — Seek Boolean-to-Long coercion boundaries

- [x] Add source-level Binary Seek coverage for both False and True position operands.
- [x] Assert VBA Long coercion leads to the positive-position range error (VBA error 5).
- [x] Assert rejected operands preserve cursor, LOF, Loc, and prior incomplete-Get EOF state.
- [x] Keep the cases in the existing `internal/interpreter/get_put_file_test.go` file.
- [ ] Execute focused/full/race/vet/formatting and Windows Native Automation; no pass is claimed until runners complete.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion and §5.4.5.3 Seek position validation; targeted matrix only.

## 2026-12-20 — Seek Variant-to-Long coercion failure boundaries

- [x] Add source-level Binary and Random Seek coverage for Null, Error Variant (`CVErr(13)`), and Empty position operands.
- [x] Assert the expected VBA error numbers: Null 94, Error Variant 13, and Empty-to-zero range failure 5.
- [x] Assert rejected operands preserve stream cursor, file length, Loc, and the prior incomplete-Get EOF state.
- [x] Keep all cases in `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Execute focused/full/race/vet/formatting and Windows Native Automation; no CI pass is claimed until an Actions runner completes.
- Protocol mapping: MS-VBAL §5.5.1.2 Variant Let-coercion (Null, Error, Empty) and §5.4.5.3 Seek position operand; this is a targeted coercion/error-side-effect matrix, not complete Seek or language-protocol coverage.
- Test commit: `648af1ebd02e6bcb1cfab160e093e09a145400ea`.

## 2026-12-20 — Seek logical-position overflow boundary

- [x] Add a provider double that reports the largest signed stream offset for a current-position query.
- [x] Cover Binary byte-position and Random record-position conversion to VBA's 1-based logical position.
- [x] Assert both paths return `runtime.ErrOverflow` rather than wrapping the logical position.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused/full/race/vet/formatting and Windows Native Automation; Actions execution remains queued and no test pass is claimed.
- Protocol scope: host stream offset to VBA logical-position overflow boundary; not a claim of complete Seek or language-protocol coverage.
- Test commit: `32c961f71a68b9d57a1b6d5372bf524f4bd02c93`.

## 2026-12-20 — Current-position Seek boundaries

- [x] Add table-driven coverage for Binary `Seek #n` without a position at the beginning, interior, EOF, and beyond EOF.
- [x] Add Random current-position coverage at record starts, interior bytes, final bytes, EOF, and beyond EOF.
- [x] Verify Random reports the containing 1-based record (integer division by record length plus one), including exact record boundaries.
- [x] Verify querying the logical position does not move the stream cursor or extend/modify the file.
- [x] Keep all cases in `internal/interpreter/get_put_file_test.go`.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; Actions runner execution has not yet been observed.
- Protocol scope: current logical position reporting for Binary byte offsets and Random record offsets; does not establish full language-protocol coverage.
- Test commit: `e9e02bc17874e12b7f89a841075b500071a4daf7`.

## 2026-12-20 — Random Seek position-query and cursor-restore failures

- [x] Mirror Binary-mode initial `Seek(0, io.SeekCurrent)` query failure coverage for Random record positioning.
- [x] Verify the requested record extent is retained when extension succeeds before the initial-position query fails.
- [x] Mirror the provider-moves-then-errors plus restoration-failure scenario for Random Seek.
- [x] Verify both underlying errors remain discoverable with `errors.Is`.
- [x] Verify Random `Loc` and incomplete-Get `EOF` are preserved, and retry reaches the requested record offset.
- [x] Keep the tests in `internal/interpreter/get_put_file_test.go`; no extra test file or runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; Actions runner execution has not yet been observed.
- Protocol scope: Random record Seek's stream-query and cursor-recovery failure behavior; does not claim full §5.4.5.3 or language protocol coverage.
- Test commit: `8599774787de3be368809a31b786c74140b6c74d`.

## 2026-12-20 — Binary Seek position-query and cursor-restore failures

- [x] Inject a failure in the initial `Seek(0, io.SeekCurrent)` query and verify no positioning side effect occurs.
- [x] Verify a completed writable-file extension remains present when the subsequent original-position query fails.
- [x] Inject a target Seek that moves the provider cursor and returns an error, followed by a separate restoration failure.
- [x] Verify the returned error preserves both the original positioning error and the cursor-restoration error via error unwrapping.
- [x] Verify `Loc` and incomplete-Get `EOF` remain unchanged and that a later retry can reach the target position.
- [x] Keep both regressions and provider doubles in `internal/interpreter/get_put_file_test.go`; no additional test file and no runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; Actions runners are still queued without execution.
- Protocol scope: Binary Seek initial-position query failure and failed recovery error composition; not a guarantee of cursor integrity when a provider refuses restoration, nor complete language-protocol coverage.
- Test commit: `e56c2adae2bf7c572cc3a1c4d8c4cb862a981438`.

## 2026-12-20 — Seek recovery when provider moves before returning an error

- [x] Add a provider double that actually moves the backing cursor to the requested absolute offset and then returns an injected error once.
- [x] Cover both Binary byte-position Seek and Random record-position Seek.
- [x] Verify Binary/Random file extension remains in place after the positioning failure.
- [x] Verify the helper restores and validates the original stream cursor despite the provider's partial side effect.
- [x] Verify `Loc` and incomplete-Get `EOF` remain unchanged, and retry reaches the requested position.
- [x] Keep the provider double and regressions in `internal/interpreter/get_put_file_test.go`; no additional test file and no runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; recent Actions runs are queued without runner execution.
- Protocol scope: failure recovery when a stream provider mutates its cursor before returning a Seek error; not a claim that every provider failure mode or the complete language protocol is covered.
- Test commit: `f0b323e431d46925347767d7ba852ca72aa7a587`.

## 2026-12-20 — Binary Seek positioning failure after extension

- [x] Inject a one-shot failure in the Binary Seek positioning operation after writable-file extension succeeds.
- [x] Verify the extended file length and zero-filled extent remain after positioning failure; extension is intentionally not rolled back.
- [x] Verify the failed positioning operation leaves the prior stream cursor, `Loc`, and incomplete-Get `EOF` state unchanged.
- [x] Retry the same Binary Seek and verify the requested 1-based byte position is reached without another extension.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`; no new test file and no runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; Actions runners have remained queued without execution.
- Protocol scope: Binary Seek post-extension positioning failure and retry semantics; does not establish provider cursor rollback for providers that partially move before returning an error, nor complete language-protocol coverage.
- Test commit: `f24db1e3a0bc825d090323df8c815fe8b14be275`.

## 2026-12-20 — Binary Seek extension failure and retry

- [x] Inject a provider-side truncate failure during an explicit Binary Seek beyond EOF.
- [x] Assert the failed extension leaves file bytes/length and stream cursor unchanged.
- [x] Assert failed and successful Seek preserve the previous Binary `Loc` and incomplete-Get `EOF` state.
- [x] Retry the same Seek after the one-shot provider failure and verify extension to the requested byte position.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`; no additional test file and no runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; GitHub Actions runners are queued without execution.
- Protocol scope: Binary Seek failure atomicity at the extension stage and retry behavior; does not cover all provider seek/resize failure combinations or complete language-protocol coverage.
- Test commit: `908249f9d36015df828bc9e742cdad327123b9d6`.

## 2026-12-20 — Binary Seek file extension and state preservation

- [x] Verify Binary Seek to a later byte extends writable files to the requested 1-based byte position.
- [x] Cover both Binary Read Write and Write access.
- [x] Assert the resulting `LOF` and zero-based stream cursor.
- [x] Assert Seek does not overwrite the last completed `Loc` value or clear the previous incomplete-Get EOF state.
- [x] Verify Binary Read-only Seek moves the cursor without extending the physical file and preserves `Loc`/EOF state.
- [x] Keep both regressions in the existing `internal/interpreter/get_put_file_test.go`; no new test file and no runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; GitHub Actions runners are queued without execution.
- Protocol scope: MS-VBAL §5.4.5.3 Binary Seek file-size behavior and Binary EOF/Loc state boundaries; not a claim of complete file-I/O or language-protocol coverage.
- Test commit: `38a38875ec6370b1d492bca505cad3429f969586`.

## 2026-12-20 — Random Seek file extension and access-mode boundary

- [x] Verify Random Seek to a later record extends a writable file to the selected record's full byte extent.
- [x] Cover both Random Read Write and Write access.
- [x] Assert the resulting `LOF`, 1-based `Loc`, and zero-based underlying stream cursor.
- [x] Verify Random Read-only Seek changes the cursor but does not extend the physical file.
- [x] Keep the regression cases in the existing `internal/interpreter/get_put_file_test.go`; no new test file and no runtime change.
- [ ] Focused/full/race/vet/formatting and Windows Native Automation remain pending; recent GitHub Actions runs are still queued without runner execution.
- Protocol scope: MS-VBAL §5.4.5.3 Random Seek file-size semantics and read-only access boundary; not a claim of complete file-I/O or language-protocol coverage.
- Test commit: `72a50b014fad607b80bbdb58ccc956a9ac188642`.

## 2026-12-20 — Random Seek rejects invalid Long positions without side effects

- [x] Cover a fractional position that rounds to zero under Variant-to-Long coercion.
- [x] Cover a position above the positive signed VBA Long range.
- [x] Assert rejected Random Seek preserves the underlying stream cursor, file length (`LOF`), and `Loc`.
- [x] Keep both cases in the existing `internal/interpreter/get_put_file_test.go`; no additional test file and no runtime change.
- [ ] Focused/full/race/vet and Windows Native Automation execution remain pending; GitHub Actions runners have been queued without starting.
- Protocol scope: Random `Seek` position conversion and rejection side effects; not a claim of complete Seek or language-protocol coverage.
- Test commits: `7335cdfa74a369154fdeb64ff657d10b030bf8d9`, `9868b7ae5359bf0a1c76a5c23f368010dd6a0f48`.

## 2026-12-20 — Random Put retry, Seek, then implicit Get

- [x] Extend the existing Random partial-provider-error Put recovery scenario through a later source-level Random `Seek`.
- [x] After the Seek, execute an omitted-record source-level `Get` and verify it reads the Seek-selected record rather than stale retry state.
- [x] Assert the decoded destination, Random `Loc`, and underlying byte cursor after the implicit Get.
- [x] Execute a second omitted-record Get and verify sequential advancement to the following record.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go`; no additional test file and no runtime change.
- [ ] Execute the focused test, full `go test ./...`, race, vet, formatting, and Windows native Automation; the Actions runners remain queued and no pass is claimed.
- Protocol scope: cross-operation state regression around MS-VBAL Random `Seek` and omitted-record `Get`; this is not evidence of complete file-I/O or language-protocol coverage.
- Test commits: `904eceaec9ea8a03a0988adb8ee9aafc1a8f7745`, `b08a190eb65e5292a63932857cefb56985bd6ca5`.

## 2026-12-20 — Random Put Seek after implicit retry

- [x] Extend partial-provider-error implicit Put recovery through a later Random `Seek`.
- [x] Verify the next omitted-record Put follows the new Seek target instead of stale retry state.
- [x] Assert complete record bytes, Loc, and stream cursor across the gap.
- [ ] Focused/full/race/vet and Windows Automation execution remain pending queued Actions runners.
- Status: cross-operation regression coverage committed; runtime verification pending.

## 2026-12-20 — Random implicit Put after partial provider failure

- [x] Cover a partial explicit Random Put followed by source-level omitted-record Put.
- [x] Verify the incomplete record is retried rather than skipped, then the next implicit Put advances to the following record.
- [x] Assert serialized bytes, Loc, and underlying stream cursor.
- [ ] Focused/full/race/vet and Windows Automation execution remain pending queued Actions runners.
- Status: regression test committed; runtime verification pending.

## 2026-12-20 — Seek supersedes Random Get retry position

- [x] Extend the partial non-EOF provider-error recovery scenario through a subsequent source-level `Seek`.
- [x] Verify an omitted-record Get after Seek reads the newly selected record, not a stale retry record.
- [x] Assert the destination, Loc, and underlying cursor reflect the Seek-selected record.
- [ ] Focused/full/race/vet and Windows Automation execution remain pending queued Actions runners.
- Status: cross-operation regression coverage committed; runtime verification pending.

## 2026-12-20 — Random implicit Get after non-EOF provider failure

- [x] Exercise a source-level explicit Random Get that fails after consuming a partial record with a non-EOF provider error.
- [x] Restore the provider and execute an omitted-record `Get #fileNumber,, variable` statement.
- [x] Assert the implicit Get retries the incomplete record rather than skipping to the next record.
- [x] Assert destination value, Loc, EOF, and underlying stream cursor after the successful retry.
- [ ] Focused tests and full CI execution remain pending because Actions runners are queued.
- Status: source-level regression coverage committed; runtime verification pending.

## 2026-12-20 — Recovery after partial Get provider error

- [x] Extend Binary/Random partial non-EOF provider-error coverage with a successful retry.
- [x] Assert Binary resumes from the actual consumed byte cursor and advances Loc after completion.
- [x] Assert Random retries the same incomplete record and advances Loc only after completion.
- [x] Assert a successful retry clears the previous Get EOF/error state.
- [ ] Focused tests, full suite, race, vet, and Windows native Automation remain pending Actions runner availability.
- Status: regression coverage committed; CI execution pending.

## 2026-12-20 — Partial Binary/Random Get with non-EOF provider error

- [x] Exercise the legal `Read` result combination `(n > 0, err != nil)` with a non-EOF sentinel error.
- [x] Verify Binary Get returns the consumed prefix and advances Loc to the actual byte position.
- [x] Verify Random Get returns the consumed prefix but keeps Loc at the last completed record.
- [x] Verify non-EOF provider errors do not set EOF and the underlying stream cursor reflects consumed bytes.
- [ ] Execute focused tests, full suite, race, vet, and Windows native Automation when CI runners become available.
- Status: regression coverage committed; execution pending.

## 2026-12-20 — Partial Binary/Random Get followed by zero-progress reads

- [x] Add a provider that returns two valid bytes once, then repeatedly returns `(0, nil)`.
- [x] Cover both Binary Get and Random record Get in the existing `internal/interpreter/get_put_file_test.go`.
- [x] Assert the partial bytes and `io.ErrNoProgress` are both preserved after the bounded retry loop.
- [x] Assert Binary Loc advances to the actual consumed byte position while Random Loc remains the last completed record.
- [x] Assert EOF remains false and the provider cursor reflects the two consumed bytes.
- [ ] Execute focused tests and full CI suite; execution remains blocked by queued GitHub runners.
- Status: regression committed; runtime verification pending.

## 2026-12-20 — Binary/Random Get zero-progress provider reads

- [x] Add a zero-progress provider that repeatedly returns `(0, nil)` and counts calls.
- [x] Exercise the shared Binary and Random Get paths using the existing `internal/interpreter/get_put_file_test.go` file.
- [x] Assert reads stop at the adapter's 100-iteration no-progress limit and return `io.ErrNoProgress` with no partial value.
- [x] Assert Loc remains the last completed Get position and EOF remains false; provider no-progress is not physical EOF.
- [ ] Execute focused tests, full suite, race, vet, and Windows native Automation when CI runners provide actionable execution.
- Protocol boundary: Go `io.Reader` no-progress contract at the host stream adapter; MS-VBAL EOF remains distinct from provider failure.
- Status: regression coverage committed; execution remains unverified.

## 2026-12-20 — Binary/Random Get invalid provider read counts

- [x] Add a fault-injection reader returning impossible counts (negative and greater than the supplied buffer) while deliberately mutating its buffer.
- [x] Cover both Binary and Random Get in the existing `internal/interpreter/get_put_file_test.go` module test file.
- [x] Assert malformed counts return an error and no partial value; provider scratch-buffer mutations do not escape into the caller-visible result.
- [x] Assert Loc retains the last successfully completed Get position and EOF is not misreported as physical EOF.
- [ ] Execute focused tests, `go test ./...`, race, vet, formatting, and Windows native Automation when CI runners become available.
- Protocol boundary: Go `io.Reader` provider contract and MS-VBAL Binary/Random Get atomic value completion; malformed provider counts are host-adapter failures, not VBA EOF.
- Status: regression coverage committed; execution remains unverified.

## 2026-12-20 — Random Open Len scientific-notation midpoint coercion

- [x] Extend the existing `internal/interpreter/builtin_file_io_test.go` Open Random Len source matrix with scientific-notation numeric literals and numeric Strings at both Integer midpoints (1.5E0 and 2.5E0).
- [x] Assert VBA Integer Let-coercion uses midpoint-to-even rounding for both expression types (2 and 2 respectively), alongside existing Date serial and integral exponent cases.
- [x] Keep coverage in the existing file-I/O test file; no new test file.
- [ ] Execute focused Open Len tests, full Go suite, race, vet, and Windows native Automation; current Actions jobs are queued, so no pass is claimed.
- [ ] Continue remaining Open Len locale-sensitive string and conversion/error-precedence cases, then broaden the audit to other MS-VBAL file statement requirements.
- Protocol mapping: MS-VBAL §5.5.1.2 numeric Let-coercion and §5.4.5.1 Open Len.
- Status: regression cases committed; execution and reference-runtime verification pending.

## 2026-12-20 — Random Open Len rollback

- [x] Exercise source-level `Open ... For Random ... Len = 32768` failure.
- [x] Assert the provider-created stream is closed after the post-Open Len validation fails.
- [x] Assert the file number is unregistered and reusable by a subsequent valid Input Open.
- [ ] Cover Random Len coercion/error precedence and provider-independent source evaluation requirements against MS-VBAL.
- [ ] Continue CI monitoring and run focused/full/race/vet when runners are available.
- Test commit: `be22a4d6fd04c8202f88af2288a4038a1febf0ce`.
- Scope: covers invalid upper-bound Random Len rollback; other conversion and provider failure paths remain separate coverage items.

## 2026-12-20 — Append Open failure recovery

- [x] Verify an Append Open initialization failure does not leave its file number registered.
- [x] Verify the same file number can be reused by a subsequent valid Input Open.
- [ ] Expand source-level Open statement coverage for Len setup failures and confirm whether VBA semantics require rollback or preserve the opened file.
- [ ] Continue auditing Random record-length initialization and provider error cleanup.
- [ ] Validate focused/full/race/vet and CI once runners execute.
- Test commit: `47743831da178047d0ebe574581217c1079ddc19`.
- Scope: covers Append SeekEnd initialization failure and file-number reuse; does not assert every Open failure category.

## 2026-12-20 — Open mode/access/lock validation side effects

- [x] Cover out-of-range mode and lock enum values.
- [x] Cover invalid Input, Output, and Append access combinations.
- [x] Assert all invalid option combinations return `ErrBadFileMode` before provider `OpenFile` is called and before a handle is registered.
- [ ] Extend this direct API coverage to source-level VBA Open expression evaluation and error precedence; keep specification requirements distinct from runtime API validation order.
- [ ] Run focused/full/race/vet and Windows Automation CI when runners execute.
- Test commit: `6187248c31d885b868d89db66e9a5dcf213c1cb9`.
- Scope: validates the direct interpreter API's side-effect boundary, not the complete VBA Open statement grammar or precedence.

## 2026-12-20 — Duplicate Open file-number side-effect ordering

- [x] Verify an occupied VBA file number rejects a second Open with `ErrFileAlreadyOpen`.
- [x] Assert the second path never reaches the provider (no stream creation).
- [x] Assert the original handle and stream remain intact and can still be closed.
- [ ] Add source-level Open statement error-precedence cases after mapping the parser/executor's evaluation sequence; do not infer precedence from the direct API contract.
- [ ] Execute focused/full/race/vet and Windows Automation CI when runners execute; recent Actions runs remain queued.
- Test commit: `d604e07ab4fc27ab254065f00224c107ec76b60e`.
- Scope: protects duplicate-handle resource safety; this is not a claim that all Open statement argument precedence is specified or covered.

## 2026-12-20 — Sequential Open Len numeric coercion

- [x] Extend midpoint-to-even Integer Let-coercion cases (1.5, 2.5, 3.5) to Input, Output, and Append.
- [x] Cover numeric-string conversion to Integer in all three sequential modes.
- [x] Cover nonnumeric-string Type mismatch (13) and midpoint-induced Integer overflow (6) in all three modes.
- [x] Assert invalid Len conversion fails before provider stream creation and file-number registration.
- [ ] Execute focused/full/race/vet and Windows Automation CI after runners leave queued state.
- Test commit: `23bd2521a82ff2e071043ba7d212476e35a1d876`.
- Coverage note: Random already has dedicated numeric coercion tests; this closes the corresponding sequential-mode matrix. Binary remains intentionally excluded because its Len clause is ignored.
  
## 2026-12-20 — Open Len Error Variant and Empty coercion

- [x] Add Error Variant source cases via `CVErr(13)` for Input, Output, Append, and Random.
- [x] Assert Error-to-Integer Let-coercion raises VBA error 13 (Type mismatch), before range validation or file creation.
- [x] Add Empty source cases for the same four modes; assert Empty coerces to numeric zero and then fails Len's 1..32767 range with VBA error 5.
- [x] Assert neither source case opens a provider stream or registers the file number.
- [ ] Execute focused tests, full suite, race, vet, formatting, and Windows native Automation when Actions runners execute; latest observed runs remain queued.
- Protocol mapping: MS-VBAL §5.5.1.2.9 Error Let-coercion; §5.5.1.2.11 Empty Let-coercion; §5.4.5.1 Open Len range.
- Test commit: `120eec65b7bd4625937e9171729de1404d0ad947`.
- Coverage note: adds two Variant value types across all Len-applicable modes; does not claim complete Open expression coercion or overall VBA protocol coverage.

## 2026-12-20 — Open Len Null Let-coercion

- [x] Add Null Len source-expression coverage for Input, Output, Append, and Random in the consolidated file-I/O test file.
- [x] Assert MS-VBAL Null-to-Integer Let-coercion raises runtime error 94 (Invalid use of Null), not the subsequent Len range error.
- [x] Assert all four modes fail before provider stream creation and file-number registration.
- [ ] Run focused tests, full suite, race, vet, formatting, and Windows native Automation when Actions runners execute; latest observed runs remain queued.
- Protocol mapping: MS-VBAL §5.4.5.1 requires Len to evaluate to an Integer-coercible value in 1..32767; §5.5.1.2.10 specifies Null Let-coercion to a non-Variant/non-array target raises error 94.
- Test commit: `f8545e4f63d98b21d362496030c97aaace4f5b69`.
- Scope note: Binary-mode Len is ignored by the Open statement protocol and is intentionally excluded from this rejection matrix. This is not a claim of complete Len operand or protocol coverage.

## 2026-12-20 — Open Len Boolean coercion across sequential write modes

- [x] Extend the consolidated file-I/O test module with Output and Append cases for `Len = True` and `Len = False`.
- [x] Assert the same Boolean numeric Let-coercion/range semantics and VBA error 5 as Input and Random.
- [x] Assert range rejection occurs before provider stream creation and file-number registration for both write modes.
- [ ] Run focused tests, full suite, race, vet, formatting, and Windows native Automation when a runner executes; recent Actions runs remain queued.
- Protocol mapping: MS-VBAL §5.5.1.2.1 and §5.4.5.1.
- Test commit: `c93936064823ab42d52bcb648b88444ceb1b157f`.
- Coverage note: this completes the Boolean Len source-expression matrix across Random, Input, Output, and Append; it does not complete all Len operand types or prove 100% language protocol conformance.

## 2026-12-20 — Sequential Open Len Boolean source coercion

- [x] Extend the existing `internal/interpreter/builtin_file_io_test.go` module test file with Input-mode `Len = True` and `Len = False` source cases.
- [x] Assert Boolean numeric Let-coercion precedes the sequential Len 1..32767 range check: True becomes -1 and False becomes 0; both map to VBA error 5.
- [x] Assert invalid values fail before opening a provider stream or registering the file number.
- [ ] Execute focused file-I/O tests, full Go suite, race, vet, formatting, and Windows native Automation when Actions supplies completed runner logs.
- Protocol mapping: MS-VBAL §5.5.1.2.1 numeric Let-coercion and §5.4.5.1 Open Len.
- Test commit: `a45dd2ea66bcb10591fe43957026ba6056f68892`.
- This closes the Boolean source-expression test matrix for both Random and sequential Open Len paths; it does not claim the complete Open Len type matrix or overall protocol conformance.

## 2026-12-20 — Open Len Boolean source coercion

- [x] Extend the existing `internal/interpreter/builtin_file_io_test.go` module test file with `True` and `False` Open Random Len expressions.
- [x] Assert VBA Boolean numeric coercion (`True` to -1, `False` to 0) occurs before the required 1..32767 range check and maps to error 5.
- [x] Assert both invalid values fail before the provider opens or registers a stream.
- [ ] Execute the focused file-I/O tests, full Go suite, race, vet, formatting, and Windows native Automation when Actions provides executable job logs.
- Protocol basis: MS-VBAL §5.5.1.2.1 numeric Let-coercion and §5.4.5.1 Open Len Integer range.
- Test commit: `e4961521186cc8d499520c696508f00a8b0e5b56`.
- This is implemented test coverage, not a passing execution claim.

## 2026-12-19 — Seek beyond EOF extension timing

- [x] Audited both byte-position `SeekFileNumber` and record-position `SeekFileRecord`; both call `extendVBAFileForSeek` during positioning.
- [x] Resolved the suspected spec conflict: MS-VBAL §5.4.5.3 explicitly requires the file size to be extended to the new position when Seek moves beyond the current size, except when access is Read. For Random mode the comparison/target is measured in records; otherwise it is measured in bytes.
- [x] Confirmed the current implementation's immediate-resize behavior matches that normative rule; the Microsoft VBA help wording about a subsequent write does not override the more explicit protocol runtime semantics.
- [x] Confirmed the implementation skips extension for Read access and uses the provider resizer for writable streams.
- [ ] Capture reference VBA behavior for Binary and Random Seek beyond EOF, including `LOF`, `EOF`, and subsequent implicit Put/Get; retain as runtime-compatibility validation rather than a reason to defer the normative extension.
- [ ] Verify provider-resize failure behavior and Random record-to-byte alignment with focused tests and executable CI evidence.
- No production behavior change is warranted by this audit. Do not change Seek to deferred extension absent contradictory reference-runtime evidence.
- References: [MS-VBAL File Statements](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf), [Microsoft VBA Seek Statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/seek-statement).

## 2026-12-19 — Random Put short-record remainder semantics

- [x] Compared MS-VBAL §5.4.5.11 with the Microsoft VBA Put statement reference for Random-mode short records.
- [x] Corrected implementation comments: MS-VBAL says bytes after a short payload and before the record boundary are undefined; it does not mandate preserving existing file contents.
- [x] Kept the existing implementation behavior: write the serialized prefix, preserve already-existing trailing bytes, and let the stream provider determine bytes created by extending beyond EOF. This is an implementation choice, not a protocol guarantee.
- [x] Confirmed existing tests already cover preserving record remainder across file boundaries, extension to record boundary, next-record positioning, and oversized-record error handling; no extra test file or redundant test was added.
- [ ] Compare reference VBA runtime behavior for short records over pre-populated files and writes extending beyond EOF; document observed behavior separately from normative guarantees.
- [ ] Revisit whether file-buffer semantics require any additional state beyond the current stream-preserving implementation.
- Normative reference: [MS-VBAL §5.4.5.11 Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca). User-facing behavior reference: [Microsoft VBA Put Statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement).

## 2026-12-19 — Fixed String sequential DBCS decoding contract

- [x] Audited the current codec boundary: `VBAFileTextCodec.Decode([]byte) (string, error)` decodes a complete byte slice but cannot report how many encoded bytes represent a requested number of VBA characters.
- [x] Confirmed that a Random String descriptor supplies a byte-bounded slice in the current implementation, while a fixed-length UDT String has no per-field length prefix. These are different framing problems and must not share an assumed byte-count rule.
- [x] Confirmed MS-VBAL §3.1 leaves external character-set mapping implementation-defined; the file-statement rules specify ANSI storage but do not establish a universal DBCS byte framing rule for adjacent fixed-length fields.
- [ ] Specify an optional character-counted prefix-decoding contract (decode N VBA UTF-16 code units and report bytes consumed), including malformed lead/trail byte behavior and supplementary Unicode handling.
- [ ] Define how variable encoded byte widths propagate through UDT field offsets, nested UDTs, fixed arrays, and Random record length without confusing serialized `Len` with in-memory `LenB`.
- [ ] Validate the contract with real VBA-compatible runtime byte captures for SBCS and DBCS code pages before enabling multibyte fixed String serialization.
- [ ] Add focused tests to existing `vba_udt_layout_test.go` and `vba_binary_codec_test.go`; do not create per-case test files.
- No production behavior changed in this audit: the existing SBCS fixed-width guard remains until framing semantics are evidenced.
- Normative references: [MS-VBAL Character Encodings](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/6fb0e924-7189-4ce6-a0ea-49bac1c25832), [Len / LenB](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/a4d9985a-e2cb-489c-a20a-5da09d77a59e), [File Statements](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf), [Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca).

## 2026-12-19 — UDT fixed String character-width versus wire-byte-width

- [x] Cross-checked the fixed-length String declaration limit (1..65,526 characters) against MS-VBAL §5.2.3.1.4 and §2.1 Data Values and Value Types.
- [x] Confirmed the protocol distinction: `Len` for a UDT is its serialized file size, while `LenB` can differ for DBCS and reports in-memory UDT size including implementation padding. This rules out treating the declared fixed-String character width as universally identical to ANSI wire-byte width.
- [x] Kept the existing one-byte-per-UTF-16-unit implementation boundary explicit and covered by the focused regression; no unsupported DBCS wire format was invented.
- [ ] Design a variable-width UDT codec path that can calculate per-field encoded byte lengths while preserving declared character counts and declaration order.
- [ ] Add a decoder contract that can consume exactly N encoded characters from a multibyte stream; the current `VBAFileTextCodec.Decode([]byte) (string,error)` does not report consumed bytes and cannot safely delimit adjacent fields.
- [ ] Validate fixed String members, fixed String arrays, nested UDTs, Random records, and Binary streams against a real VBA-compatible runtime under both SBCS and DBCS code pages.
- [ ] Reconcile Random record length and `Len(UDT)` with runtime-computed serialized byte size; retain `LenB` as in-memory size rather than file record size.
- Normative references: [MS-VBAL Variable Type Declarations](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d27d3dae-ac46-4113-8927-c7f60d844dbf), [Data Values and Value Types](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2), [Len / LenB](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/a4d9985a-e2cb-489c-a20a-5da09d77a59e), [Character Encodings](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/6fb0e924-7189-4ce6-a0ea-49bac1c25832).
- This is a conformance-gap finding, not a claim that DBCS fixed UDT strings are implemented.

## 2026-12-19 — UDT fixed-length String DBCS boundary

- [x] Audited UDT fixed-length String encode/decode: declaration width is counted in UTF-16 code units, while the current wire codec also requires exactly one ANSI byte per code unit.
- [x] Added a regression test to the existing `vba_udt_layout_test.go` module test file, proving the current DBCS rejection boundary without creating another test file.
- [x] Qualified codec comments so the SBCS restriction is not mistaken for a proven MS-VBAL rule.
- [ ] Determine from reference VBA byte captures whether fixed-length UDT String members and fixed String array elements can use DBCS encodings, and whether width is applied before or after encoding.
- [ ] If DBCS is supported by the reference runtime, revise fixed-width framing and add round-trip, truncation, malformed-sequence, and nested-UDT coverage.
- Normative context: MS-VBAL defines fixed-length String as a character-counted value and Put stores fixed Strings in ANSI form without a length prefix; the cited table does not fully specify DBCS byte-width mapping. [MS-VBAL Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca), [Data Values and Value Types](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2).
- Commits: implementation comments `de9ad7571d58329ca4d542fd0ac9da6ccda07e91`; focused regression `a8c92b6d11e35f7d3d4da80572868882c772f476`.

## 2026-12-19 — Random String length-unit conformance audit

- [x] Qualify implementation comments: interpreting the Random String descriptor as encoded payload bytes is the current implementation behavior, not a fully verified MS-VBAL rule for multibyte host encodings.
- [ ] Cross-check the descriptor unit against a VBA-compatible runtime using SBCS and DBCS strings with equal character counts but different encoded byte counts.
- [ ] Separate the MS-VBAL variable String character-count implementation limit (the String type uses 16-bit Unicode code points; §3.1 recommends no more than 2^16-10 characters) from the two-byte Random on-disk descriptor and host ANSI payload length.
- [ ] Confirm behavior when a DBCS payload exceeds the representable ordinary 16-bit descriptor range; do not infer a follow-on extended-length field from the `FF FF` marker.
- Normative references: [MS-VBAL §3.1 Character Encodings](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/6fb0e924-7189-4ce6-a0ea-49bac1c25832), [§5.4.5.11 Put Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca), [§3.1 Data Values and Value Types](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/c86480b2-aef2-4488-b177-f55e13cc51f2).
- Documentation-only implementation comment commit: `2df54319aba457227733394e471d17b866fdf19c`.

## 2026-12-19 — Random String reserved-length marker clarification

- [x] Align decoder diagnostics with MS-VBAL wording: `0xFFFF` is the special marker specified when a Random String value exceeds 64 KiB, not an implemented or specified generic extended-length header.
- [x] Clarify boundary-test comments so they do not imply an undocumented follow-on length field.
- [ ] Implement handling only after a VBA-compatible reference-runtime capture establishes the complete byte layout and length unit; the current decoder rejects the marker explicitly.
- [ ] Validate whether the threshold is based on ANSI payload bytes or VBA String character count, especially for DBCS host encodings.
- Normative source: MS-VBAL §5.4.5.11 says the first two bytes are the String length and are `FF FF` when the value is more than 64 KiB; it does not specify a subsequent extended-length field. https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca
- Implementation commit: `a746fd8190bd3fb43683806cd8978d174c9a88c2`; test commit: `2b9a1817dbccf3d8e286067e0c438ccdd44e2e21`.

## 2026-12-19 — Random String DBCS malformed-input boundaries

- [x] Add regression coverage for a truncated two-byte Random String descriptor, a descriptor whose DBCS payload is truncated, and an invalid DBCS byte sequence.
- [x] Keep these cases beside the existing Random String DBCS round-trip in `internal/interpreter/vba_binary_codec_test.go`; no new test file.
- [ ] Run focused/full Go tests, race, vet, formatting, and Windows native Automation when Actions workers execute.
- [ ] Resolve the MS-VBAL `FFFF` Random String length marker for strings exceeding 64 KiB. The specification states that the first two bytes are `FF FF` for values above 64 KiB, but does not define a subsequent extended-length field in the Put table. Do not invent a 32-bit extension; obtain a reference-runtime byte capture or additional normative clarification before implementation.
- Protocol evidence: MS-VBAL §5.4.5.11, https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca (String row: Random mode length prefix; `FF FF` marker above 64 KiB).
- Test commit: `43aad58a`.

## 2026-12-19 — Random String DBCS serialization

- [x] Remove the one-byte-per-character restriction for Random-mode variable-length String serialization. The two-byte descriptor records the encoded payload byte length, so host codecs may emit multibyte sequences.
- [x] Decode Random String payloads by the descriptor byte count and validate that the codec returns valid UTF-8; do not incorrectly require decoded Unicode character count to equal encoded byte count.
- [x] Preserve Binary-mode fixed-width behavior: without a byte-length descriptor, continue requiring one encoded byte per VBA character until the Binary Get width contract is separately specified and tested.
- [x] Add a DBCS test codec and byte-exact Random String round-trip regression in the existing `internal/interpreter/vba_binary_codec_test.go`; no new test file.
- [x] Clarify `VBAFileTextCodec` documentation: custom host codecs may be single-byte or multibyte; built-in Windows 125x adapters remain explicit single-byte implementations.
- [ ] Execute focused binary-codec tests, full Go tests, race, vet, formatting, and Windows native Automation. No passing result is claimed until Actions provides executable logs.
- Fix commits: `63236e19`, `5c39ef7a`, `3363176b`, `8e61d73e`, `2b5718af`.
- Protocol mapping: MS-VBAL §5.4.5.11 Put Statement specifies a two-byte Random String length descriptor and ANSI String payload. The external character encoding is host-defined (§5.4.5). This increment interprets the descriptor as encoded payload bytes; retain reference-runtime verification as an open validation item.

## 2026-12-19 — Numeric statement-label fixture correction

- [x] Correct the consolidated procedure-parser numeric-label boundary fixture in `internal/parser/parser_test.go`: use actual newline characters between the procedure declaration, numeric label, and terminator. The previous escaped-backslash form fed one physical source line to the lexer and did not exercise the intended procedure-label parser path.
- [x] Preserve the existing table-driven boundary matrix (zero, leading-zero zero, signed-32-bit maximum, leading-zero maximum, first out-of-range value, uint32 overflow, and very large decimal overflow) in the same parser test file.
- [ ] Execute the focused parser boundary test, full Go suite, race, vet, formatting, and Windows native Automation against the fix; no passing result is claimed until runner output is available.
- Fix commit: `bf290d0d5bf41fa6b74e8c4de3744543f2ade88b`.
- CI baseline: prior push run #25631 (`50504315520`) for `05fcb6de` was queued for both Linux Go 1.23 and Windows native Automation, with no steps/logs. The fix commit had no push run at the time of inspection.
- Protocol scope: repairs a parser test-fixture defect; it does not add or claim a new VBA language feature.

## 2026-12-19 — Follow-up fixes from CI #25507

- [x] Fix `context.go` stateful GoTo target scope: keep the stateful target available to the Do/While/With transfer branch.
- [x] Define the missing `ErrForLoopNotInitialized` interpreter error used by GoTo/Resume entry into an uninitialized For loop.
- [x] Recognize `#` as a file-number marker after `Width` and `Reset`, avoiding false unterminated-date diagnostics for these statements.
- [x] Tighten `canSharePropertyName`: only distinct Property Get/Let/Set accessors may share a name; ordinary procedures and non-property declarations now conflict.
- [x] Correct the numeric statement-label diagnostic mismatch: numeric statement labels now emit the established PAR252 code consistently in statement-list and procedure parsing; consolidated parser tests assert PAR252.
- [x] Extend the consolidated procedure-parser numeric-label boundary table: zero/leading-zero zero, signed-32-bit maximum/leading-zero maximum, first out-of-range value, uint32 overflow, and very large decimal overflow; all assert the PAR252 contract.
- [ ] Re-run focused parser tests and full CI for the boundary matrix; source was committed but Actions has not yet returned a run for the test commit. Latest confirmed run #25628 remained queued (both Linux test and Windows native Automation jobs).
- [ ] Run consolidated parser/lexer/semantic/interpreter tests and full CI; latest confirmed run #25628 (Test and Windows native Automation jobs) was queued at the latest check; no pass claimed.
- [ ] Investigate Windows native Automation and unsafe.Pointer vet findings after the Linux compile/test gate is green.
- Fix commits: `93e4c4d2`, `1cf5fb21`, `81223a33`.
- CI: run #25615 was still queued at the last status check; the earlier #25507 log remains the source of the listed failures. Do not treat queued jobs as a pass.

## 2026-12-19 — CI #25507 diagnosis and immediate source repairs

- [x] Inspect the failed Linux and Windows jobs for the main-branch file-I/O/lock test head (`6a1b6cacb720504faba8184558ba06cdc3f0a891`).
- [x] Restore the missing `math` import in `internal/interpreter/vba_udt_layout.go` (commit `18a2934539f26cd23b7c16c1b5fb655fe1c96b77`).
- [x] Remove leading UTF-8 BOMs from `internal/runtime/variant.go` and `internal/typelib/provider.go` (commits `642254211f5257c084dd334545b13f5af4da66ee`, `cbd1202eb6c8966c40713277692754c5e297859c`).
- [ ] Repair remaining interpreter compile errors in `context.go` around stateful GoTo/Resume targets and the missing For-loop-not-initialized error value.
- [ ] Resolve parser/semantic regressions reported by #25507: numeric statement-label diagnostic code, `#` file-number lexing for Width/Reset/Write, and Property accessor name conflicts.
- [ ] Resolve Windows native Automation test failures and Windows `go vet` unsafe.Pointer diagnostics; distinguish intentional COM pointer tests from real misuse rather than suppressing checks wholesale.
- [ ] Re-run focused tests, full Linux tests/race/vet, Windows native Automation, and Windows cross-compilation; no passing result is claimed for the repair commits until a fresh Actions run completes.
- CI evidence: run #25507 executed real jobs. Linux reported missing imports/identifiers, misplaced BOMs, and parser/semantic test failures. Windows reported native Automation failures and vet unsafe.Pointer diagnostics. Formatting passed in both jobs; validation gates failed.
- Protocol progress: LP-05 Close/Lock test coverage is present but execution remains unverified. Keep all file-I/O regressions in the consolidated interpreter file(s); do not create one-test files.

## 2026-12-19 — Close retry preserves multiple logical and provider locks

- [x] Add a table-driven Close failure/retry regression for Binary, Input, Output, and Append modes.
- [x] Lock two distinct ranges and verify failed Close preserves both VBA pairing identities and provider locks.
- [x] Verify Sequential Input/Output/Append coalesce provider locking to one whole-file lock while retaining two logical references.
- [x] Retry Close after a fail-once provider error and verify the file number, logical locks, provider references, and provider locks are all cleared only after successful Close.
- [x] Keep coverage in `internal/interpreter/builtin_file_io_test.go`; no additional test file.
- [ ] Verify focused tests and full Linux/Windows CI results for this commit.
- Test commit: `6a1b6cacb720504faba8184558ba06cdc3f0a891`.
- Protocol scope: strengthens LP-05 Close lifecycle retry coverage; it does not establish full MS-VBAL file-I/O conformance.

## 2026-12-19 — Follow-up repair of test merge and parser call sites

- [x] Remove the duplicate closure in the consolidated UDT Get test in `internal/interpreter/get_put_file_test.go`.
- [x] Update Event and Declare parameter parsing to pass the non-Property context to `parseParameterList`.
- [x] Restore the Property accessor predicate used by procedure parameter validation.
- [x] Remove the redundant `internal/runtime/automation_owned_value_test.go`; all of its declarations/tests were already present in `automation_resources_test.go`.
- [ ] Obtain a clean Linux and Windows native Actions run after the repair commits.
- Fix commits: `739d3943`, `26852d11`, `24327407`, `c5cac8f1`, `a264c567`.
- Prior CI run #25497: formatting, Linux `go test ./...`, race, vet, and Windows amd64/arm64 cross-compilation steps completed successfully; the overall workflow gate remained failed because the Windows native job reported failure. Its actionable log identified the duplicate UDT test closure, outdated Event/Declare parameter-list calls, missing Property predicate, and duplicate Automation test declarations; those are repaired in the commits above. No overall CI pass is claimed yet.

## 2026-12-19 — Repair consolidated Go test source declarations

- [x] Normalize duplicate/mid-file import declarations into one package-level import block across the affected interpreter, runtime, semantic, project, parser, typelib, and root host-argument test files.
- [x] Remove stray bare `testing` import tokens introduced during earlier file merges.
- [x] Remove duplicate package declarations from platform-specific test files while retaining each file's leading build constraint.
- [x] Repair the unmatched closing brace in `internal/interpreter/vba_binary_codec_test.go` and the malformed import in `internal/runtime/array_test.go`.
- [ ] Re-run CI and resolve any remaining parser, formatting, duplicate declaration, or behavioral failures.
- CI evidence: run #25463 (before this repair batch) exposed widespread merge artifacts: imports after declarations, stray import tokens, duplicate package declarations, and an extra brace. The initial import repair commit fixed the first `array_test.go` parse blocker but surfaced the remaining set. These are test-source consolidation defects; they do not establish any language-protocol behavior failure.
- Repair commits include `3b6b7a4`, `9454c31`, `3b87cd2`, `5077702`, `8ed8432`, `76ed3b7`, `44311f3`, `462c34b`, `ef4d7d1`, `29c19ab`, `71f30ac`, `14d11df`, `9c75f12`, `50d44a1`, `64764f3`, `07753fc`, `15bd1d2`, `5ce9f69`, `1a161e6`, `c80ac84`, `a97c6ec`, and `b3014d6`.
- CI remains non-blocking for feature development, but actionable syntax defects are repaired before adding further coverage.

## 2026-12-19 — Repair malformed import in consolidated runtime array tests

- [x] Trace the actionable CI compile failure to a stray bare `testing` token in the import block of the consolidated `internal/runtime/array_test.go`.
- [x] Remove the malformed token without changing test bodies or assertions.
- [ ] Re-run formatting, focused runtime tests, full `go test ./...`, race, vet, and Windows cross-compilation on the follow-up push.
- CI evidence: run #25460 (test commit `1e57d90`) reached executable steps and reported `internal/runtime/array_test.go:7:9: missing import path`; go test, race, vet, and both Windows cross-compilation stages were blocked by this parse error. Formatting step also failed. This is an actionable source issue, not the earlier runner-allocation failure.
- Fix commit: `d06b5e6d9404358d3926ecf9f92968756fffbc9c`. The CI failure did not block protocol development; it was repaired immediately and validation is being retried.

## 2026-12-19 — Sequential UnlockAll failure preserves coalesced provider references

- [x] Add a consolidated Input/Output/Append regression for two distinct VBA Lock ranges sharing one whole-file provider lock.
- [x] Inject a provider UnlockAll failure and verify both logical ranges, the shared provider reference count, and the provider lock remain intact.
- [x] Retry the same UnlockAll after provider recovery and verify all logical/reference/provider state is cleared.
- [x] Keep the regression in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute the focused sequential Lock/Unlock tests and full `go test ./...` with actionable runner output.
- [ ] Continue LP-05 audit for Close/UnlockAll provider atomicity and exact MS-VBAL error precedence.
- Test commit: `1e57d90f97e159dc6af50d2b4c70d1a1839b1088`. Runtime execution remains unverified; no passing result is claimed.
- Protocol scope: verifies retry bookkeeping for coalesced sequential-mode provider locks; does not claim complete Lock/Unlock or file-I/O conformance.

## 2026-12-19 — Sequential Lock/Unlock pairing and provider whole-file lock accounting

- [x] Keep the requested, Long-coerced Lock range as the VBA pairing identity for Input, Output, and Append modes instead of replacing it with the provider's whole-file range.
- [x] Coalesce sequential-mode requests into one provider whole-file lock while reference-counting distinct VBA ranges; release the provider lock only after the last matching ranged Unlock.
- [x] Reject a ranged Unlock that does not match a prior ranged Lock, while preserving the existing no-range Unlock-all behavior.
- [x] Add consolidated Input/Output/Append regressions for exact range pairing, mismatch state preservation, and multiple logical ranges sharing one provider lock.
- [ ] Execute focused Lock/Unlock tests and full `go test ./...` with actionable runner output.
- Status: implementation and regression tests committed; runtime execution remains pending. This is a targeted LP-05 Lock/Unlock conformance increment, not completion of the full file-I/O protocol.
- Protocol references: MS-VBAL §5.4.5.4 (Lock Statement, updated 2024-11-12); Microsoft VBA Lock/Unlock documentation states paired arguments must match and sequential Input/Output modes operate on the entire file. The current published MS-VBAL revision is 3.0 (2026-08-18); LP-08 revision audit remains open.

## 2026-12-19 — Source-level Lock/Unlock range provider failure retries

- [x] Add a source-level `Lock #` regression that injects a provider failure, verifies no lock state is published, then retries successfully after provider recovery.
- [x] Add a source-level ranged `Unlock #` regression that injects a provider failure, verifies provider and interpreter lock state remain intact, then retries successfully.
- [x] Keep both cases in `internal/interpreter/builtin_file_io_test.go` alongside existing Lock/Unlock module tests.
- [ ] Execute focused Lock/Unlock source tests and full `go test ./...` on a runner with actionable output.
- [ ] Continue LP-05 audit of provider failure atomicity, file-number ownership, and MS-VBAL error precedence.
- Runtime execution remains unverified; no passing result is claimed.

## 2026-12-19 — Source-level Unlock # retries provider UnlockAll failure

- [x] Add a regression in the existing `internal/interpreter/builtin_file_io_test.go` that opens a Binary file, locks two ranges, injects a provider `UnlockAllFileRanges` failure, and executes the actual VBA `Unlock #` statement.
- [x] Verify the source-level statement returns the provider error while retaining both interpreter lock records and both provider locks.
- [x] Restore the provider and retry the same VBA statement; verify all locks are released and `Close #` unregisters the file.
- [x] Keep the regression with the existing file-I/O/Lock/Unlock tests; no new test file.
- [ ] Execute focused Lock/Unlock source tests and full `go test ./...` on a runner with actionable output.
- [ ] Continue LP-05 audit of concrete provider atomicity, lock lifetime, and MS-VBAL error precedence.
- Runtime execution remains unverified; no passing result is claimed.

## 2026-12-19 — Close failure retains lock state for retry

- [x] Add a provider that fails its first Close without closing the underlying stream, then succeeds on retry.
- [x] Lock a Binary byte range and verify failed Close retains the registered file number, interpreter lock bookkeeping, and provider lock.
- [x] Verify successful Close retry unregisters the file number, closes the stream, and releases provider locks.
- [x] Keep the regression in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused Close/Lock/Unlock tests and full `go test ./...`; record actionable runner output when available.
- [ ] Continue audit for CloseAllFiles retries, partial UnlockAll provider behavior, and protocol wording for file lock lifetime.
- Test commit: `9a7a1eb44c343fc421f654acfdf67ba1cf8b0a22`. Runtime execution remains unverified; no test pass is claimed.
- Protocol scope: verifies retry bookkeeping and successful provider close lock release; does not establish provider guarantees when Close partially releases resources before returning an error.

## 2026-12-19 — Random Put commits data before failed implicit record advance

- [x] Add a regression in the existing `internal/interpreter/binary_file_io_test.go` that injects a one-shot provider failure while positioning after a complete Random Put.
- [x] Assert the Put reports the positioning error but retains the fully written record, publishes Loc for that completed record, preserves EOF from the previous incomplete Get, and restores the cursor to the committed record boundary.
- [x] Keep the one-shot seek-failure adapter and test in the existing Binary/Random file-I/O test file; no new test file.
- [ ] Execute focused Random Put/Get/EOF tests and full `go test ./...` on a runner with actionable logs.
- [ ] Continue LP-05 provider-failure audit for Close/lock release, and map the remaining file-I/O clauses to implementation and tests.
- Test commit: `3ed2fd758686a8e223f85b53edb5b212d354e199`. Runtime execution remains unverified; no test pass is claimed.
- Protocol scope: isolates the fully-written-record/post-write-positioning failure boundary; does not claim complete Random Put conformance.

## 2026-12-19 — Random Seek extension failure preserves last-Get EOF

- [x] Add a regression in the existing `internal/interpreter/binary_file_io_test.go` for a physically incomplete Random Get followed by a provider failure while extending the file for a later Random Seek.
- [x] Assert the failed Seek preserves EOF=True from the last incomplete Get, keeps Loc unchanged, restores/retains the pre-Seek cursor, and does not mutate file bytes.
- [x] Reuse the existing `failingTruncateVBAFileStream` helper; no new test file.
- [ ] Execute the focused regression, related Random Seek/Get tests, and full `go test ./...` on a runner with actionable logs.
- [ ] Continue LP-05 audit for Random Put post-write record advancement failure and Close/lock release semantics.
- Test commit: `20feb50db6cfdcd5b4119de44f152feaf3d6bb74`. Runtime execution remains unverified; no test pass is claimed.
- Protocol scope: isolates provider extension failure from the last-Get EOF state; does not claim complete Random Seek or file-I/O conformance.


## 2026-12-19 — Random EOF describes the last Get across Seek

- [x] Extend the existing `TestRandomGetValidationPreservesPriorEOFStateAndSuccessfulGetClearsIt` in `internal/interpreter/binary_file_io_test.go`.
- [x] After a physically incomplete Get, verify a successful Random Seek changes the next record position but does not clear EOF=True, because Seek is not a Get statement.
- [x] Verify Seek does not publish a completed Loc record and positions the cursor at the requested record; a subsequent complete Get clears EOF and updates Loc.
- [x] Keep all related Random file-pointer tests in the existing `binary_file_io_test.go`; remove the duplicate standalone test previously added to `get_put_file_test.go`.
- [ ] Execute focused Random Get/Seek/EOF tests and full `go test ./...` on a runner with actionable logs.
- [ ] Continue protocol audit for EOF transitions after Put, Lock/Unlock, failed Seek, and other non-Get operations.
- Test commit: `4533a6f5bc912ce06a684be60507d16a521ea346`; duplicate-test cleanup commit: `4e67009abb5ae60ab4e97bc65994a88c3d3cdf89`. Runtime execution is pending; no test pass is claimed.
- Protocol basis: MS-VBAL §6.1.2.5.1.3 says Random/Binary EOF remains False until the last executed Get cannot read an entire record; §5.4.5.3 defines Seek as a file-pointer repositioning operation. This test validates that Seek does not replace the last-Get result.
## 2026-12-19 — Rejected Random Get preserves prior physical-EOF state

- [x] Add direct file-I/O regression for a physically incomplete Random Get followed by invalid record-number Get requests (record zero and beyond the VBA Long range).
- [x] Verify rejected requests do not seek/read, do not publish a completed Loc record, and do not erase the prior incomplete-Get state observed by EOF.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute the focused regression and full Go suite on a runner that exposes actionable logs.
- [ ] Continue the Random/Binary file-pointer audit for seek failures, physical truncation, complete-but-malformed payloads, and subsequent successful Gets.
- Test commit: `411b2049c6fb605783c78d39ffd5cbd4eda612e7`. Runtime execution is pending; no test pass is claimed.
- Protocol scope: isolates the state transition for rejected Random Get arguments from physical EOF detection; does not claim full EOF/Loc/Seek conformance.

## 2026-12-19 — Empty and malformed Variant String boundaries

- [x] Add adjacent empty/non-empty String and Long Variant cases for Binary and Random wire formats.
- [x] Assert exact descriptor/payload framing and sequential decode consumption, including zero-length strings.
- [x] Verify Random `0xFFFF` extended-length markers are rejected without consumption.
- [x] Verify undefined Windows-1252 byte `0x81` is rejected without returning a partial value or consumed length.
- [x] Keep all Variant codec cases in the existing `vba_variant_file_codec_test.go`.
- [ ] Run focused Variant codec tests and full suite on a runner with actionable logs.
- [ ] Continue checking source-level Get atomicity and protocol-defined extended-length behavior.
- Test commit: `a53da6732c13ffbd230d6c89a2e2ca9ef9e1a794`. No Push workflow run was returned for this commit; execution remains unverified.
- Protocol scope: boundary tests for supported empty strings and strict malformed-byte handling; does not claim full MS-VBAL file statement coverage.

## 2026-12-19 — UDT dynamic Variant-array ANSI String byte framing

- [x] Add a consolidated stream-layout test for dynamic Variant-array String elements using the production Windows-1252 codec.
- [x] Cover a four-byte encoded "café", an intervening Long Variant, and a one-byte Euro-sign payload.
- [x] Assert exact Random framing (Variant descriptor + byte length + ANSI bytes), following UDT Long alignment, round-trip values, and full consumption.
- [x] Verify Binary UDT entry points preserve the same member-stream representation and consumption.
- [x] Keep coverage in the existing `vba_udt_layout_test.go` module test file.
- [ ] Execute focused UDT Variant-array ANSI test and full Go suite on a runner with actionable logs.
- [ ] Continue auditing protocol tables and unsupported/extended Variant String lengths against the language specification.
- Test commit: `434fe1d869a8d770526adf85d5f144a83d179aa0`. CI run #25208 (`50472282587`) concluded failure; job metadata: Test (Go 1.23)=failure, steps=0; Windows native Automation (Go 1.23)=failure, steps=0. No actionable step logs were returned; test execution remains unverified.
- Protocol scope: strengthens Windows-1252 Variant String coverage inside UDT dynamic Variant arrays; does not imply all code pages or all MS-VBAL file-I/O rules are complete.

## 2026-12-19 — Late malformed Variant payload after a valid UDT array element

- [x] Extend the Binary/Random source-level UDT regression with a second-element Long descriptor whose payload is truncated.
- [x] Retain the unknown-descriptor case and the valid first Long element to ensure failure occurs after a successfully decoded prefix.
- [x] Verify UDT destination atomicity and the mode-specific cursor contract for both malformed forms.
- [x] Reuse the existing consolidated `get_put_file_test.go` module test file.
- [ ] Run focused and full Go tests on a runner with actionable logs.
- [ ] Continue auditing Variant String framing and protocol-defined Binary width requirements.
- Test commits: `1bb9723880a7ca6a33c521afe9c992f6c6db70e9` (initial matrix) and `4b886ebefc95061ced8491892088f337f428c1d5` (corrected record length so the later Long carries exactly a two-byte truncated payload). No push workflow run was returned for the final commit; execution remains unverified.
- Protocol scope: adds a recognized fixed-width subtype truncation case; does not establish complete Variant subtype or file-I/O protocol coverage.

## 2026-12-19 — Binary/Random UDT Variant array late-element failure and cursor comparison

- [x] Add a source-level UDT test with a dynamic Variant array whose first element is a valid Long and second element has an unknown descriptor.
- [x] Verify both Binary and Random Get preserve the preceding scalar, the original destination array bounds/value, and the trailing scalar after the late element fails.
- [x] Compare cursor semantics: Binary staged failure remains at byte position 1; Random consumes the complete 20-byte physical record.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`.
- [ ] Execute focused test and full Go suite on a runner with actionable logs.
- [ ] Expand the matrix to a valid first element followed by recognized-but-truncated payloads, and review string subtype framing.
- Test commit: `67a74f09d51843f606a12382ca2076dad815d34d`. CI run #25202 (`50471723951`) concluded failure; job metadata: Test (Go 1.23)=failure, steps=0; Windows native Automation (Go 1.23)=failure, steps=0. No actionable step logs were returned; test execution remains unverified.
- Protocol scope: validates late-element failure atomicity and mode-specific cursor handling for this UDT Variant-array path; not complete MS-VBAL Variant coverage.

## 2026-12-19 — Source-level Random UDT dynamic Variant-array malformed elements

- [x] Add source-level Random Get cases for a dynamic Variant array nested in a stream-layout UDT, preceded by an Integer and followed by a Long.
- [x] Cover an unknown Variant descriptor and a recognized Long descriptor with a truncated payload at the declared record boundary.
- [x] Verify Prefix, original Variant-array bounds/value, and Tail remain unchanged after failure.
- [x] Verify the complete 16-byte physical Random record is consumed and is not marked as an incomplete physical read.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Random UDT Variant-array tests and full `go test ./...` on a runner with actionable logs.
- [ ] Extend source-level cases to multiple elements where an earlier Variant element decodes successfully before a later element fails; compare Binary cursor behavior.
- Test commit: `e677893069bdbb7134e2d2bc93d50bb017111e45`. CI run #25199 (`50471565700`) concluded failure; job metadata: Windows native Automation (Go 1.23)=failure, steps=0; Test (Go 1.23)=failure, steps=0. No actionable step logs were returned; focused test execution remains unverified.
- Protocol scope: exercises Variant descriptor/payload failure through the source-level UDT Random Get path; does not establish full Variant or UDT protocol coverage.

## 2026-12-19 — Dynamic Variant-array malformed element descriptors and payloads

- [x] Add a consolidated Random/Binary stream-layout UDT test for malformed Variant elements inside a dynamic Variant array.
- [x] Cover an unknown 16-bit Variant descriptor, a known Long descriptor with truncated payload, and a known Currency descriptor with truncated payload.
- [x] Verify malformed elements return an error, zero committed bytes, and no partially published UDT field map, including when a valid prefix member and array descriptor have already decoded.
- [x] Reuse `internal/interpreter/vba_udt_layout_test.go`; no additional test file.
- [ ] Execute focused Variant-array and UDT boundary tests plus the full Go suite on a runner with actionable logs.
- [ ] Add source-level Random Get coverage for malformed Variant elements and verify complete-record cursor advancement and destination atomicity.
- Test commit: `5ede46a4a3c7853d5fb3df4ca1770e98a474332d`. CI run #25196 (`50471403969`) concluded failure for Linux Go 1.23 and Windows Automation, but both jobs returned empty `steps` arrays; no test command/log was exposed, so this is not evidence of a source or test failure. Focused execution remains unverified.
- Protocol scope: tests known/unknown Variant descriptor rejection and fixed-width payload truncation when Variant values occur as dynamic UDT-array elements; not a claim that all MS-VBAL Variant storage cases are complete.

## 2026-12-19 — Random stream UDT Variant prefix plus malformed dynamic-array descriptor

- [x] Add a source-level malformed-record matrix where a valid Currency Variant member precedes a malformed dynamic Long-array descriptor and a trailing Byte member.
- [x] Verify the decoder reaches the correct variable-width member boundary after the Variant and leaves the original Variant, array bounds/elements, and trailing scalar unchanged on failure.
- [x] Verify a complete fixed-length Random record is consumed despite the logical UDT payload being malformed.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Execute focused stream UDT tests and the full Go suite on a runner with actionable logs.
- [ ] Add equivalent nested dynamic UDT-array malformed-member cases for stream-layout UDTs; audit malformed Variant descriptors and payload truncation separately.
- Test commit: `706867875ca0fc0693c21df4c12ea539d5a0a723`. No associated push workflow run was returned; focused execution remains unverified.
- Protocol scope: validates declaration-order cursoring across a successfully decoded Variant prefix into a malformed dynamic-array member; does not establish full MS-VBAL UDT coverage.

## 2026-12-19 — Random stream-layout UDT malformed dynamic-array record boundaries

- [x] Add a source-level Random Get malformed descriptor matrix for stream-layout UDTs with a dynamic Long array followed by a scalar Byte.
- [x] Cover zero rank, rank above 60, truncated dimension descriptor, and zero dimension count in a full 64-byte Random record.
- [x] Verify decode failure leaves destination array bounds/elements and trailing scalar unchanged, consumes the complete physical record, and does not misclassify a malformed full record as an incomplete physical read.
- [x] Keep all cases in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Random stream UDT tests and `go test ./...` on a functioning runner. No test pass is claimed without execution evidence.
- [ ] Extend equivalent malformed dynamic-member matrix to Variant and nested UDT arrays; then compare Random full-record advancement with Binary staged-peek cursor semantics.
- Test commits: `0c7ed2a970c8d8589cb62bb4278929bb99e0bb2b` (test addition) and `014168ef78119445b075cfe14e6dec02a2d23bd6` (fixture hardening). GitHub Actions returned no associated push run at checkpoint; focused execution remains unverified.
- Protocol scope: distinguishes malformed logical payload in a completely read Random record from a physically truncated Random record; not a claim of complete MS-VBAL UDT coverage.

## 2026-12-19 — Random source-level UDT variable-width member integration

- [x] Add a source-level Random Get/Put round-trip for a registered stream-layout UDT containing a scalar Variant, a dynamic Long array with non-zero/negative lower bound, and a trailing Byte member.
- [x] Verify decoded Variant value, dynamic array bounds and element order, trailing scalar alignment, and fixed Random record extent/padding.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute the focused Random UDT integration test, broader Get/Put tests, and `go test ./...` on a functioning runner. No test pass is claimed until execution is observed.
- [ ] Add malformed dynamic member cases to the source-level Random integration path, including full-record cursor advancement and destination atomicity; compare behavior with the Binary staged-decode path.
- Test commit: `a0fa3b38f199942625807b64c01bd8c7b74137b1`. No push workflow run was returned for this commit at the time of the checkpoint; focused execution remains unverified.
- Protocol scope: closes a source-level positive-path gap between the already exercised Binary complex UDT stream and Random scalar-only UDT stream; does not claim complete UDT grammar coverage.

## 2026-12-19 — Declared Variant subtype semantic round-trip matrix

- [x] Extend the existing MS-VBAL Variant descriptor table regression to exercise every currently supported subtype in both Binary and Random modes.
- [x] Verify exact 16-bit descriptor, decoded subtype, semantic value equality, and exact consumed byte count; use an Empty destination for both modes so subtype decoding is not accidentally destination-dependent.
- [x] Reuse `internal/interpreter/vba_variant_file_codec_test.go`; no new test file.
- [ ] Execute focused codec tests, UDT stream tests, full Go suite, race, vet, and Windows Automation on runners with actionable logs.
- [ ] Re-audit the supported descriptor set against the normative MS-VBAL table; tests characterize implementation support and do not alone establish complete protocol coverage.
- Implementation/test commit: `e8d06775c0406cca9b8c1908ebcb6b8e3e06f2ce`. Focused tests have not been executed in this environment.
- Next: validate Random/Binary Get behavior for String destination width, Variant descriptors, and adjacent file records; then continue Get/Put file-pointer and record-length audit.

## 2026-12-19 — Dynamic nested UDT descriptor fixture correction and CI recheck

- [x] Source-audit the stream codec API and correct the regression fixture to construct `VBAUDTStreamLayout` with `NewVBAUDTStreamLayout`, `ElementNested`, and the exact typed descriptor dimensions.
- [x] Keep all cases in the existing `internal/interpreter/vba_udt_layout_test.go`; no additional test file.
- [x] Commit: `7f4118eeb0814fe43cb3e9dd19ae838904e995e6` (fixture correction); `897c2687689896da34efaa3661d5fd13645241df` (tracked follow-up).
- [ ] Focused test execution and full test verification remain unconfirmed.
- [ ] CI run #25186 (`50470591406`): Windows native Automation failed while its job exposed no steps; Go 1.23 Linux was still queued at last inspection. This is infrastructure/status evidence only, not proof of test success or failure.
- Next: validate the dynamic Variant array descriptor grammar and its element type/length boundaries; then audit Get/Put file-pointer and record-length semantics.

## 2026-12-19 — Dynamic nested UDT array descriptor boundary matrix

- [x] Add a consolidated Random/Binary regression matrix for invalid dynamic nested-UDT array ranks, truncated dimension descriptors, zero element counts, Long upper-bound overflow, truncated nested elements, and truncated following members.
- [x] Verify every malformed nested-array record returns an error, zero committed bytes, and no partially published field map.
- [x] Add a valid negative-lower-bound nested-array case proving declaration-order elements, exact consumed length, and the following Long member remain aligned.
- [x] Reuse `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Execute focused tests, full Go suite, race, vet, gofmt, and Windows Automation on runners that expose actionable step logs.
- Implementation/test commit: `25bd910e10af6f20baf599cd39262fa8a7f1d529`. Test execution is not claimed.
- Follow-up correction: `7f4118eeb0814fe43cb3e9dd19ae838904e995e6` fixes the test fixture to use the actual `VBAUDTStreamLayout` API and a consistently typed dimension descriptor; this was identified during source review before proceeding.
- CI: push run #25182 (`50470446699`) failed both Go 1.23 Linux and Windows Automation jobs with empty `steps` arrays; no test command executed and no source/test failure can be inferred. Validation remains pending.
- Next: audit dynamic Variant and nested UDT descriptor semantics against MS-VBAL 3.0, then Get/Put file-pointer and record-length behavior.

## 2026-12-17 — Runtime transfer into nested If/Select statement blocks

- [x] Resolve procedure-level labels nested in If branches, Else bodies, Select Case clauses, and synthetic BlockStatement streams for ordinary GoTo and computed On...GoTo.
- [x] Enter the target statement block immediately after its label without evaluating the enclosing If condition or Select expression/case tests, as required by MS-VBAL runtime semantics.
- [x] Preserve the remaining statements in every enclosing lexical statement block when flattening the target continuation; retain the owning execution frame so GoSub Return addresses remain valid.
- [x] Add computed On...GoTo and On...GoSub regressions, including a nested If -> Select target, a false enclosing condition, enclosing-block tail execution, Return, and a GoSub originating in a nested caller block. Reuse `internal/interpreter/on_error_test.go`; no new test file.
- [x] Add a stateful branch-target resolver that identifies the owning For/For Each/Do/While/With node, the lexical path through nested blocks, and the exact body/label offset. This is resolution metadata only; runtime entry is intentionally still unsupported until construct-aware continuations are implemented. Regression tests cover all five owners, nested If inside For Each, loops nested under If, nested stateful owners, lexical ancestor paths, and exclusion of ordinary If-only and procedure-level labels.
- [x] Extend procedure-level GoTo runtime transfer to labels inside Do/While/With bodies by rebuilding the owning construct around the target tail; retain the For/For Each error 92 boundary path. Added focused regressions in `nested_loop_control_test.go`. Remaining: computed On...GoTo and nested stateful-owner combinations, plus full verification.
- [x] Add a runtime execution-frame safety check (in addition to existing parser/static diagnostics) for procedure-wide label uniqueness across If/Else, Select Case, For, For Each, Do, While, With, and Block statement bodies; keep the executable top-level label index separate from nested label resolution. Cover duplicate identifier labels, numeric-value aliases, and distinct nested labels in `internal/interpreter/execution_frame_test.go`.
- [x] Add a regression guard proving that `nestedBranchTarget` does not flatten labels from For, For Each, Do, While, or With into the owning procedure frame. These constructs have runtime state and require dedicated entry/exit continuations.
- [ ] For and For Each external entry: do not evaluate the loop header expressions/collection; track initialization per procedure activation and loop AST identity; at body completion raise runtime error 92 if the required header evaluation has not occurred during that activation. For Each must also retain enumerator position and cleanup obligations when it was initialized earlier.
- [ ] Do/While external entry: preserve pre-test/post-test phase and condition-evaluation ordering without synthesizing a new loop iteration. With external entry: do not evaluate the receiver, and preserve the correct receiver-stack lifetime for leading-dot expressions.
- [ ] Extend runtime branch entry to loop and With bodies without flattening away For/For Each initialization, Do/While phases, or With receiver lifetime. For/For Each entry must preserve the specification's error 92 behavior when the loop was not initialized.
- [ ] Verify ordinary and computed GoTo/GoSub across every nested block kind, then run focused tests, the full Go suite, race, vet, gofmt, and Windows Automation on functioning runners.
- Implementation commits: `90f62dd2`, `b31003fb`, `5aa3f26a`, `17fa225e`, `ea43f324`, `a7a5514f`, `3aace88e`, `4f2d7d62`, `f4fd0170`; regression commits: `cd901976`, `9a02ee06`, `d5d74f52`, `d6d380c6`.
- Validation boundary: push Actions run #23455 (`50052378502`) again reported both Go 1.23 jobs failed with `steps: null` and no job logs. The local container could not resolve github.com for a clone. No source-level compile or test result is available; no test pass is claimed.

Normative references: [MS-VBAL §5.4.1 Statement Blocks](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/d3220925-f958-4ae4-a9cc-e529072e156f), [§5.4.2.8 If Statement](https://learn.microsoft.com/en-gb/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/17ff9b37-fbc8-491f-85b2-13c3a379acac), and [§5.4.2.10 Select Case Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/94a2f0fe-bdbe-4f5d-b3f4-bbf339b0ac65).

## 2026-12-17 — Computed On...GoTo and On...GoSub

- [x] Add a dedicated AST node for computed `On expression GoTo` and `On expression GoSub` statements; these are distinct from `On Error`.
- [x] Parse comma-separated destination lists and validate every destination against the containing procedure's complete label namespace, including nested statement blocks.
- [x] Execute 1-based numeric destination selection, fall through for zero and indexes beyond the destination list, and raise VBA error 5 for negative or greater-than-255 indexes.
- [x] Add syntax, procedure-static-validation, and interpreter regression cases to existing module test files.
- [x] Reuse `runtime.CInt` for the required Integer Let-coercion, including banker rounding, Boolean, numeric String, Date, Currency, and Decimal source values; distinguish Integer overflow (error 6) from post-coercion index errors (error 5).
- [x] Preserve an optional procedure end-label in the AST and validate that its value is distinct from every body label; include it in procedure-wide branch-target resolution.
- [x] Include the optional procedure end-label in the procedure execution frame so GoTo, GoSub, Resume label, and computed On...GoTo/GoSub transfers can complete the containing procedure; add interpreter regressions for all five transfer paths.
- [ ] Verify computed branches that target nested labels with the same procedure-level transfer semantics as ordinary GoTo/GoSub.
- [ ] Run focused tests, full Go suite, race, vet, gofmt, and Windows Automation on functioning runners.
- Implementation: `3ac0113c`; interpreter tests (including corrected multiline fixtures): `f6503f4a`; parser end-label operand matrix (including corrected multiline fixture): `5821c622`. Push Actions Run #23392 (`49999076462`) for the latest parser-test commit again failed both Go 1.23 jobs with `steps: null` and no job log URLs; the tests remain unexecuted and no pass is claimed.
- Push Actions Run #23380 (`49998300118`) for procedure end-label parsing again failed both Go 1.23 jobs with `steps: null` and no job log URLs; parser/interpreter tests remain unverified.
- Push Actions Run #23377 (`49997893041`) for Integer coercion again returned failed Go 1.23 Linux and Windows jobs with `steps: null` and no job log URLs; source/test execution remains unverified.
- Push Actions Run #23371 (`49997305576`) for computed On branch execution again reports both Go 1.23 jobs failed with `steps: null` and no job log URLs; no test execution result is available.

Normative basis: MS-VBAL §5.4.2.13 and §5.4.2.16 (computed On...GoTo/GoSub). The specification defines Integer Let-coercion, 1-based destination selection, fall-through for zero/out-of-list indexes, and runtime error 5 for negative or greater-than-255 values.

## 2026-12-17 — Resume zero label and procedure-scoped handler labels

- [x] Correction to the earlier implementation: MS-VBAL §5.4.4.2 specifies that `Resume 0` re-executes the faulting statement, just like bare `Resume`; it does **not** behave like `Resume Next`. The parser now maps numeric zero spellings (including `00`) to `ResumeCurrent`. The interpreter regression corrects the divisor in the handler and verifies the original division statement is retried.
- [x] Keep `On Error GoTo 0/00` mapped to the disabled error policy.
- [x] Add procedure-level static validation: On Error and Resume label operands must resolve to a label in the containing procedure; labels in nested lexical statement blocks are included; duplicate labels are diagnosed across nested blocks with case-insensitive identifier and numeric-value identity.
- [x] Add tests to existing parser test files for Resume zero, missing error-handler labels, nested label references, and duplicate nested labels.
- [x] Validate numeric statement-label definitions against the MS-VBAL inclusive range 0..2,147,483,647 and diagnose out-of-range definitions.
- [x] Normalize numeric label identity in the runtime execution-frame index and all GoTo, GoSub, On Error GoTo, and Resume label lookups; add one consolidated interpreter regression table proving `010` resolves to label `10` for all four transfer paths.
- [x] Complete procedure-scoped target validation for ordinary `GoTo` and `GoSub` in addition to `On Error GoTo` and `Resume label`; accept targets nested in lexical statement blocks and numeric spellings with equal values; add focused cases to the existing `procedures_test.go`.
- [ ] Runtime control transfer to labels nested inside structured blocks remains a separate implementation gap; parser acceptance alone does not claim runtime support.
- [ ] Run parser/interpreter focused tests, full Go suite, race, vet, gofmt, and Windows Automation on functioning runners.
- Push Actions Run #23360 (`49996388710`) again failed both Go 1.23 jobs with `steps: null` and no job log URLs; test execution remains unverified.
- Push Actions Run #23363 (`49996659821`) for the procedure-label validation change also failed both Go 1.23 jobs with `steps: null` and no job log URLs; this does not establish a source or test failure, and test execution remains unverified.
- Evidence: corrected parser `b964c34854b74572fe24fede39896fcc004f123f`; corrected parser tests `da16accc219fd1c9cafcea1aa8844e4d890a90a5`; corrected interpreter regression `7a1945c594c308fc01c8853d36d53392fbe45a2b`; static validation `3d17c888d7226d5bb498bb07e26420c3cb737607`; static validation tests `ca992bea70483ff1393a753e00331d9300642fb3`. Normative reference: [MS-VBAL §5.4.4.2 Resume Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/00439540-cf97-451d-9f20-7856d4d98c9b), [§5.4.4.1 On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a), and [§5.4.1.1 Statement Labels](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/825de02b-0e13-4783-8527-de14fbb7104f). Push Actions Run #23350 (`49995935683`) again reports both Go 1.23 Linux and Windows Automation jobs failed with `steps: null` and no log URLs; this provides no evidence of test execution, so no test pass is claimed.

## 2026-12-17 — Error statement protocol alignment

- [x] Audit MS-VBAL §5.4.4.3: the `Error` statement accepts an error number from 0 through 65,535 inclusive and behaves as though `Err.Raise` were called with only the Number argument.
- [x] Correct interpreter execution to reject negative HRESULTs and values above 65,535 with VBA error 5, accept zero, and route valid numbers through the existing `Err.Raise` implementation so omitted Source/Description/HelpFile/HelpContext metadata and last-raised state are consistent.
- [x] Add boundary, HRESULT rejection, built-in description, application-defined fallback, and prior Err metadata reuse regressions to the existing `on_error_test.go` module test file; no new test file created.
- [ ] Execute focused Error statement and interpreter tests, full Go suite, race, vet, formatting, and Windows Automation on functioning runners.
- Evidence: implementation `6381e569b7e6fc4a38103328ce08a7e3bbd414b9`; tests `6c8a988b93629ea315f031b438706ad5d88fb957`. Normative reference: [MS-VBAL §5.4.4.3 Error Statement](https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf#page=97), which explicitly states 0..65,535 and Err.Raise-equivalent semantics. Push Actions Run #23338 (`49994964838`) again returned failed Linux and Windows jobs with `steps: null` and no logs; no Go test execution is claimed.

## 2026-12-17 — VBA Error function protocol coverage

- [x] Audit MS-VBAL 6.1.2.3.1.15: optional argument uses the most recently raised error number (not the mutable current `Err.Number`); zero returns an empty String; ErrorNumber is Let-coerced to Long; values above 65,535 raise Error 6; negative Long values are valid; unknown valid values use the application-defined fallback; Error$ has identical semantics and a String return type.
- [x] Audit MS-VBAL 6.1.3.2.1.2 `Err.Raise`: accept built-in/system/user error numbers 0..65,535 and object errors `vbObjectError + 513..65,535`; reject arbitrary negative values, values above 65,535, and object-error offsets below 513 or above 65,535 without mutating Err state. Number 0 is valid and has an empty default description.
- [x] Review the existing implementation in `internal/interpreter/builtin_error.go`: it performs Long coercion, preserves the negative-HRESULT mapping boundary, uses the last-raised description for omitted arguments, and returns String values for both aliases.
- [x] Expand the existing module test file `internal/interpreter/builtin_functions_test.go` (do not create a separate test file) for Error/Error$ aliases, numeric-string coercion, banker-rounded numeric coercion, 65,535 boundary, negative values/HRESULT mapping, and Long overflow boundaries.
- [x] Add direct Err lifecycle coverage proving that changing/clearing current Err properties does not rewrite the most-recently-raised Error() result; the regression remains in the existing `err_object_test.go` module test file.
- [x] Extend `TestErrRaiseValidationFailureDoesNotMutateExistingState` in the existing `err_object_test.go` with missing required Number, excess positional arguments, and invalid HelpContext coercion; each failure must preserve every Err field.
- [ ] Validate focused interpreter tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, formatting, and relevant Windows validation on a functioning Go 1.23 runner.
- Acceptance: tests must pass on actual runners and report actionable step logs; no task is complete solely because a test was added.
- Evidence: implementation/test commit `5e8bd894b6a70b66478633af8be46d65494ae508`; expanded Error boundary tests `c81b078d55b05a0df2e603e5c61b5e2a106d9898`; Err lifecycle regression `0203f5dacb5a8b99d7acc15045c8036f611a80f5`; Err.Raise protocol validation `3f363de5a486b36758847e12dc35b302d32855c9`; corrected description branch `250edb6df6d0aa50e12f2c81eada19f73ab4a639`; number-range tests `61b38f9647ce9425d721eeaaaec2960e9e023300`, `f2900af5bd472fdb0e148a97577d723abee2785e`, `da5c8f14e57baf79fd5cd91e99fae1a3ea86a829`, corrected HRESULT boundary expectations `2d23fec83eed83a269543502636f1c5f786850d8`; and Err.Raise arity/optional-coercion failures `080b37fa0b1dc0aab42e886e4ccb4f4a3d2b740e`. Push Actions Run #23335 (`49994630066`) again failed both Go 1.23 Linux and Windows Automation jobs before exposing any steps (`steps: null`, no log URL). Runs #23333 (`49994288774`) and #23330 (`49994138967`) show the same runner/log failure. Source changes remain unexecuted by CI; do not interpret these as code test failures or passing tests.


## 2026-12-11 — Cleanup diagnostic test ownership

- [x] Close the tracked/shared Static Environment inventory test context and assert successful teardown.
- [x] Close the completed-token diagnostic test context and assert successful teardown.
- [x] Close the lexical-parent-chain diagnostic test context and assert successful teardown.
- [x] Close the foreign token-owning context, remove the test-only foreign alias, and close the observing context.
- [ ] Run the focused cleanup diagnostic tests and full Go 1.23 Linux/Windows validation matrix on runners that execute actual steps.
- Evidence: code commits `3a2016a660288e8f6ef1a5b0a6af5f79f24208e0` and `6b6ed832321eaa10b985bf3ccefed6b77e2f7f23`; [cleanup diagnostic test ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_DIAGNOSTIC_TEST_OWNERSHIP.md). No test execution is claimed.

---

## 2026-12-11 — Successful native event subscription lifecycle

- [x] Add a fake-COM integration test that exercises public Subscribe, a real native IDispatch::Invoke into the event sink, handler dispatch on the owning STA, and public Unsubscribe.
- [x] Assert Advise/Unadvise cookie identity, one callback, idempotent repeated unsubscribe, connection-point/container/sink release counts, and source IDispatch release.
- [x] Pass a native VT_I4|VT_BYREF event argument through the public subscription path; verify metadata and callback write-back reach caller storage before Invoke returns.
- [ ] Run the focused Windows test and full Windows native Automation suite on a functioning Windows runner; no pass is claimed.
- Evidence: lifecycle test commits `fc0b3866fdd14781f8167d6d183cb0228bd196db` and `22df2f41812c0e8c4c98135742b6e177124d6aad`; ByRef integration commit `7e646c55f5b42738a29ebb3dad61f7f3e58450c1`. Actions Run #23137 (`48739766946`) predates the ByRef addition and has both jobs failed with `steps: null` and no logs; the new test remains unexecuted.

---

## 2026-12-11 — CI validation-stage isolation

- [x] Make formatting, unit, race, vet, and each Windows architecture compile stage independent.
- [x] Ensure failures in one stage do not suppress later test stages.
- [x] Record per-stage outcomes and upload logs/runner diagnostics on failure.
- [ ] Obtain a new actionable Actions run and verify every stage actually executes.
- Evidence: workflow commits `c44b412c689f2f869d8ed93d272cd8d9b38a3f0d`, `807babe2bc731081bcb076534ed8d2340c08af89`; see [CI isolation addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_VALIDATION_ISOLATION.md).

## 2026-12-11 — Unsubscribe reentry during in-flight STA Invoke

- [x] Start a real source STA and invoke the event sink from a worker.
- [x] Block an event callback on the owning STA while external unsubscribe begins synchronous STA teardown.
- [x] Re-enter the same unsubscribe closure from the in-flight callback and assert prompt in-progress rejection rather than deadlock.
- [x] Assert external teardown completes and subscription, connection point, and sink ownership are released.
- [ ] Execute the focused Windows regression and full Go 1.23 quality matrix; inspect actionable logs.
- Evidence: test commit `c089b45365ddb26e3416bf2aa4e6f64d9e2e915a`; see [in-flight Invoke addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_INFLIGHT_INVOKE.md). Execution remains unverified.

## 2026-12-11 — Event unsubscribe cleanup-panic retry regression

- [x] Inject a panic from the unsubscribe cleanup callback.
- [x] Assert the panic reaches the caller and the in-progress state is reset.
- [x] Assert a subsequent retry succeeds and a later close remains idempotent.
- [ ] Execute focused Windows tests and the complete Go 1.23 quality matrix.
- Evidence: test commit `bbd0f64eb77a9fcd4ef89bb310a154a254bb6dc3`; see [panic retry addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_PANIC_RETRY.md). Execution remains unverified.

## 2026-12-11 — Native event unsubscribe reentrancy and STA deadlock prevention

- [x] Avoid holding the unsubscribe state mutex while synchronously entering COM cleanup on the owning STA.
- [x] Reject concurrent/reentrant close deterministically rather than blocking the STA callback.
- [x] Preserve retryability after cleanup errors and cleanup panics; preserve idempotence after success.
- [x] Add bounded regressions for reentry, concurrent close, failed cleanup retry, and idempotent close.
- [ ] Exercise reentrant unsubscribe through the full `NativeAutomationEventSource.SubscribeAutomationEvent` path with an in-flight Invoke.
- [ ] Execute focused Windows tests and the full Go 1.23 format/test/race/vet/native matrix; inspect uploaded diagnostics.
- Evidence: implementation commits `47753138d55d46a3d47382f92928b837d010e1e8`, `921a7076c50fa920e09cb99ec3efe03244838199`; tests `1fd84e7d79cca950e7ba7926621703285729e5b7`. See [unsubscribe reentrancy addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_REENTRANCY.md). Execution remains unverified.
 
## 2026-12-11 — Native event-source cleanup retry serialization

- [x] Serialize concurrent `NativeAutomationEventSourceCleanupError.RetryCleanup` calls so retained COM owners cannot be torn down concurrently.
- [x] Clear the retained Apartment reference after successful teardown while preserving all owners on intermediate failure.
- [x] Add a 16-contender regression asserting exactly-once point Release, sink/point closure, owner clearing, and owning-STA affinity.
- [ ] Execute focused Windows regression and full Go 1.23 format/test/race/vet/native matrix with actionable logs.
- Evidence: implementation `13b70d2aa94df8c02364c36f9d837efdc0045f21`, test `8e87370bb824cfa9c9b152b882ec28c1c18c5350`; see [cleanup retry concurrency addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_CLEANUP_RETRY_CONCURRENCY.md). Execution remains unverified.
 
## 2026-12-11 — Event unsubscribe retains owners across ByRef cleanup retry

- [x] Extract retryable unsubscribe teardown helper with strict ownership order: Unadvise, ByRef cleanup retry, connection-point Release, then sink Close.
- [x] Preserve ConnectionPoint and Event Sink owners when ByRef cleanup fails after Unadvise succeeds.
- [x] Add a real-STA regression with one injected cleanup failure and a successful second unsubscribe attempt.
- [x] Assert Unadvise is not repeated, all COM cleanup remains on the owning STA, and the pending cleanup queue is drained.
- [ ] Exercise the same failure/retry sequence through `NativeAutomationEventSource.SubscribeAutomationEvent` and the returned unsubscribe closure.
- [ ] Execute focused Windows tests and full Go 1.23 format/test/race/vet/native matrix with actionable job logs.
- Evidence: commits `aa4051f1d6ef83aa910ad35d3ffb5ead173e3d8c`, `523c48bd78d0bf23fa479e1f74ec2ed74130a50c`, `e82fcd2e75b97de6c106d37ccf22171a68dc9ab3`, and `3e7b2acc1aa2f686edaa61e86ed2615e9cc09fed`; Actions run #22823 (`48710975466`) and its retry failed with empty step arrays and no logs/artifacts; no test execution is evidenced. See [event unsubscribe ByRef retry addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_BYREF_RETRY.md). Latest commit has no visible workflow run/status; test execution remains unverified.

## 2026-12-11 — Real STA event callback and connection-point teardown 
- [x] Run event-sink Invoke from a worker while dispatching the callback through a real `NativeAutomationSTA`.
- [x] Perform Unadvise and connection-point Close reentrantly from the owning STA callback.
- [x] Close the sink owner while Invoke remains in flight and assert the temporary Invoke reference retains the sink.
- [x] Verify final sink registry removal after callback completion and STA thread affinity for Advise/Unadvise/point Release.
- [ ] Exercise failed ByRef cleanup retained across Unadvise and connection-point teardown; verify retry remains bound to the owning STA.
- [ ] Execute the focused Windows regression and the full Go 1.23 format/test/race/vet/native matrix with actionable job logs.
- Evidence: commits `0940dbf79bbd24420a61b9b77c0228337ac50563`, `7e0078a8f99bddd74c84001f42f3eb5f82ada38f`, `921cf07fc9b598b1d242b8985fa21443908257f6`, `96c7accb5899d52a10f82d9522cd83c1e9735fa6`, and `0fa43b4e84e4bce2e0fecc4e86c4482e0d0ff4b9`; no workflow status is visible for the final fixture-setup commit. Actions runs #22802 (`48709493171`) and #22811 (`48709849666`) failed both jobs with `steps: null` and no logs; execution is unverified. See [real STA lifecycle addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_REAL_STA_EVENT_CALLBACK_LIFECYCLE.md). The connection-point/IDispatch calls use test seams; no external Office server is involved. Validation is pending.

## 2026-12-11 — Real STA ByRef cleanup retry

- [x] Run native event sink Invoke inside a real NativeAutomationSTA.Do callback.
- [x] Verify every mocked IDispatch::Release attempt runs on the owning STA thread.
- [x] Verify a second real STA cannot consume the owning STA's pending cleanup.
- [x] Verify the owning real STA retry drains the queue and restores the expected reference count.
- [ ] Exercise Advise/Invoke/Unadvise/connection-point close/sink close as one real-STA event-source lifecycle.
- [ ] Verify teardown behavior when cleanup remains pending across the first Unadvise attempt.
- [ ] Restore actionable CI logs and run Windows native plus full Go test matrices.
- Evidence: test commit da99b2b6902fda5f74d4b6d7c55662db1c3d087e; see [real STA retry addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_REAL_STA_BYREF_RETRY.md). Execution remains pending until a Windows job provides actual step logs and a successful test result.

## 2026-12-11 — Native Invoke ByRef partial SAFEARRAY cleanup queue

- [x] Exercise partial SAFEARRAY decode failure through the native event sink Invoke callback.
- [x] Assert E_FAIL when deferred ByRef cleanup also fails, and ensure the VBA event handler is not entered.
- [x] Assert puArgErr identifies the failed argument.
- [x] Assert failed cleanup is retained and tagged to the source STA.
- [x] Assert a different STA cannot consume the cleanup entry and the owning STA retry drains it.
- [ ] Repeat using a real NativeAutomationSTA and native COM message pump.
- [ ] Verify retry drains all pending callback resources before Unadvise, connection-point close, and sink destruction.
- [ ] Diagnose Actions runner termination with steps=null; execute Windows-focused and full quality matrix on a functioning runner.
- Evidence: test commit cf26e555e0a362323abaeb641bf43f4cc0a8fb07; see [Native Invoke ByRef cleanup queue addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_NATIVE_INVOKE_BYREF_CLEANUP_QUEUE.md). Run #22782 failed with steps=null and no per-job logs; test execution remains unverified.

## 2026-12-11 — ByRef partial SAFEARRAY decode cleanup

- [x] Add a ByRef snapshot regression where SAFEARRAY element 1 acquires an IDispatch lease and a later element fails decoding.
- [x] Inject a panic/failure in the first IDispatch Release and verify the ByRef reference retains the retry obligation.
- [x] Verify closing the returned ByRef reference retries the Release and leaves only the source SAFEARRAY reference.
- [ ] Exercise the same partial-decode failure through native IDispatch::Invoke and assert HRESULT plus owning-STA cleanup queue behavior.
- [ ] Verify pending ByRef cleanup drains before event source/connection-point teardown.
- [ ] Obtain an assigned Actions runner and execute focused Windows tests plus full format/test/race/vet matrix.
- Evidence: test commit c6e19f59d0bd5b894882cc0bced9cdfebb35c770; see [ByRef partial SAFEARRAY cleanup addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_BYREF_PARTIAL_SAFEARRAY_CLEANUP.md). Run #22777 had failed jobs with steps=null and no per-job logs; execution remains unverified.

## 2026-12-11 — ByRef snapshot conversion failure lease retention

- [x] Preserve the ByRef reference when snapshot conversion fails, so partially acquired interface/SAFEARRAY leases remain owned by Invoke cleanup.
- [x] Add a regression proving a NULL SAFEARRAY conversion failure still returns a lease for caller cleanup.
- [ ] Add a partially populated SAFEARRAY fixture with a successfully acquired interface lease followed by a failing element and an injected Release failure.
- [ ] Verify the failed partial-snapshot lease is retried on its source STA before connection point and STA teardown.
- [ ] Run focused Windows tests and the full quality matrix on an assigned runner.
- Evidence: implementation 52ae3dda08766d9da5ac10d9e98a4d0458674ed6; regression 46674ef5efffd9e4a7ed8992c85823eb869c1f95. See [ByRef snapshot failure lease retention](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_BYREF_SNAPSHOT_FAILURE_LEASE.md). No workflow run is visible and no local execution is available; validation remains pending.

## 2026-12-11 — Event ByRef resource cleanup retry

- [x] Retain failed callback-scoped ByRef resource scopes after native Invoke cleanup returns an error.
- [x] Associate retained cleanup entries with the owning source STA and prevent retry from an unrelated apartment.
- [x] Expose an STA-bound retry operation and invoke it before normal event-source teardown.
- [x] Cover injected cleanup failure, queue retention, wrong-STA rejection, and successful owning-STA retry.
- [ ] Add end-to-end native Invoke coverage for failed interface/SAFEARRAY snapshot cleanup and retry before STA teardown.
- [ ] Run gofmt, focused Windows native tests, full tests, race detector, and vet on an assigned runner.
- Evidence: implementation 96ff5f2d2b35ed6d7d157f4e83a28460e5933c3c, 143a89c8688bcc7a6d63581ab47f5c1b1a2eb703, 5f9a43176d617c6e86e31f3e3110edce92b12d4e, 8c18ea0fd397d23bc52ff92e562334ead0b73f15, fd3ca59ef2908f9343a35d675eaea044218804b5, 543e2c08788154643d1e905cbef7508a1f90a49f; tests 41cf95fedc0e516a08334b6199483feaa2153500, 32ba916ca0d76809aacbc07be029821735cf71c8, 8a89b68533cee5e82945c5f270b5bb3ef0305882. See [Event ByRef cleanup retry](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_BYREF_CLEANUP_RETRY.md). Run 48705831667 (#22757) had null steps; later commits have no visible run. Execution remains unverified.

## 2026-12-11 — ConnectionPoint Unadvise during in-flight Invoke

- [x] Add a deterministic Windows integration regression covering Advise, blocked Invoke, Unadvise, owner Close, and final temporary-reference release.
- [ ] Execute the focused Windows native Automation regression and full Go 1.23 quality matrix; keep validation pending until actual steps complete.
- [ ] Add ByRef resource cleanup failure integration coverage across event callback unwind and sink teardown.
- Evidence: test `ed39e7e075c8656822a7e18f99f1a3281e60b961`, cleanup hardening `1efa56c1cff452d4a911143f0db24bb5edbdbe11`; [ConnectionPoint Unadvise regression](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONNECTION_POINT_UNADVISE_INVOKE.md). Run `48705270983` (#22746) exposed `steps: null`; no execution is evidenced.

## 2026-12-11 — Event Sink handler-error lifetime

- [x] Add handler-error variant of in-flight Invoke + owner Close regression.
- [x] Verify E_FAIL/EXCEPINFO and final temporary-reference release after handler error.
- [x] Make blocked callback test gates release on every test exit.
- [x] Add ConnectionPoint Unadvise racing an in-flight Invoke integration test.
- [ ] Add ByRef resource cleanup failure integration test.
- [ ] Diagnose Actions runner failure before job steps/logs appear.
- Evidence: `b81a83ea2b1e614f9711914bb0c8540aa4f93db7`, `a8dbbe76463ffec987a495a75d496063291c2df2`, `525b2e4d453b664c792461438f66d4e7f4d44e28`; [handler-error addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_HANDLER_ERROR.md). Execution remains unverified.

## 2026-12-11 — Event Sink in-flight panic lifetime

- [x] Add deterministic blocked-Invoke + owner-Close + handler-panic regression.
- [x] Verify the temporary Invoke reference remains after owner Close and is released on panic unwind.
- [x] Exercise full connection-point Unadvise + in-flight Invoke + owner Close sequence.
- [ ] Add callback error and ByRef cleanup-failure variants.
- [ ] Run formatting, Windows amd64 compile/native tests, full tests, race detector, and vet.
- Evidence: test `158b50e32fae9780fe17c41e5d4267b7d068b637`; [lifecycle addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_INFLIGHT_PANIC.md). Execution remains unverified.

## 2026-12-11 — COM event callback STA affinity

- [x] Marshal native event callback argument mapping and handler execution to the source object's owning STA.
- [x] Preserve synchronous callback semantics so VT_BYREF references remain valid until write-back completes.
- [x] Cover cross-thread marshaling, reentrant inline execution, and closed-STA rejection.
- [x] Audit Unadvise racing an in-flight Invoke and prove sink state remains alive until callback/resource cleanup ends.
- [ ] Run formatting, Windows cross-compilation/native tests, full tests, race detector, and vet.
- Evidence: implementation `993c34e6a0ee930553fd9448f5a2b61e55bbb5b6`, tests `8502f1fb0714ee20a2567480dcd23a16022ab4d8`, [STA affinity addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_COM_EVENT_STA_AFFINITY.md). Run `48703924792` (#22726) exposed no job steps/logs; validation remains unverified.

## 2026-12-11 — Event object ownership edge-case regressions

- [x] Cover an object nested in a UDT field.
- [x] Cover a handler panic combined with a failed object Release; verify Context.Close retries the retained Variant graph.
- [ ] Execute the focused tests and full Go 1.23 formatting/test/race/vet/Windows matrix.
- Evidence: test commit `3aabb468cd0a377dc260593cebc560f64a491396`; latest run `48703367255` (#22719) had empty job step lists. See [event ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_OBJECT_ARGUMENT_OWNERSHIP.md).

## 2026-12-11 — External Event object-argument ownership

- [x] Replace borrowed `Variant.Clone()` at the public EventSource callback boundary with owner-aware cloning against the receiving Environment.
- [x] Release callback-scoped object references in reverse acquisition order after handler return; retain failed releases in the tracked Context Variant cleanup queue.
- [x] Transfer partial clone rollback to the existing Context clone-cleanup retry queue.
- [x] Add direct object, nested-array object, and failed-release/Context.Close retry regressions.
- [ ] Run gofmt, focused event tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.
- Evidence: implementation `d5601103ddedf26591eb09c1bdb62a35cc221f31`; tests `1ac901b06dcc710eed51aa32060379c0c3a4167c`; [ownership addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_OBJECT_ARGUMENT_OWNERSHIP.md). Run `48703038016` (#22713) exposed no steps/logs, so validation remains unverified.

## 2026-12-11 — CI execution evidence recovery (run 22704)

- [ ] Restore actionable Actions job evidence: non-null steps and retrievable logs for both Go 1.23 jobs.
- [ ] After runner execution is restored, run focused lifecycle/event tests, `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.
- [ ] Record each actual result; do not infer a pass or source failure from a job conclusion with no steps/logs.
- Evidence: [CI runner evidence addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_RUNNER_EVIDENCE_22704.md), run `48702143752` / #22704; both jobs returned `steps: null` and no log URLs.

## 2026-12-11 — External event argument isolation

- [x] Add a regression proving that an external EventSource callback receives a defensive deep clone of nested Variant array arguments; mutations in the handler must not alter the source-owned event payload.
- [ ] Execute the focused event admission/argument-isolation tests and the full Go 1.23 validation matrix after Actions runner assignment is restored.
- Evidence: `internal/interpreter/context_event_callback_admission_test.go`; test commit `caa0d5b74e49ec66470042513e6a710c3b3f3f59`. This verifies nested array isolation; it does not assert independent ownership of object-valued event arguments.

## 2026-12-11 — External event callback Close contention

- [x] Add a 32-contender regression for `EvaluationContext.Close` while an external event callback is admitted; all contenders must be rejected without changing Context lifecycle state, then Close succeeds after callback exit.
- [ ] Execute the focused event admission test and the Go 1.23 full/race/vet/Windows matrix once Actions exposes runnable jobs and logs.
- Evidence: `internal/interpreter/context_event_callback_admission_test.go`; addendum `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_EVENT_CLOSE_CONTENDERS.md`. Run `48701221731` has null steps and unavailable logs.

## 2026-12-11 — Actions runner diagnostics recovery

- [ ] Restore actionable GitHub Actions execution evidence: obtain non-null job steps and downloadable logs for both Go 1.23 jobs; then run focused lifecycle tests, `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation. Do not mark validation complete until each required check has a recorded result.
- Evidence: run `48700507643` (#22686) completed both jobs as failures, but `steps: null`; both job-log downloads returned `BlobNotFound` (404). See `docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_RUNNER_DIAGNOSTICS.md`.

## 2026-12-10 — Exact caller object identity after Class panic

- Extended `TestClassInvocationPanicRestoresFrameAndReleasesInvocationLease` with a second live Class instance as the caller's `currentObject` sentinel.
- After the nested member panic, the test now resolves the restored object and compares its identity with the exact original sentinel. This closes the previous gap where checking only `Variant.Kind()` could accept restoration of the wrong object.
- The sentinel reference is explicitly released after restoring the test's original `currentObject`.
- Test execution remains unverified; no successful local or CI result is claimed.

- [x] Verify Class panic unwinding restores a non-empty outer project invocation, Static-local scope, procedure-static flag, Execute depth, call depth, and caller error stack.
- [x] Extend Class invocation panic-unwind coverage to assert restoration of Static-local state, project-frame ancestry, call depth, Execute depth, and the complete caller error-frame stack.
- [x] Validate that every frame in a requested error lineage is still active before exposing it as a VBA call stack.
- [x] Preserve project-reference error ancestry with explicit parent-frame tokens; snapshots now contain only the selected invocation lineage, not unrelated concurrent project calls.
- [x] Track active project execution frames by per-invocation token so out-of-order concurrent exits cannot remove another invocation's error frame.
- [x] Release the shared project-execution coordinator reservation even when Static Environment creation or attachment fails before procedure activation begins.
- [x] Verify Host procedure invocation admission is released after a Host callback panic, allowing a later invocation to proceed.
- [x] Make Host procedure invocation admission atomic so concurrent calls cannot race on a plain boolean guard.
- [x] Guard direct external dispatch-revision callbacks with an EvaluationContext operation lease and reject concurrent Close.
## 2026-12-10 — Context proxy operation admission

- [x] Add reentrant-safe active operation accounting to EvaluationContext.
- [x] Seal operation admission atomically before Context teardown.
- [x] Guard ownerless proxy cell read/write/snapshot/staged-publication entry points.
- [x] Test Close rejection during an active proxy read and write callback.
- [x] Test nested reentrant proxy reads without serializing callbacks.
- [ ] Audit direct Host adapter callbacks that do not pass through variable proxy cells.
- [ ] Run Go 1.23 tests and race detector when GitHub Actions runner dispatch is available.

## 2026-12-10 — Staged alias and proxy lifecycle audit

- [x] Synchronize staged alias snapshot publication with variable-cell access.
- [x] Propagate sibling alias publication conflicts to the caller.
- [x] Verify class member proxies retain class-instance invocation/disposal admission.
- [ ] Evaluate a context-wide operation lease for ownerless external Host proxies, without deadlocking reentrant callbacks.
- [ ] Run Go 1.23 tests and race detector when CI runner dispatch is available.

## 2026-12-10 — Direct cell access admission

- [x] Make direct owned-cell reads acquire the owner Environment lifecycle lease.
- [x] Make direct owned-cell writes acquire the owner Environment lifecycle lease.
- [x] Cover direct cell operations during teardown admission and after completed Close.
- [ ] Audit ownerless temporary proxy cells and their EvaluationContext/class-instance lease coverage.
- [ ] Run Go 1.23 tests and race detector when CI runner dispatch is available.

## 2026-12-10 — ByRef binding-path audit

- [x] Confirm procedure activation routes retained ByRef cells through `frame.BindReference`.
- [x] Cover multiple aliases per borrower and failed borrower-Close retry.
- [ ] Close the project `VariableReference` pre-bind read/admission window with an explicit owner lease.
- [ ] Audit temporary proxy cells whose `ownerEnvironment` is nil and rely on EvaluationContext/class-instance lifetime instead.
- [ ] Run Go 1.23 tests and race detector when CI runner dispatch is available.

## 2026-12-10 — ByRef lifetime dependencies

- [x] Register cross-Environment ByRef borrowers against cell owners.
- [x] Reject owner teardown while borrowers remain active.
- [x] Release borrower registrations only after successful borrower teardown.
- [x] Test owner rejection, borrower release, and duplicate-bind rollback.
- [ ] Audit internal direct cell-pointer retention paths and any non-BindReference aliases.
- [ ] Validate with Go 1.23 tests and race detector when CI runner dispatch is available.

## 2026-12-10 — Variable-cell concurrency

- [x] Add per-cell non-blocking read/write serialization.
- [x] Add read-versus-write callback regression tests.
- [ ] Register cross-Environment ByRef aliases as lifetime dependencies of the owning Environment.
- [ ] Audit all direct cell metadata and cleanup-queue accesses for lock coverage.
- [ ] Run Go 1.23 tests, race detector, and vet once CI runner dispatch is available.

## Follow-up correction — serialize declaration mutations

The declaration APIs mutate shared `values`/`order` maps or declaration metadata. A shared read lease would protect them from Close but would still permit two concurrent declarations to mutate the same map. The five mutating declaration APIs therefore use an exclusive non-blocking dispatch lease (`TryLock`), matching `BindReference`; `IsDeclaredVariant` remains a read lease. This serializes declaration mutations against each other and against Get/Assign/Close, while preserving the non-blocking reentrancy behavior.

- Correction commit: `f1406550741856d8f28ca6d04b872d97869df271`.
- The prior CI run `48372943650` failed on both jobs before any runner was assigned: both jobs report empty steps, runner_id=0, and complete within 2–3 seconds. Job logs return BlobNotFound and the run has no artifacts. The workflow itself is active. This is not evidence of a Go test failure; CI infrastructure/dispatch remains unresolved.

## 2026-12-10 — Declaration API lifecycle safety

- [x] Add read leases to declaration and declaration-metadata APIs.
- [x] Keep UDT/Variant metadata updates inside the declaration lease.
- [x] Add lifecycle-transition and post-Close regression coverage.
- [ ] Audit other public APIs that return or mutate internal cells/metadata.
- [ ] Run full Go 1.23 tests, race detector, and vet; investigate missing CI runs.

## 2026-12-10 — Environment operation lifetime leases

- [x] Hold a read lease across `Get` and `Assign`, including proxy/Host callbacks.
- [x] Keep `GetOwned`'s independent COM-reference clone inside the source scope lease.
- [x] Add a deterministic blocked-proxy-read versus Close regression.
- [ ] Audit declaration and metadata APIs for map/cell access racing with Close.
- [ ] Run focused Environment lifecycle tests, full Go 1.23 tests, `go test -race ./...`, and `go vet ./...`.
- [ ] Restore actionable CI diagnostics and confirm Linux and Windows jobs.

## 2026-12-10 — Rejected child public API consistency

- [x] Preserve `ErrEnvironmentParentClosed` across BindReference, Get, Assign, localCell, and findVariable on rejected legacy child scopes.
- [x] Cover metadata and fixed-length declaration paths through the shared lookup guard.
- [x] Add a regression test for the public API error contract.
- [ ] Run focused Environment lifecycle tests, full Go 1.23 tests, and `go test -race`.
- [ ] Continue auditing retained-cell operations and Host callback reentrancy.

## 2026-12-10 — Legacy child admission after failed parent Close

- [x] Add regression coverage for checked child creation after a failed parent Close.
- [x] Add regression coverage for the legacy non-error-returning constructor: rejected scopes remain inert and preserve `ErrEnvironmentParentClosed`.
- [x] Verify in the test contract that rejected construction does not alter the parent's child registry or take over its pending Host Release retry.
- [ ] Run focused Environment lifecycle tests and the full Go 1.23 suite with actionable output.
- [ ] Run the parent/child creation and completion race matrix under `go test -race`.
- [ ] Audit all exported Environment construction/binding entry points for consistent lifecycle rejection.

## 2026-12-09 — Context Close with active Class invocation

- [x] Add deterministic coverage proving Context.Close retains an instance while an invocation lease is active.
- [x] Verify teardown is retryable and dependent context state is not finalized prematurely.
- [x] Verify new context admission is rejected after teardown begins.
- [ ] Resolve unavailable CI diagnostics; obtain a runnable local Go environment or restore usable Actions logs.
- [ ] Next: extend the lifecycle test to cover an invocation that owns a Host ByRef Lease and verify Class disposal cannot begin until the outer Host transaction has completed all writeback and cleanup handoff.

## 2026-12-09 — Multiple Class Member Lease release failures

- [x] Verify Class Member release aggregation when more than one Host location fails to release.
- [x] Verify committed ByRef writes are not rolled back merely because Lease release failed.
- [x] Verify the context retains one aggregate retry obligation and retries all outstanding callbacks.
- [ ] Next: strengthen class-call lifecycle concurrency coverage and verify `EvaluationContext.Close` cannot race an active class invocation into premature teardown.
- [ ] Keep runtime tests and CI evidence as prerequisites before cleanup-coordinator refactoring.

## 2026-12-09 — Lease release callback panic coverage

- [x] Audit the common Lease release loop and confirm callback panics are normalized and aggregated instead of escaping the cleanup loop.
- [x] Add Class Member regression coverage for a release callback panic followed by successful retry through EvaluationContext.Close.
- [ ] Obtain actionable CI logs or run Go 1.23 tests locally.
- [ ] Next: mirror the combined VBA-error + Lease-release-failure and panic + Lease-release-failure regression cases in Host Procedure where missing, then compare the two invocation cleanup defers for safe extraction.

## 2026-12-09 — Class Member panic/error cleanup parity

- [x] Preserve both panic payload and Lease release failure when Class Member cleanup fails during panic unwinding.
- [x] Preserve both VBA execution error and Lease release failure through `errors.Is/errors.As`.
- [x] Verify retained Lease cleanup can be retried through EvaluationContext.Close.
- [ ] Obtain actionable Go 1.23 CI logs or a working local test environment.
- [ ] Next: cover Lease release callback panic (not only returned release error) and audit cleanup helper behavior when a release callback itself panics.
- [ ] Then extract a shared invocation cleanup coordinator only after panic/release semantics are covered in both call paths.

## 2026-12-09 — Class Member Lease release error propagation

- [x] Surface deferred Host Lease release failures from Class Member invocations.
- [x] Preserve cleanup retry registration in EvaluationContext.
- [x] Report write-back completion through `HostArgumentLeaseReleaseError.WritesCommitted`.
- [x] Add regression coverage for committed ByRef values plus failed release and successful Context.Close retry.
- [ ] Obtain actionable CI logs / run Go 1.23 tests in a working environment.
- [ ] Next: cover release failure when the VBA body itself returns an error or panics, ensuring both causes remain discoverable and write-commit state is accurate.

## 2026-12-09 — Shared Host lease acquisition ownership

- [x] Centralize Host lease acquisition cleanup ownership at EvaluationContext.
- [x] Route Host Procedure and Class Member acquisition through the shared helper.
- [x] Preserve each invocation path's separate staging, array metadata, write-back, rollback, and release-error handling.
- [x] Assert Class Member acquisition panic cleanup event order and no Host mutation after abort.
- [ ] Obtain actionable CI logs or a working local Go 1.23 environment; latest workflow jobs expose no step/log data.
- [ ] Add shared-helper regression coverage for ordinary acquisition error with partial cleanup failure.
- [ ] Next refactor: compare and consolidate post-acquisition release/cleanup error reporting without weakening Class Member failure atomicity.

## 2026-12-09 — Class-member lease acquisition panic cleanup

- [x] Add a class invocation regression for panic during a later lease acquisition.
- [x] Assert earlier acquired lease cleanup is retained after its first release fails.
- [x] Assert Context.Close retries the retained release exactly once and drains the queue.
- [ ] Run the focused class lease panic test, all focused Host lease tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23.
- [ ] Refactor Host Procedure and Class Member transaction orchestration into shared helpers after validation.

## 2026-12-09 — Lease integration follow-up

- [x] Add positive test for matching lease/versioned transaction identities across separate wrappers.
- [x] Assert exactly one lease acquisition/release and one CAS for aliased storage.
- [x] Assert legacy array Read/Write are bypassed and resized data/metadata are published.
- [x] Retain cleanup retry handles when lease acquisition panics.
- [ ] Run focused and full test suites once source checkout/CI logs are available.
- [ ] Refactor Host Procedure and Class Member transaction orchestration into shared helpers.

## 2026-12-09 — Class-member Host ByRef lease parity

- [x] Acquire per-location Host ByRef leases for Class Member calls.
- [x] Hold leases across array metadata/value snapshots, execution, write-back, and rollback.
- [x] Negotiate lease and versioned-array wrappers independently across aliases.
- [x] Reject mismatched or missing transaction-domain identities before Host callbacks.
- [x] Retain failed lease releases for EvaluationContext retry.
- [x] Add mismatched transaction-domain regression test.
- [ ] Execute focused and full Go 1.23 test suites; container cannot reach github.com to clone source.
- [ ] Add matching transaction-domain test proving lease is held through versioned CAS and released afterward.
- [ ] Consolidate duplicated class/procedure transaction orchestration into shared invocation helper.

## 2026-12-09 — Versioned Host class ByRef array write-back

- [x] Negotiate versioned array capability among class-member ByRef aliases.
- [x] Read array value, metadata, and version atomically.
- [x] Commit array value and updated bounds through compare-and-write.
- [x] Avoid blind compensation of a failed versioned CAS.
- [x] Add versioned class-array integration regression.
- [ ] Obtain usable CI logs and execute focused/full/race test suites.
- [ ] Add transaction-domain identity validation between class-member lease providers and versioned array providers.

## 2026-12-09 — Host class array rank and identity snapshots

- [x] Carry declared rank into Host class ByRef array cells.
- [x] Reject mismatched-rank ReDim before Host write-back.
- [x] Reuse the panic-safe ByRef identity snapshot for array metadata preflight.
- [x] Assert one identity/storage identity callback per invocation.
- [ ] Obtain actionable CI diagnostics and run focused/full tests locally.

## 2026-12-09 — Host class array ReDim rank enforcement

- [x] Initialize the declared array rank on Host class ByRef cells.
- [x] Test that mismatched-rank ReDim is rejected before Host write-back.
- [x] Test successful ReDim Preserve and updated Host bounds.
- [ ] Run focused and full Go test suites; obtain actionable CI logs.

## 2026-12-09 — Host class ByRef array metadata

- [x] Require array-reference metadata for Host class ByRef array parameters.
- [x] Validate array declaration metadata and the captured value before VBA execution.
- [x] Preserve array allocation and element declaration metadata in staged parameter cells.
- [x] Add class-member typed-array ByRef integration regression.
- [ ] Verify focused test, `go test ./...`, race suite, and Windows Native Automation CI.

## 2026-12-09 — Shared Host ByRef snapshot reuse

- [x] Reuse the invocation's captured Host value when constructing staged alias cells.
- [x] Add a regression asserting one Host read and one commit for shared-identity ByRef aliases.
- [ ] Run focused alias tests and `go test ./...` on Go 1.23.
- [ ] Run `go test -race ./...` and Windows Native Automation CI.

## 2026-12-09 — Aliased ByRef recovery-lease release retry

- [x] Exercise a recovery lease supplied by a later wrapper in a shared-identity alias group.
- [x] Inject a one-shot lease release failure after Host value restoration.
- [x] Require the recovery task to remain queued and the next retry to release the lease without repeating the restore write.
- [ ] Run the focused alias regression, `go test ./...`, and `go test -race ./...` on Go 1.23 Linux and Windows.
- [ ] Diagnose the recent Actions failures when job steps/logs become available.

## CI follow-up — ByRef alias recovery-lease negotiation

- [ ] Diagnose workflow `48238132080` (Linux and Windows jobs failed; no step summaries/logs available).
- [ ] Run focused regression and `go test ./...` on Go 1.23.
- [ ] Run `go test -race ./...` where supported and confirm Windows native Automation CI.

## 2026-12-09 — ByRef alias recovery-lease negotiation

- [x] Preserve the first Read/Write wrapper as the staged storage proxy.
- [x] Independently discover a recovery-lease-capable wrapper anywhere in the same explicit-identity alias group.
- [x] Acquire and retain the discovered lease when commit and immediate compensation both fail.
- [x] Release the lease after a successful retry without invoking the lease-only wrapper's Read/Write methods.
- [ ] Run focused alias tests and full Go 1.23 test/race suites; validate on Linux and Windows CI.

## 2026-12-09 — Shared-identity ByRef compensation

- [x] Cover a shared alias group's failed commit and failed compensation.
- [x] Assert one recovery task for one physical Host storage identity, not one per VBA parameter.
- [x] Assert retry restores the original value with one additional Host write and drains the queue.
- [x] Ensure the test file imports `errors` for error-chain assertions.
- [ ] Diagnose failed Linux/Windows CI with accessible job logs or a local Go 1.23 runner.
- [ ] Execute focused alias tests, `go test ./...`, and `go test -race ./...` before marking the work validated.

## 2026-12-09 — Explicit Host ByRef alias contract

- [x] Test adapter-provided identity shared by separate HostCallArgument wrappers.
- [x] Assert one Host snapshot and one final commit for the shared location.
- [x] Assert staged updates through one alias are visible through the other alias.
- [x] Reject incompatible Long/String declaration aliases before Host callbacks.
- [ ] Run focused tests and full suite on Go 1.23 Linux/Windows; investigate the currently failing CI jobs.
- [ ] Add rollback/recovery test for a single shared alias group when its one Host commit fails.

## 2026-12-09 — ByRef alias staging

- [x] Align staged alias-group map key type with structured `hostArgumentStorageIdentity`.
- [ ] Add invocation-level test for one snapshot and one commit across multiple aliased ByRef parameters.
- [ ] Verify incompatible declared parameter types reject aliases before any Host reference read.
- [ ] Run focused tests, full Go suite, race detector, and Go 1.23 Linux/Windows CI.

## 2026-12-09 — Partial ByRef recovery batch panic

- [x] Cover panic in the middle of a multi-task recovery pass.
- [x] Ensure earlier successful tasks are removed and never replayed.
- [x] Ensure the active panicking task is retained as Failed.
- [x] Ensure later unattempted tasks remain Pending and preserve queue order.
- [x] Verify a later pass can finish retained tasks without replaying completed work.
- [ ] Run focused regression, `go test ./...`, `go test -race ./...`, and Go 1.23 Linux/Windows CI.

## 2026-12-09 — Concurrent ByRef recovery/disposal guard

- [x] Block a Host ByRef restore callback while a recovery pass is active.
- [x] Verify a concurrent targeted retry is rejected without entering the callback.
- [x] Verify Class disposal is rejected while recovery owns the lifecycle boundary.
- [x] Verify the original recovery completes and drains the queue after the Host callback resumes.
- [ ] Run the focused test, `go test ./...`, `go test -race ./...`, and Go 1.23 Linux/Windows CI.

## 2026-12-09 — Partial ByRef recovery lease release panic

- [x] Cover a cleanup callback returned alongside a partial acquisition error.
- [x] Inject a panic from that cleanup callback and verify the cleanup obligation remains retryable.
- [x] Assert no Host restore write occurs before partial-lease cleanup succeeds.
- [x] Verify a fresh usable lease is acquired only after cleanup, followed by exactly one restore and one successful release.
- [ ] Run the focused interpreter regression and full Go 1.23 Linux/Windows suites on a functioning runner.

## 2026-12-09 — Cross-layer clone cleanup ownership validation

- [x] Verify Environment-owned pending clone handles remain in the Environment queue across Context.Close retries.
- [x] Verify variable-owned pending clone handles remain in the variable queue across Context.Close retries.
- [x] Verify Context tracks the Environment lifetime separately and does not duplicate the owner-held clone handle into its own clone queue.
- [x] Verify parent scopes remain alive until child Environment/variable clone cleanup succeeds.
- [ ] Extend integration coverage to reentrant callbacks that enqueue a second clone cleanup while the first owner-held handle is retrying.
- [ ] Diagnose CI failures when downloadable logs are available.

## 2026-12-09 — Cross-layer clone cleanup ownership validation

- [x] Verify Environment-owned pending clone handles remain in the Environment queue across Context.Close retries.
- [x] Verify Context tracks the Environment lifetime separately and does not duplicate the Environment-owned handle in its own clone queue.
- [x] Verify parent scopes remain alive until the child Environment's clone cleanup succeeds.
- [ ] Extend the same integration coverage to variable-owned clone cleanup created by assignment failure and to reentrant cleanup callbacks.
- [ ] Diagnose CI failures when downloadable logs are available.

## 2026-12-09 — Nil-token cleanup marker

- [x] Remove Context clone-cleanup dedup markers after successful retry even when no dependency token was registered.
- [x] Add a regression test for a nil-token retained handle.
- [ ] Continue auditing cleanup ownership across nested Environment/Context lifetimes and validate that ownership remains with the actual queue until successful release.
- [ ] Diagnose CI failures once job logs are available; rerun focused and full test suites.

## 2026-12-09 — Clone cleanup owner deduplication

- [x] Deduplicate repeated pending clone cleanup handoffs within EvaluationContext.
- [x] Deduplicate repeated pending clone cleanup handoffs within Environment.
- [x] Deduplicate repeated pending clone cleanup handoffs within variable owners.
- [x] Preserve distinct cleanup handles and retry failed handles.
- [ ] Audit cross-owner transfer semantics and ensure a handle cannot remain queued in both a source and destination owner after ownership transfer.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows CI.

## 2026-12-09 — Clone rollback cleanup handoff

- [x] Deduplicate repeated handoffs of the same pending clone rollback handle.
- [x] Preserve queue-level deduplication when dependency token registration fails.
- [x] Test exactly-once retry after duplicate handoff.
- [ ] Audit deduplication identity and retry semantics for all other cleanup handle queues.
- [ ] Verify focused tests and full Linux/Windows Go 1.23 CI.

## 2026-12-09 — Host resource cleanup diagnostics

- [x] Retain Host ByRef lease cleanup failure history across retries.
- [x] Retain Host enumerator cleanup failure history across retries.
- [x] Expose defensive snapshots for both resource classes.
- [x] Verify simultaneous failures remain discoverable and successful retries do not erase history.
- [ ] Audit remaining cleanup queues for diagnostic coverage and define a stable typed snapshot API if justified.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows CI.

## 2026-12-09 — Transaction cleanup diagnostic contract

- [x] Verify repeated failures across separate Close attempts are retained in chronological order.
- [x] Verify a later successful cleanup does not erase prior diagnostic entries.
- [x] Define current history granularity: one aggregated error per failed transaction-cleanup drain pass.
- [ ] Decide whether Host lease and enumerator cleanup need equivalent diagnostic history based on concrete host-adapter observability requirements.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows CI.

## 2026-12-09 — Transaction cleanup diagnostic history

- [x] Retain failed transaction cleanup batch errors independently from retry callbacks.
- [x] Expose a defensive diagnostic snapshot through `HostTransactionCleanupErrors()`.
- [x] Preserve history after successful retry and context closure.
- [x] Verify callers cannot mutate stored history through the returned slice.
- [x] Verify multiple independent failures in one batch remain discoverable through `errors.Is`.
- [ ] Decide whether structured attempt metadata is justified; avoid timestamps unless they are useful and deterministic testing can be maintained.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows CI.

## 2026-12-09 — Transaction cleanup diagnostic history

- [x] Retain failed transaction cleanup batch errors independently from retry callbacks.
- [x] Expose a defensive diagnostic snapshot through `HostTransactionCleanupErrors()`.
- [x] Preserve history after a successful retry and context closure.
- [x] Verify callers cannot mutate the stored history through the returned slice.
- [ ] Cover multiple simultaneous failures and repeated failures across several Close attempts.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows CI.

## 2026-12-09 — Partial-Begin transaction cleanup retry coverage

- [x] Cover a partial transaction handle returned together with a Begin error.
- [x] Cover panic on the initial Close attempt.
- [x] Cover a normal Close error on the first context teardown retry.
- [x] Verify a later retry closes the same retained handle and drains the cleanup queue.
- [x] Verify retries do not repeat Begin or Rollback.
- [ ] Determine whether intermediate cleanup retry diagnostics need durable aggregation without mutating the original invocation outcome.
- [ ] Obtain actionable Go 1.23 Linux/Windows test results.

## 2026-12-09 — Registration-time Alias graph validation

- [x] Build a transaction-local canonical Alias target graph across all libraries in the registration batch.
- [x] Resolve unqualified Alias targets within their declaring library and qualified targets within their referenced library.
- [x] Reject ambiguous registered Alias targets and cross-library Alias cycles before any registry mutation.
- [x] Add an atomicity regression for a two-library Alias cycle.
- [ ] Obtain actionable Go 1.23 and Windows Automation CI diagnostics and confirm focused/full test results.

## 2026-12-09 — Indexed Type Library Alias resolution

- [x] Add a per-library, case-insensitive type-name index keyed to canonical TypeIdentity keys.
- [x] Populate the index in the same registration commit phase as the Type Library reference index.
- [x] Resolve setter Alias chains through the index while retaining identity-based cycle detection and duplicate declaration ambiguity checks.
- [x] Preserve a compatibility fallback for manually assembled EvaluationContext registries that predate the index.
- [x] Add a registration-path regression proving index population and multi-library Alias resolution.
- [ ] Run focused and full Linux/Windows Go suites; verify workflow logs.

## 2026-12-09 — Cross-library setter Alias resolution

- [x] Cover a multi-hop Alias chain that crosses three Type Library identities and resolves to the final Interface identity.
- [x] Reject a cyclic Alias chain that crosses Type Library identities.
- [x] Reject ambiguous same-name Interface targets within one Type Library rather than selecting a map iteration winner.
- [ ] Run focused and full Linux/Windows Go suites with usable job logs.
- [ ] Extend the resolver to use canonical TypeIdentity lookup rather than scanning the full registered declaration map on every hop, preserving exact identity and ambiguity semantics.

## 2026-12-09 — Multi-library qualified alias transaction atomicity

- [x] Add a regression where an earlier valid library is staged before a later library's qualified alias dependency fails.
- [x] Retry registration of the earlier library and require success, proving the rejected multi-library transaction did not publish partial state.
- [ ] Run focused and full Linux/Windows Go suites with usable job logs.
- [x] Cover a qualified alias whose target library was registered in an earlier transaction.
- [ ] Extend dependency resolution coverage to aliases targeting a library registered in an earlier transaction.

## 2026-12-09 — Qualified Type Library alias registration atomicity

- [ ] Add a regression proving a failed qualified-alias dependency check does not publish earlier declarations from the same Type Library registration.
- [ ] Verify a valid retry with the same library/type identities succeeds after the rejected registration.
- [ ] Run the focused interpreter test, full Go suite, gofmt, and go vet on a runner with usable logs.
- [ ] Extend atomicity coverage to multi-library registration transactions and pre-existing registered dependencies.

## 2026-12-08 — Outcome-aware Host Property Set

- [x] Add backward-compatible ordinary and indexed Property Set outcome contracts.
- [x] Integrate outcome-aware Set writes into Host member l-values.
- [x] Preserve committed markers for Set callbacks that publish then fail.
- [x] Add ordinary and indexed Set post-publication regression tests.
- [ ] Execute focused and full Go tests on a runner that emits job steps and logs.
- [x] Extend explicit outcome handling to named-indexed and default-member Set adapters; cover committed, uncommitted-error, and ambiguous no-commit/no-error outcomes.

---

## 2026-12-08 follow-up — Indexed Host outcome regressions

- [x] Add indexed Property Let post-commit error regressions for ReDim and Erase.
- [x] Verify indexed rollback order and original array restoration.
- [ ] Execute focused and full Go test suites on a functioning runner.

---

## 2026-12-08 — Explicit Host property commit outcomes

- [x] Add backward-compatible optional outcome-aware Host Property Let contracts for ordinary and indexed properties.
- [x] Route ordinary Host member Let writes through outcome-aware callbacks when implemented.
- [x] Route indexed Host Property Let writes through outcome-aware callbacks when implemented.
- [x] Mark post-publication setter errors as committed so array transactions compensate the current target.
- [x] Add ReDim and Erase regressions for mutate-then-error Host setters.
- [ ] Add indexed-property outcome execution regressions.
- [ ] Run focused and full Go tests on a functioning runner.
- [ ] Define equivalent explicit outcomes for Property Set and any other Host mutation APIs that need transactional semantics.

---

## 2026-12-08 — Host array compensation coverage

- [x] Verify reverse-order compensation after a later Host property write fails for ReDim.
- [x] Verify reverse-order compensation after a later Host property write fails for Erase.
- [x] Verify original and rollback errors are both preserved when compensation fails.
- [ ] Execute focused and full Go test suites on a functioning runner.
- [ ] Continue auditing ownership cleanup and retry behavior after failed Host writes.

---

## 2026-12-08 — Host array transaction alias regressions

- [x] Execute ReDim duplicate-target regression through ordinary Host member l-values.
- [x] Execute Erase duplicate-target regression through ordinary Host member l-values.
- [x] Execute ReDim duplicate-target regression through indexed Host property l-values.
- [x] Execute Erase duplicate-target regression through indexed Host property l-values.
- [ ] Execute focused and full suites on an available Go runner.
- [ ] Continue transaction rollback and cleanup-error aggregation audit.

---

## 2026-12-08 — Explicit Host object identity

- [x] Define optional stable object identity for non-comparable Host objects.
- [x] Integrate explicit identity into ordinary and indexed Host member storage keys.
- [x] Test comparable receiver behavior and non-comparable explicit/fallback behavior.
- [x] Exercise explicit identity through ordinary Host member l-value construction.
- [ ] Add full AST-level ReDim/Erase alias regressions for Host member targets.
- [ ] Validate with functioning Linux and Windows Go test runners.

---

## 2026-12-08 — Host member proxy storage identity

- [x] Reuse comparable receiver/member identity for generic Host member l-values.
- [x] Include evaluated index arguments in indexed Host member identity.
- [x] Preserve safe fallback for non-comparable receiver values.
- [x] Add identity tests for same and distinct member locations.
- [ ] Define an explicit optional Host storage-identity interface for non-comparable receiver implementations.
- [ ] Run focused and full Go suites on functioning Linux and Windows runners.

---

## 2026-12-08 — Stable proxy storage identity for array transactions

- [x] Give UDT field and array-element proxy cells a comparable identity derived from their parent storage path.
- [x] Use underlying storage identity for multi-target ReDim and Erase duplicate detection.
- [x] Add regressions for repeated UDT array-field targets and unchanged data after rejection.
- [ ] Extend the identity contract to Host member and indexed Host-property l-values.
- [ ] Run focused and full Go suites on functioning Linux and Windows runners.

---

## 2026-12-08 — Array preflight snapshot ownership

- [x] Transfer each `currentValue` snapshot into the transaction cleanup list immediately after reading it, before validating target kind, dimensions, or rank.
- [x] Cover invalid non-array targets in both `ReDim` and `Erase` with object-reference balance regressions.
- [ ] Run focused and full Go suites on functioning Linux and Windows runners.

---

## 2026-12-08 — Array transaction snapshot cleanup

- [x] Release `currentValue` snapshots held for ReDim/Erase rollback after commit or rollback completes.
- [x] Release pending replacement snapshots after commit, rollback, or a later staging/evaluation failure.
- [x] Preserve cleanup errors by joining them with the primary transaction error.
- [x] Add an object-array regression where a later ReDim bound fails after an earlier target has been staged.
- [ ] Run focused and full Go suites on functioning Linux and Windows runners.

---

## 2026-12-08 — Whole-statement Erase preflight

- [x] Resolve all Erase targets and validate array kinds / duplicate cell identities before creating replacement arrays.
- [x] Preserve the existing staged commit and compensating rollback behavior.
- [x] Add a regression proving an invalid later target leaves earlier arrays unchanged and does not perturb object-reference accounting.
- [ ] Run focused and full Go suites on functioning Linux and Windows runners.

---

## 2026-12-08 — Whole-statement ReDim preflight

- [x] Resolve every ReDim target and reject duplicate, fixed-size, non-array, rank-mismatched, or malformed targets before evaluating any bound expression.
- [x] Preserve the existing stage/commit/compensating-rollback path after complete target preflight.
- [x] Add a side-effect regression where the second target is fixed-size and the first target's bound calls a mutating VBA function.
- [ ] Run focused and full Linux/Windows Go suites on functioning runners.

---

## 2026-12-08 — Array expression shape preflight

- [x] Validate all array subscript AST nodes before evaluating any subscript expression.
- [x] Validate all ReDim bound dimensions before evaluating any lower/upper-bound expression.
- [x] Add side-effect regressions proving malformed later dimensions do not execute earlier expressions.
- [ ] Run focused and full Go test suites on functioning Linux/Windows runners.

---

## 2026-12-08 — ParamArray expression evaluation order

- [x] Add an interpreter regression proving ParamArray element expressions execute once each and in lexical source order.
- [x] Assert the packed array observes the ordered values and the caller-side side-effect counter increments exactly once per expression.
- [ ] Execute the focused test and complete Go 1.23 Linux/Windows suites on functioning runners.

## 2026-12-08 — Host ByRef capture followed by Optional default failure\n\n- [x] Capture a Host Property ByRef argument, then force a later omitted Optional ByRef default expression to raise.\n- [x] Assert caller Resume Next handles the binding-time error, the callee body never starts, and the captured Host property is not written back.\n- [x] Assert the Host getter executes once, no setter executes, Err metadata remains visible, and execution frames unwind.\n- [ ] Run focused and full Linux/Windows Go suites on functioning runners; do not infer execution success from source review.\n\n## 2026-12-08 — Host ByRef capture failure under Resume Next

- [x] Cover a later Host Property Get failure after an earlier ByRef Host property has been captured.
- [x] Verify caller `On Error Resume Next` receives the capture failure and continues at the following statement.
- [x] Assert the callee never starts, the earlier captured property is not written back, each getter runs exactly once, and execution frames unwind.
- [ ] Run the focused regression and full Go 1.23 Linux/Windows suites on functioning runners; current CI runner allocation failures provide no executable result.

## 2026-12-08 — Optional ByRef error propagation

- [x] Cover nested ByRef mutation followed by an error for omitted default and explicitly supplied Optional Variant arguments.
- [x] Apply the same storage-boundary/error-unwind matrix to Property Get, Property Let, and Property Set (see `procedure_optional_byref_accessor_nested_error_test.go`).
- [x] Exercise an intermediate procedure with its own active error handler while a nested ByRef mutation fails (see `procedure_optional_byref_accessor_nested_error_test.go`).
- [ ] Confirm compatibility expectations against Microsoft VBA.

## 2026-12-08 — Default-binding failure semantics

- [x] Verify completed explicit/default expression side effects are not rolled back when a later Optional default fails.
- [x] Verify callee body does not run and explicit ByRef target remains unchanged.
- [ ] Verify nested ByRef mutations that occur before a nested callee raises remain visible according to the interpreter's storage alias semantics.
- [ ] Confirm all error-path expectations against VBA behavior.

## 2026-12-08 — Default evaluation order

- [x] Add side-effect test for explicit arguments preceding omitted Optional defaults.
- [x] Verify defaults evaluate once each in declaration order.
- [ ] Confirm the documented order against Microsoft VBA compatibility references/behavior.
- [ ] Add nested error-path tests for failures during later defaults and nested ByRef callees.

## 2026-12-08 — Nested forwarding matrix update

- [x] Property Let nested Optional ByRef default forwarding.
- [x] Property Get nested Optional ByRef default forwarding.
- [x] Property Set nested Optional ByRef default forwarding.
- [ ] Verify default-expression declaration scope and side-effect ordering.
- [ ] Extend nested forwarding error-path cleanup/write-back coverage.

## 2026-12-08 — Nested ByRef forwarding

- [x] Add Property Let nested forwarding test for omitted default versus supplied caller variable.
- [ ] Add corresponding nested forwarding tests for Property Get and Property Set.
- [ ] Verify declaration-default side-effect evaluation order and module scope.
- [ ] Verify cleanup and write-back behavior on nested callee errors.

## 2026-12-08 — Optional Variant ByRef default accessor matrix

- [x] Property Let: omitted default remains local; supplied variable aliases caller storage.
- [x] Property Set: omitted default remains local; supplied variable aliases caller storage.
- [x] Property Get: omitted default remains local; supplied variable aliases caller storage.
- [ ] Execute focused accessor tests and full Go 1.23 Linux/Windows suites on a functioning runner.
- [ ] Inspect common argument binding for nested accessor forwarding and error-exit consistency.

## 2026-12-08 — Optional Variant default binding in property accessors

- [x] Cover Property Let Optional Variant ByRef default as callee-local storage.
- [x] Verify supplied Optional Variant ByRef argument still aliases caller storage.
- [ ] Add equivalent omitted-default versus supplied-ByRef coverage for Property Set and Property Get.
- [ ] Run the accessor matrix on Go 1.23 Linux and Windows runners.

## 2026-12-08 — Complete Optional ByRef Variant Missing accessor matrix

- [x] Add Property Get coverage for omitted/named-omitted versus explicit Empty/Nothing.
- [x] Add Property Let coverage for omitted/named-omitted versus explicit Empty/Nothing.
- [x] Add Property Set coverage for omitted/named-omitted versus explicit Empty/Nothing.
- [ ] Run all three focused tests and full Go 1.23 Linux/Windows suites on an allocated runner.
- [ ] Expand to default-valued Optional Variant and nested ByRef accessor forwarding.

## 2026-12-08 — Property Let Optional ByRef Variant Missing semantics

- [x] Add setter-path coverage for omitted and named-omitted Optional Variant ByRef arguments.
- [x] Distinguish Missing from explicit Empty and Nothing in Property Let using IsMissing.
- [ ] Run the focused test and the full Go 1.23 Linux/Windows suites on an allocated runner.
- [ ] Add equivalent Property Set coverage after the Property Let test is executable and confirmed.

## 2026-12-08 — Optional ByRef test source hygiene

- [x] Remove duplicate `internal/runtime` import from `property_optional_byref_test.go`.
- [ ] Run gofmt, focused Optional ByRef tests, full tests, race, vet, and Windows native Automation on an allocated runner with readable logs.
- [ ] Resume feature expansion after executable validation; do not infer test results from source inspection.

## 2026-12-08 — Optional ByRef Variant Missing state

- [x] Add Property Get coverage for omitted Optional Variant ByRef, named omitted placeholder, explicit Empty, and explicit Nothing using IsMissing.
- [ ] Run the focused Optional ByRef Property Get test and the Property Let/Set optional binding suite on an allocated Go runner.
- [ ] Investigate only failures reproduced by local or CI execution.

## 2026-12-08 — Named Property Let temporary boundary

- [x] Cover Property Let's distinct setter path with named/reordered arguments, a parenthesized ByRef temporary, a true caller ByRef slot, nested forwarding, and caller Resume Next.
- [ ] Obtain runner-backed Go execution for the focused Property Let/Set ByRef integration tests.
- [ ] Use actual test failures to drive any runtime changes; do not infer correctness from unexecuted tests.

## 2026-12-08 — Named/reordered nested Property Set aliases

- [x] Add duplicate ByRef Property Set coverage with reverse named binding at both accessor and forwarding call boundaries.
- [x] Review argument plan/preflight/slot/execution implementation; no proven defect found in this pass.
- [ ] Obtain an executable Go runner. Current Actions jobs fail before runner allocation; rerun endpoint is inaccessible to the connected integration.
- [ ] Run gofmt, focused and full tests, race, vet, and Windows Automation before expanding this test area further.

## 2026-12-08 — Named/reordered nested Property Set ByRef aliases

- [x] Cover duplicate ByRef actuals supplied in reverse named order to an indexed Property Set and forwarded again in reverse named order through another procedure frame.
- [ ] Inspect argument binding plan/preflight/slot implementation for gaps exposed by the accumulated matrix.
- [ ] Obtain runner-backed formatting, compile, focused/full tests, race, vet, and Windows Automation results.

## 2026-12-08 — Parenthesized ByRef boundary in nested Property Set

- [x] Verify a parenthesized indexed actual remains a temporary through nested Property Set forwarding while an unparenthesized actual remains a caller alias; caller Resume Next must retain only the true ByRef write.
- [ ] Obtain runner-backed formatting, compile, focused/full tests, race, vet, and Windows Automation results before declaring the nested setter binding matrix complete.

## 2026-12-08 — Nested duplicate ByRef aliases through Property Set

- [x] Cover duplicate indexed ByRef actuals forwarded through an additional procedure frame, with caller Resume Next after a raised error.
- [x] Assert the implicit Property Set assigned-object parameter remains ByVal and does not mutate the caller's object variable.
- [ ] Run focused and full interpreter suites on an allocated Go runner; current CI infrastructure has not executed steps.
- [ ] Continue the argument-binding matrix audit before declaring nested property setter alias semantics complete.

## 2026-12-08 — Nested duplicate ByRef alias through Property Let

- [x] Cover the same caller variable supplied to two ByRef Property Let index parameters and forwarded through another procedure frame; sequential mutations prove shared alias identity even when the inner procedure raises an error handled by caller Resume Next.
- [ ] Add Property Set duplicate-alias/object-slot coverage after verifying its implicit value-parameter binding semantics.
- [ ] Obtain actual Linux and Windows Go 1.23 runner execution; current CI failures occur before runner assignment and logs are unavailable.

## 2026-12-08 — Nested Property setter ByRef forwarding

- [x] Extend Property Let/Set caller Resume Next integration coverage through an intermediate standard-module activation; assert ByRef value/index/object-slot mutations survive the downstream error and caller continuation is restored.
- [ ] Add duplicate-alias nested setter failure coverage where the same caller cell is forwarded to multiple ByRef formals; preserve source alias identity across the extra frame.
- [ ] Restore actionable Linux and Windows CI runner execution; no source validation is claimed while jobs fail before runner assignment.

## 2026-12-07 — SAFEARRAY reentrant close and copied interface lifetime

- [x] Keep COM-capable SafeArrayGetElement/SafeArrayDestroy/temporary VariantClear operations outside the SAFEARRAY mutex; pin active native reads and defer destruction requested by a reentrant Close until the final pin exits.
- [x] Add Windows regressions for Close re-entry from SafeArrayGetElement and SafeArrayDestroy; assert the descriptor is destroyed exactly once.
- [x] Add a fake-COM reference-count regression proving a VT_DISPATCH element copied from a SAFEARRAY remains valid after the source array is destroyed and the temporary copied VARIANT is cleared.
- [ ] Run gofmt, focused Windows SAFEARRAY tests, the full Windows native Automation suite, Go tests, race tests, and vet on actual runners; current Actions run 47848282704 failed without steps/logs.
- [x] Add equivalent VT_UNKNOWN copied-interface lifetime coverage using the same fake-COM reference accounting.
- [x] Add nested SAFEARRAY lifetime coverage proving nested VARIANT data is copied into Go values before the source nested descriptor is cleared.
- [x] Inject SafeArrayDestroy failure after the final active read pin exits; verify the owning AutomationResource retains the exact pointer and a later scope retry succeeds.
- [x] Verify partial element-decode failure retains cleanup obligations for previously copied native VARIANT elements and decoded COM references, including a failed COM Release retried by the caller's scope.

## 2026-12-07 — Read/Close snapshot finalization

- [x] Add Read/Close final-pin Release failure regression; verify failure is surfaced and automatic retry drains the detached owner.
- [x] Correct fixture semantics so source-only failure injection does not contaminate the snapshot clone.
- [ ] Re-run Go and Windows CI and inspect results; current commit has no workflow run record.
- [ ] Resume VBA parser/interpreter compatibility work after this focused cleanup regression is validated.

## 2026-12-07 — Detached owner Release failure

- [x] Add Read/Write concurrent final-pin Release failure test; verify detached owner remains reachable and explicit retry succeeds.
- [x] Correct missing fmt import identified after failed CI attempt.
- [ ] Re-run Go and Windows CI after import correction and inspect actual test output.
- [ ] Add Read/Close final-pin Release failure coverage and verify close teardown retry behavior.

## 2026-12-07 — Concurrent Cell.Read snapshot handoff

- [x] Add channel-controlled test for Read pinned snapshot concurrent with Write; assert original snapshot remains valid and replacement/version is published.
- [x] Add channel-controlled test for Read pinned snapshot concurrent with Close; assert Read can finish independently and owner release waits for final pin.
- [ ] Cover final-pin Release failure after concurrent detach and prove the owner remains reachable for explicit retry.
- [ ] Execute focused, full, race, vet, and Windows native Automation suites on actual runners.

## 2026-12-07 — Snapshot finalization

- [x] Verify Close defers resource cleanup while multiple snapshot pins are active.
- [x] Verify the final pin performs deferred cleanup and retains a failed Release scope for explicit retry.
- [ ] Exercise the same lifecycle through concurrent Cell.Read and Cell.Write/Close using channel-controlled synchronization.
- [ ] Execute focused, full, race, vet, and Windows native Automation suites on actual runners.

## 2026-12-07 — Cell Write and cross-Cell reentrancy

- [x] Add a same-Cell `Write`-during-Release regression test; assert value publication, version, and cleanup queue.
- [x] Add cross-Cell cyclic Close callback coverage; assert no deadlock and both Cells drain.
- [ ] Add deterministic active-snapshot completion versus Close tests, including deferred Release failure retention.
- [ ] Execute focused, full, race, vet, and Windows native Automation suites on actual runners.

## 2026-12-07 — Reentrant Cell.Close queue draining

- [x] Drain newly queued owner/scope cleanup batches when a Release callback re-enters `AutomationOwnedReferenceCell.Close` during an active cleanup pass.
- [x] Preserve failed scope acquisition order across successive reentrant batches.
- [x] Add a regression asserting the cell is closed and no newly queued obligations remain after the active pass.
- [ ] Test reentrant `Write` and snapshot completion racing `Close`.
- [ ] Execute focused, full, race, vet, and Windows native Automation suites on actual runners.

## 2026-12-07 — Owned reference cell cleanup reentrancy

- [x] Remove same-cell `RetryCleanup` self-deadlock from external Release callback re-entry by using non-blocking cleanup ownership.
- [x] Add a bounded regression test proving callback re-entry and outer cleanup completion.
- [ ] Audit every cell cleanup entry point for callbacks under locks and test Write/Close/RetryCleanup interleavings.
- [ ] Execute focused, full, race, vet, and Windows native Automation suites on actual runners.

- [x] Add deterministic reentrant cleanup enqueue coverage for `RetryCleanupStatus`; assert incomplete first pass and complete second pass.
- [ ] Execute the cleanup/transaction regression group plus `go test ./...`, `go test -race ./...`, and `go vet ./...` on actual Linux and Windows runners.

## 2026-12-07 — RetryCleanupStatus concurrency semantics

- [x] Verify a concurrent status retry does not block behind an active external Release callback.
- [x] Verify the concurrent caller reports `complete=false` while the active pass owns cleanup execution.
- [x] Verify the active pass reports complete after successful drain.
- [ ] Add deterministic reentrant-enqueue status coverage and execute the focused/full/race/vet suites on actual Linux and Windows runners.

## 2026-12-07 — Commit cleanup callback re-entry

- [x] Add source-level coverage for a superseded cell owner's Release callback re-entering `Stage` after Commit transitions the transaction to terminal state.
- [x] Assert post-publication semantics: the new cell value/version remain committed when cleanup fails.
- [x] Assert rejected candidate and superseded owners remain available to `RetryCleanup`.
- [ ] Execute the focused regression, `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on an actual runner; run Windows native Automation where applicable.

- [x] Add end-to-end For Each array coverage for a `Nothing` element followed by a live object reference.
- [x] Route `Nothing` yielded by a For Each enumerator through object (`Set`) assignment semantics.
- [ ] Execute For Each assignment and Resume recovery regression suites on Linux and Windows runners; CI has not yet provided executable job logs.
- [x] Ensure a successful `Resume` retry of a yielded For Each control-variable assignment continues with the remaining elements instead of terminating the loop continuation.
- [x] Preserve the active For Each enumerator across `Enumerator.Next()` errors during `Resume` / `Resume Next`; retain an already-yielded element across loop-variable assignment recovery.
- [ ] Add assignment-failure recovery tests and obtain actual Go 1.23 Linux/Windows runner results for the For Each recovery changes.

- [ ] Restore GitHub Actions runner execution and obtain real Linux / Windows results for the mixed three-level loop-control regressions (latest run `47739068504` failed before any job step started, including after retry).
- [x] Add mixed three-level loop regressions: `Exit Do` crossing an inner `For`, and nearest-loop `Exit For` in `For -> Do While -> For`.
- [ ] Obtain Linux and Windows runner results; investigate and fix any loop-control or continuation defects revealed by execution.

- [x] Add interpreter regressions proving `Exit For` exits only the innermost loop in nested For / For and For Each / For combinations.
- [ ] Extend nearest-loop targeting coverage to mixed three-level nesting and Exit Do crossing an inner For; obtain Linux and Windows runner results for the new tests.

- [x] Cover malformed multi-counter `Next` recovery with colon-separated continuation and trailing comments.
- [x] Cover malformed counter recovery across mixed `For Each` / `For` nesting and assert the diagnostic.
- [ ] Execute focused parser tests on an actual Go runner; source-level coverage now includes three-level nested For, mixed For Each/For nesting, malformed omitted counters, trailing comments, and EOF.

## 2026-12-07 continuation — malformed multi-counter Next recovery

- [x] Diagnose missing counter slots in multi-counter `Next` clauses without discarding later valid enclosing-loop counters.
- [x] Preserve nested `For` AST structure and the statement following a malformed multi-counter clause.
- [x] Add source-level regressions for missing middle and missing leading counters, including diagnostic validity and exact diagnostic count.
- [ ] Add malformed counter-list recovery coverage for colon-separated statements and trailing comments.
- [ ] Add mixed `For` / `For Each` malformed counter recovery coverage.
- [ ] Run focused parser tests, `gofmt`, full Go 1.23 `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows Automation on runners that actually execute steps.

## 2026-12-06 continuation — caller Resume retries a nested call after callee-handler failure

- Added `TestCallerResumeRetriesCallAfterNestedHandlerRaisesError`; implementation/test commits: `25efd353`, `6b9ff3a5`, `eb8f9cd0`.
- Scenario: the caller invokes a callee with its own enabled handler. The callee's first error enters that handler; the handler raises a second explicit error while active. The caller catches that second error and executes plain `Resume`, which must retry the original procedure-call statement.
- The retry is checked end-to-end: the callee is invoked exactly twice; its Static local survives the retry and causes the second pass to take the non-failing recovery path; caller execution reaches the post-call continuation; the caller captured the second error's number (787), source, and description before Resume; all procedure/execution frames unwind and caller handler state is restored.
- This closes a gap between existing tests for caller Resume Next on nested failures and caller Resume retry on a direct nested call failure: it specifically covers a failure originating inside the callee's already-active error handler.
- Validation remains pending. GitHub Actions has returned failed jobs without step details in recent runs; do not claim execution success until a run supplies usable logs or a green result.

---

## 2026-12-06 continuation — nested active-handler propagation

- Added `TestOuterHandlerReceivesErrorRaisedByNestedActiveHandler` in commit `0b727a69`.
- Scenario: a leaf raises error 784; a middle procedure's enabled handler catches it; while that handler is active, it raises a second explicit error 785. The middle handler must not catch its own active-handler failure again. The caller's enabled, inactive handler must receive the second error.
- Assertions cover handler invocation counts, `Err.Number`, `Err.Source`, `Err.Description`, `Resume Next` continuation, and complete call/execution-frame unwinding.
- This directly follows the VBA rule that an error raised while a procedure's handler is active is returned to the caller; propagation continues until an enabled, inactive handler is found. References: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement and MS-VBAL §5.4.4: https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/47b18690-3175-44d9-9de1-31629f0aacc7.
- Validation pending: the GitHub Actions runner has previously returned failed jobs without step details. Do not interpret this test as executed until a successful run or usable logs are available.

---

## 2026-12-06 continuation — GoTo -1 handler re-entry regression

- Added `TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError` in commit `b520bb4b`.
- The test exercises a procedure whose first error enters its handler, executes `On Error GoTo -1`, raises a second error before changing the handler label, and verifies that the same enabled handler is entered again. It also verifies the second Err.Number and successful `Resume Next` cleanup.
- This supplements the existing test that reconfigures a different handler after GoTo -1, distinguishing “reset active error state” from “disable handler” or “replace handler”.
- Normative references: MS-VBAL §5.4.4.1 On Error Statement and §5.4.4.2 Resume Statement; the latter specifies that Resume requires an active error and resets Err before resuming. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a and https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/00439540-cf97-451d-9f20-7856d4d98c9b.
- Validation is pending. GitHub Actions failures have not exposed step logs, so this regression has not been executed in CI or locally in this environment.

---

## 2026-12-06 compatibility correction — On Error GoTo -1

- Keep `On Error GoTo -1` in the VBA grammar and runtime. It is present in the Microsoft MS-VBAL specification; do not remove it based solely on the shorter Office VBA help syntax list.
- Maintain distinct behavior: `GoTo 0` disables the procedure's enabled error handler; `GoTo -1` clears the active error condition so a new handler can be configured in the same procedure. Both execute the automatic Err reset required by VBA.
- Add conformance tests for clearing an active handler and installing a second handler after `GoTo -1`.

---

## 2026-12-06 continuation — enforce documented VBA On Error grammar

- Removed support for `On Error GoTo -1` from the VBA parser. Microsoft Office VBA documents only `On Error GoTo line`, `On Error Resume Next`, and `On Error GoTo 0`; `GoTo -1` is a Visual Basic .NET construct and must not be treated as a VBA reset mode.
- Removed the corresponding AST mode and interpreter branch. The parser now emits a syntax diagnostic for `On Error GoTo -1`.
- Replaced the prior parser acceptance tests with `TestParseOnErrorGoToMinusOneIsRejected` and removed the runtime test that exercised this non-VBA syntax.
- Commits: parser `f7466f8b`, AST `75d691c4`, interpreter `530258e6`, parser regression `78caa47e`, runtime test cleanup `08f6c893`.
- Confirmed the Err-clearing semantics from the preceding correction remain intact: every `On Error` statement clears public Err properties as specified by Microsoft Learn.
- Validation remains pending; Actions jobs have been failing without steps/logs. Do not report tests as passing.

---

## 2026-12-06 correction — retain VBA's automatic Err clearing semantics

- The preceding experiment that removed `Err.Clear` behavior from `On Error` was incorrect and has been reverted. Microsoft VBA documentation explicitly states that the Err object's properties are automatically cleared by any `On Error` statement, any `Resume` form, and `Exit Sub/Function/Property` in an error handler.
- Restored the original runtime behavior and the regression `TestErrStateClearsOnOnErrorStatement`. The experiment commits `2a8300ce` and `d55c1e1c` are superseded by `8a594eae` and `d54f2d92`.
- References: Microsoft Learn, “Clear method (Visual Basic for Applications)” and “On Error statement (VBA)”.
- Latest CI remains non-actionable: jobs fail without step summaries or logs. No local Go test execution is available; compilation and tests remain unverified.
- Next work should follow documented VBA behavior and prioritize substantive coverage of handler re-entry, nested procedure propagation, and repeated Resume faults.

---

## 2026-12-06 continuation — preserve Err metadata across On Error mode changes

- Corrected `On Error` execution semantics: changing or disabling the current procedure's error-handling policy no longer calls `Err.Clear` or discards the public `Err` metadata. `On Error` configures handling; `Err.Clear` remains the explicit public-state reset, while successful Resume / handler-exit lifecycle retains its separately implemented cleanup behavior.
- Replaced the prior test that encoded implicit clearing with `TestOnErrorStatementPreservesErrState`, covering both `On Error GoTo 0` and switching back to `On Error Resume Next`. It also checks that `Error()`'s last-raised description remains available.
- Implementation commits: `2a8300ce` (runtime semantics), `d55c1e1c` (regression test).
- Validation is pending; GitHub Actions has repeatedly failed with jobs lacking step data/logs. Do not claim compilation or tests passed until actionable runner output is available.
- Next: audit procedure-exit and nested-handler Err clearing against the VBA lifecycle, add end-to-end coverage for error-state visibility across caller/callee boundaries, then continue Resume retry/re-raise coverage.

---

## 2026-12-06 follow-up — repair helper formatting and verify Resume handoff

- Follow-up commit `1c8a381b` corrects the generated source formatting for `cloneStatementSlice`; the helper is now ordinary Go source with real line breaks.
- Re-inspected `context.go`: nested Resume recovery stores independent copies of both `nestedContinuation.remaining` and `nestedContinuation.retry`.
- The regression test source is present and checks backing-array isolation plus preservation of untouched AST node identity.
- The preceding source-writing batch introduced a malformed literal-escape comment/helper block in `execution_frame.go`; it has been corrected in `1c8a381b`. Treat the earlier intermediate commit as superseded.
- CI has not yet produced actionable logs. No claim of successful compilation or tests until a runner provides step results.

---

## 2026-12-06 continuation — isolate nested Resume statement slices

- Added `cloneStatementSlice` as the shared helper for copying statement-slice backing arrays in execution-frame construction and suspended GoSub frame snapshots. AST nodes remain shared intentionally; execution treats parsed nodes as immutable, while mutable slice storage is isolated.
- Updated nested Resume error-handler handoff to copy `remaining` and `retry` statement slices when storing them in procedure recovery state. This prevents a continuation payload and active recovery state from sharing mutable slice storage.
- Added `TestCloneStatementSliceIsolatesBackingArray` to assert replacement in the clone cannot change the source slice while untouched AST node identity is preserved.
- Source audit confirmed GoSub frame stacks use `cloneGoSubReturnFrames` at cursor import/export and Resume handoff boundaries.
- Validation remains pending: GitHub Actions jobs have repeatedly failed before exposing steps/logs; no local Go toolchain execution is available here. Do not claim tests pass.

---

## 2026-12-06 — isolate GoSub frame snapshots across continuation boundaries

- [x] Add a dedicated deep-clone helper for suspended GoSub return frames, including statement slices, label namespaces, and program counters.
- [x] Use isolated snapshots when entering/leaving Execute, replaying Resume continuations, and transferring nested continuation errors.
- [x] Add a regression proving mutations to a cloned frame's PC, label map, and statement slice cannot mutate its source snapshot.
- [ ] Obtain actionable CI logs and run focused tests, gofmt, full `go test ./...`, `go vet ./...`, and Windows Automation.

---

## 2026-12-06 — panic-safe GoSub cursor handoff and callback signature audit

- [x] Add a panic-unwind regression proving `executeWithGoSubFrames` writes the in-flight GoSub stack back to its explicit cursor and restores `executeDepth`.
- [x] Prove the cursor can be resumed after panic unwinding without losing the suspended caller Return address.
- [x] Update stale test callbacks to the current `func(bool, *goSubFrameCursor) error` loop-continuation contract.
- [ ] Obtain actionable CI job logs; run focused tests, `gofmt`, full `go test ./...`, `go vet ./...`, and Windows Automation.

---

## 2026-12-06 — direct loop-exit cleanup and repeated For Each GoSub retry

- [x] Clear the loop-owned GoSub cursor on direct Exit For from both For and For Each body execution, matching the resumed-exit path.
- [x] Clear the loop-owned GoSub cursor on direct Exit Do from the resumable Do body path.
- [x] Add a repeated Resume regression inside a For Each GoSub target; assert one enumerator creation, exact-once item visits, successful GoSub Return, and no leaked procedure/handler frames.
- [x] Add direct Exit For / Exit Do cursor-cleanup regressions for For, For Each, and Do.
- [ ] Run focused tests, `gofmt`, full `go test ./...`, `go vet ./...`, and Windows Automation on a runner that actually starts jobs and exposes step logs.

---

## 2026-12-06 — loop-owned GoSub cursor and iterator replay

- [x] Give each For / For Each / Do / While executor an explicit cursor owned by its loop-body execution stream.
- [x] Pass the callback's current cursor into the next For iteration and For Each enumerator item after Resume replay; do not capture the initial cursor snapshot.
- [x] Keep the For Each enumerator closure alive across retry and continuation replay.
- [x] Clear loop-owned GoSub return frames when a resumed Exit For / Exit Do abandons that loop body.
- [x] Keep ordinary nested `Execute` calls isolated; do not leak one statement stream's return addresses into unrelated nested blocks.
- [ ] Run focused GoSub/Resume/loop tests, `gofmt`, full Go 1.23 `go test ./...`, `go vet ./...`, and Windows Automation tests with actionable runner logs.

---

## 2026-12-06 — explicit mutable GoSub continuation cursor

- [x] Replace the ambient pending-frame field and scoped context mutation with an explicit `goSubFrameCursor`.
- [x] Thread the same cursor through composed loop continuations so nested replay updates the remaining GoSub stack rather than reusing a stale snapshot.
- [x] Route continuation execution through the explicit execution-frame entry point; ordinary nested `Execute` calls receive no suspended frames.
- [x] Propagate the cursor through For, For Each, Do, While, and Do/While precondition/postcondition retry callbacks.
- [x] Discard procedure-owned GoSub frames on procedure exit and loop-body-owned frames when a resumed Exit For / Exit Do abandons that loop stream.
- [x] Add regressions for unrelated Execute isolation, Return consumption, and nested continuation cursor updates.
- [ ] Run focused GoSub/Resume/loop tests, `gofmt`, full Go 1.23 `go test ./...`, `go vet ./...`, and Windows native Automation tests on a runner with actionable step logs.

---

## 2026-12-06 — explicit GoSub continuation handoff

- [x] Add repeated `Resume` retry regression inside a GoSub target, including handler re-entry and exact-once continuation assertions.
- [x] Audit the current GoSub frame transfer and identify the ambient `pendingGoSubFrames` handoff boundary.
- [x] Change loop-recovery continuation APIs to carry suspended GoSub frames explicitly into the intended execution invocation.
- [x] Remove ambient pending-frame state after every continuation replay path has migrated.
- [x] Add a regression where an unrelated nested Execute occurs during recovery setup and prove it cannot consume the suspended GoSub frames.
- [ ] Run focused GoSub/Resume tests, `gofmt`, full Go 1.23 `go test ./...`, `go vet ./...`, and Windows native Automation tests on runners with usable step logs.

---

## 2026-12-06 — repeated Resume retry inside GoSub

- [x] Trigger an error in a GoSub target and retry the same statement with Resume.
- [x] Trigger a second error and re-enter the same procedure error handler.
- [x] Repair the failing input and retry successfully.
- [x] Assert GoSub Return and caller continuation each execute exactly once, with no stale state.
- [ ] Run focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Resume Next then nested GoSub Exit Do

- [x] Cover Err.Raise in an inner GoSub target inside an outer GoSub and Do While.
- [x] Resume Next into the inner target and execute Exit Do.
- [x] Assert both GoSub return frames are abandoned and no stale recovery state remains.
- [x] Assert post-loop/caller execution and procedure-frame cleanup.
- [ ] Run focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Resume Next then nested GoSub Exit For

- [x] Cover an error raised from an inner GoSub target inside an outer GoSub and For Each.
- [x] Resume Next into the inner target and exit the enclosing For Each.
- [x] Assert both GoSub return frames are abandoned and all stale recovery state is cleared.
- [x] Assert post-loop/caller execution and procedure-frame cleanup.
- [ ] Run focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Exit Do / Exit For from nested GoSub targets

- [x] Add nested-GoSub Exit Do coverage inside Do While.
- [x] Add nested-GoSub Exit For coverage inside For Each.
- [x] Assert both suspended GoSub Return paths and their tails are abandoned.
- [x] Assert post-loop/caller execution and procedure-frame cleanup.
- [ ] Run focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Exit Do from GoSub target

- [x] Add a source-level regression for Exit Do issued from a GoSub target inside Do While.
- [x] Assert the loop exits immediately and GoSub Return/tail plus post-call continuation are skipped.
- [x] Assert post-loop/caller execution and procedure-frame cleanup.
- [ ] Run focused GoSub/loop tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Exit For from GoSub target

- [x] Add a source-level test for Exit For issued from a GoSub target inside For Each.
- [x] Assert GoSub Return/tail and post-GoSub continuation are abandoned while post-loop and caller code execute.
- [x] Assert procedure execution/call frames are restored.
- [ ] Run the focused GoSub/loop interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Exit Do / Exit For target selection across nested scopes

- [x] Cover Exit Do from nested With scopes inside an outer For Each.
- [x] Cover Exit For from nested With scopes inside For Each and assert only the nearest counted For exits.
- [x] Assert receiver-stack cleanup, enumerator preservation, exact iteration counts, and post-loop continuation.
- [ ] Execute focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Exit Do through nested With inside For Each

- [x] Add a nested With / Do / For Each Exit Do regression.
- [x] Assert receiver-stack cleanup, enumerator preservation, exact item effects, and continuation after the loop.
- [ ] Run focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Exit Function from active error handler with nested GoSub

- [x] Add Function-level regression parallel to Exit Sub: raise inside GoSub within For Each, then Exit Function from procedure error handler.
- [x] Assert function result preservation, abandoned GoSub/loop continuations, caller recovery, and frame cleanup.
- [ ] Execute focused interpreter tests and full Go 1.23 test/vet suites on an allocated runner.

---

## 2026-12-06 — Procedure exit from active error handler with nested GoSub

- [x] Add source-level regression for Exit Sub from an active procedure error handler while a GoSub return address and For Each continuation are suspended.
- [x] Assert GoSub tail, loop tail, next enumerator item, and post-loop code are skipped; caller error policy and execution frames are restored.
- [ ] Execute the focused interpreter test and full Go 1.23 test/vet suites on a functioning CI runner.

---

## 2026-12-06 — With execution and recovery context

- [x] Execute With blocks with a scoped receiver stack.
- [x] Resolve leading-dot member reads, assignments, and method calls through the active receiver.
- [x] Preserve receiver values across Resume / Resume Next synthetic continuation blocks.
- [x] Cover nested With restoration, error cleanup, and Resume Next continuation.
- [x] Add With nested inside For Each with Resume Next and enumerator-preservation coverage.
- [ ] Add With + For / For Each repeated-fault and Exit control-flow coverage.
- [x] Retain stable UDT storage cells for writable With receivers and route leading-dot assignments through UDT field cells.
- [x] Preserve UDT With storage-cell references through Resume Next continuation replay.
- [x] Resolve indexed UDT array field reads and writes through implicit With members.
- [x] Retain array-element storage identity for `With record.Items(index)` and nested UDT field writes.
- [ ] Run focused tests and full Go 1.23 suites when Actions runners are available.

---

## 2026-12-06 — Mixed For / For Each Resume Next

- [x] Add a mixed-loop regression with a fault in the inner For Each body.
- [x] Assert current-item tail, remaining enumeration, and outer-loop progression are each performed exactly once.
- [ ] Run focused For Each and Resume tests plus the full Go 1.23 suite on an allocated runner.
- [ ] Continue with With-context restoration and mixed-loop repeated-fault behavior.

---

## 2026-12-06 — Nested For Resume Next regression

- [x] Add source-level recovery test for an error inside nested If/For/For control flow.
- [x] Assert the failing statement is skipped while the inner tail and all subsequent loop iterations execute exactly once.
- [ ] Validate the focused interpreter tests and full Go 1.23 suite on a functioning runner.
- [ ] Extend the matrix to For Each and With contexts.

---

## 2026-12-06 — Resume-state aggregate migration

- [x] Migrate the atomic Resume-label regression fixture to the procedure-scoped recovery-state aggregate.
- [x] Preserve assertions for invalid-label state retention and valid-label cleanup.
- [ ] Run focused Resume/error-handler tests and the full Go 1.23 suite on an allocated runner.
- [ ] Continue with exact fault-statement recovery through nested control-flow frames after validation.

---

## 2026-12-06 — Cross-project panic unwinding

- [x] Cover panic propagation through caller and referenced-project procedure frames.
- [x] Verify shared coordinator cleanup and Static storage persistence in both projects.
- [ ] Continue auditing setup-time panic windows and coordinator misuse/concurrency invariants.

---

## 2026-12-06 — Static panic-unwind regression

- [x] Cover unexpected host panic while executing a Static Function.
- [x] Verify caller frame restoration and Static-local persistence after panic.
- [ ] Extend the same invariant to nested cross-project calls and panic propagation.

---

## 2026-12-06 — Coordinator graph-freeze ordering

- [x] Freeze project-reference graph only after a procedure frame is successfully admitted.
- [x] Cover rejected and subsequently accepted admissions.
- [ ] Verify panic unwinding across nested project calls with an executable regression test.

---

## 2026-12-06 — Coordinator admission regression

- [x] Cover shared coordinator depth-limit rejection before Static allocation.
- [x] Verify a valid invocation succeeds after coordinator capacity is restored following a rejected admission.
- [ ] Run interpreter tests and inspect actual runner logs.

---

## 2026-12-06 — Coordinator admission ordering

- [x] Move shared project-frame admission ahead of persistent Static-local allocation.
- [ ] Add a deterministic regression test for coordinator admission failure without persistent Static mutation.
- [ ] Verify nested project calls and panic unwinding with actual Go runner logs.

---

## 2026-12-06 — Static frame setup follow-up

- [x] Attach persistent Static storage only after return-slot validation.
- [x] Cover unknown return type and invalid fixed-length String return metadata.
- [ ] Add recursive UDT return initialization failure coverage.
- [ ] Verify frame restoration for setup failures from all return metadata paths.
- [ ] Obtain actual Go test runner logs and fix any code-level failures.

---

## 2026-12-06 — Transactional procedure-frame setup

- [x] Ensure invalid Function/Property Get return declarations fail before allocating persistent Static-local storage.
- [x] Add regression coverage for failed frame setup and execution-state restoration.
- [ ] Add setup-failure tests for return fixed-length strings, UDT return metadata, and module-qualified Static environments.
- [ ] Verify latest CI on an allocated runner and inspect concrete failing steps before further runtime changes.

---

## 2026-12-06 — Mixed ByRef/ByVal nested UDT array forwarding

- [x] Cover the same nested UDT passed as ByRef and ByVal simultaneously.
- [x] Forward both parameter modes through a second procedure frame.
- [x] Verify nested dynamic UDT array mutations are isolated for ByVal.
- [x] Assert procedure-frame restoration after successful invocation.
- [ ] Run focused interpreter tests and full Go 1.23 CI suite on an allocated runner.
- [ ] Add error-path frame restoration and caller-state atomicity coverage for mixed parameter binding.

---

## 2026-12-06 — Distinct multidimensional nested UDT ByRef storage

- [x] Add two distinct nested fields from one multidimensional UDT array as ByRef arguments.
- [x] Forward both references through another procedure and verify independent caller writeback.
- [ ] Run focused tests and full Go 1.23 suite on an allocated runner.
- [ ] Add mixed ByRef aliases plus ByVal snapshot for nested multidimensional UDT fields.

---

## 2026-12-06 — Nested UDT multidimensional array ByRef aliasing

- [x] Add a two-dimensional UDT array regression with mixed lower bounds.
- [x] Pass the same nested UDT field twice ByRef and forward both aliases through another procedure.
- [x] Assert writes through either alias are visible through the other and persist in array storage.
- [ ] Run the focused interpreter test and full Go 1.23 suite on an allocated runner.
- [ ] Extend coverage to distinct nested array elements and alias separation before changing production storage-proxy behavior.

---

## 2026-12-06 — Class and property argument planning

- [x] Route class method execution through the shared planned binder with a class-specific Optional default strategy.
- [x] Route Property Let/Set caller-visible index planning through the shared slot planner.
- [x] Preserve the final property value parameter as a separately bound slot.
- [x] Preserve property setter Missing semantics and Automation ByRef reference binding.
- [x] Route Host class method slot allocation through the shared Host planner while retaining transactional ByRef alias semantics.
- [x] Add preflight regression coverage for invalid positional-after-named property indexes.
- [ ] Run focused/full Go tests, race detector, and vet after obtaining a local checkout or a functioning CI runner.
- [ ] Restore CI runner availability: latest run `47546460859` has no step/log metadata; previous run `47545865954` ended before runner assignment (`runner_id: 0`, `steps: []`).
- [ ] Review remaining Host Automation procedure binding for opportunities to reuse the shared executor without losing runtime references.

---

## 2026-12-06 — Shared procedure argument execution binder

- [x] Extract source-call execution binding into a dedicated planned binder.
- [x] Preserve source-order expression evaluation and parameter-slot assignment.
- [x] Preserve ByRef cell identity and ParamArray value packing.
- [x] Evaluate omitted Optional defaults in the declaring module scope.
- [x] Add focused binder regression tests.
- [ ] Run focused and full Go 1.23 tests, race detector, and vet on a functioning runner.
- [ ] Diagnose Actions jobs that report failure without step/log metadata.
- [ ] Evaluate reuse of the execution binder for class methods and Property accessors without changing their assignment semantics.

---

## 2026-12-06 — Unified argument planner

- [x] Normalize source and Host Automation binding inputs.
- [x] Share named/positional slot allocation and ParamArray handling.
- [x] Preserve Host-specific Missing/reference restrictions.
- [x] Add source/Host parity regression tests.
- [ ] Run focused planner tests, full Go 1.23 suite, race detector, and vet on a functioning runner.
- [ ] Diagnose Actions failures that expose no step/log metadata.

---

## 2026-12-06 — Property accessor signature validation

- [x] Validate Property Get parameter signatures with shared declaration rules at class registration.
- [x] Validate Property Let/Set signatures including the final assigned-value parameter.
- [x] Reject duplicate parameter names across setter index/value slots case-insensitively.
- [x] Add class registration and focused signature regression tests.
- [ ] Execute focused tests, full Go 1.23 suite, race detector, and vet on a functioning runner.
- [ ] Diagnose GitHub Actions jobs that report failure without step/log metadata.

---

## 2026-12-06 — Procedure parameter signature validation

- [x] Reject case-insensitive duplicate parameter names at runtime declaration validation.
- [x] Reject a default expression on ParamArray declarations.
- [x] Add regression tests for duplicate required names, duplicate Optional names, and defaulted ParamArray.
- [ ] Run focused interpreter tests, `go test ./...`, race detector, and `go vet ./...` on a functioning Go 1.23 runner.
- [ ] Investigate Actions jobs returning failure without steps/log URLs.

---

## 2026-12-05 — Mixed multi-index ByRef/value semantics

- [x] Verify a declared ByRef index retains its caller reference.
- [x] Verify an ordinary index expression remains by-value.
- [x] Verify Host write-back updates the ByRef caller variable without converting the ordinary index into a reference.
- [x] Verify ordinary index and RHS expressions execute once.
- [ ] Execute focused and full Go tests on an allocated CI runner.

---

## 2026-12-05 — Multi-index setter preflight isolation

- [x] Reject unknown named indices before evaluating any index or RHS expression.
- [x] Reject positional arguments after named arguments before evaluation.
- [x] Reject case-insensitive duplicate named arguments before evaluation.
- [x] Verify malformed multi-index assignments never dispatch to Host.
- [ ] Run focused and full Go tests on an allocated CI runner.
- [ ] Expand mixed ByRef / ordinary multi-index alias coverage.

---

## 2026-12-05 — Multi-index setter evaluation ordering

- [x] Verify named index expressions execute once each in source order.
- [x] Verify RHS evaluates after every index expression.
- [x] Verify dispatch slots are independently reordered to TypeLib declaration order.
- [ ] Execute focused and full Go test suites on an allocated runner.
- [ ] Verify preflight rejection still prevents every index and RHS side effect for multi-index signatures.

---

## 2026-12-05 — Multi-index ByRef property write-back

- [x] Verify two named index parameters retain independent ByRef references.
- [x] Verify reverse named-argument order maps to TypeLib declaration slots.
- [x] Verify Host writes to both references are visible in the caller variables.
- [ ] Verify focused and full Go tests on an allocated CI runner.
- [ ] Add side-effecting multi-index expressions to assert exactly-once, source-order evaluation.

---

## 2026-12-05 — Multi-index default property setter mapping

- [x] Cover two named index parameters supplied in reverse source order for Property Put.
- [x] Cover the equivalent multi-index Property PutRef path.
- [x] Assert TypeLib declaration-order dispatch slots and assigned object identity.
- [ ] Verify the new and existing tests with focused and full Go test runs on an allocated runner.
- [ ] Extend multi-index coverage to ByRef indices and index-expression evaluation order.

---

## 2026-12-05 — Named indexed Property PutRef

- [x] Cover named index argument on a non-default indexed Property PutRef.
- [x] Cover positional index argument on the same setter.
- [x] Verify Optional omission, final object value slot, dispatch kind, and object identity.
- [ ] Run focused and full Go test suites when CI runner allocation is restored.

---

## 2026-12-05 — Named indexed setter argument binding

- [x] Cover named external indexed Property Put with a named index argument.
- [x] Cover the same setter with a positional index argument.
- [x] Verify omitted Optional index-adjacent parameter maps to Missing and RHS remains in the final signature slot.
- [ ] Add equivalent indexed Property PutRef coverage and multi-index combinations.
- [ ] Run focused and full Go test suites on an allocated CI runner.

---

## 2026-12-05 — Named write-only property runtime coverage

- [x] Add interpreter test for named write-only Property Put without getter.
- [x] Add interpreter test for named write-only Property PutRef without getter.
- [x] Assert dispatch kind, member identity, scalar value, and object identity.
- [ ] Expand named/indexed setter tests for optional and named index arguments.
- [ ] Verify with gofmt, focused tests, `go test ./...`, race detector, and `go vet ./...` on an allocated runner.

---

## 2026-12-05 — Setter value parameter direction rules

- [x] Require Property Put/PutRef assigned-value parameter to be a source-level input value.
- [x] Reject Optional/defaulted, ByRef, [out], and [in,out] setter value parameters.
- [x] Preserve compatibility for unspecified direction and explicit [in].
- [ ] Add integration tests for partial accessor families and Let/Set dispatch.
- [ ] Verify with gofmt, focused tests, `go test ./...`, race detector, and `go vet ./...` on an allocated runner.

---

## 2026-12-05 — Property accessor signature validation

- [x] Reject unsupported property InvokeKind values during semantic binding.
- [x] Require a source-visible assigned-value parameter for Property Put/PutRef.
- [x] Reject ParamArray as the assigned-value parameter.
- [x] Preserve zero-argument Property Get support.
- [ ] Add public registration tests for complete and partial accessor families.
- [ ] Add end-to-end Let/Set tests for scalar, indexed, and default properties.
- [ ] Verify with gofmt, focused tests, `go test ./...`, race detector, and `go vet ./...` on a functioning runner.

---

## 2026-12-05 — Property accessor resolution

- [x] Add case-insensitive lookup by member name and Automation InvokeKind.
- [x] Add a grouped Property Get/Let/Set accessor lookup API.
- [x] Preserve the existing FindMember compatibility behavior.
- [x] Cover complete and partial accessor families and nil receivers.
- [ ] Route semantic and interpreter property resolution through accessor-aware lookup.
- [ ] Implement and test assignment selection between Property Let and Property Set.
- [ ] Run gofmt, focused tests, `go test ./...`, race detector, and `go vet ./...` when CI runner allocation is healthy.

---

## 2026-12-05 — External Automation direction validation matrix

- [x] Reject malformed non-empty parameter directions during semantic external-member binding.
- [x] Reject malformed non-empty parameter directions at the final dispatch request boundary.
- [x] Preserve empty/unspecified direction compatibility in both layers.
- [ ] Add a shared table-driven matrix across Type Library validation, semantic binding, and dispatch request construction.
- [ ] Run gofmt, focused tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a functioning Go 1.23 runner.
- [ ] Diagnose the Actions runner-allocation failure independently of source changes.

---

## 2026-12-05 — External Automation parameter direction validation

- [x] Reject unknown non-empty parameter directions at the final dispatch boundary.
- [x] Preserve compatibility for empty/unspecified direction metadata.
- [x] Add a regression for invalid direction `output`.
- [ ] Mirror the allowed-direction check in semantic external-member binding.
- [ ] Consolidate Type Library, semantic-binding, and dispatch-boundary direction cases into a table-driven validation matrix.
- [ ] Run gofmt, focused tests, `go test ./...`, race detector, and `go vet ./...` on a functioning Go 1.23 runner.

---

## 2026-12-05 — Mixed scalar/array cleanup failure coverage

- [x] Add ReadArray cancellation rollback coverage.
- [x] Add StageArray cancellation rollback coverage.
- [x] Add mixed scalar-success / array-stage-error / Rollback-error / Close-error aggregation test.
- [x] Assert exactly one Commit attempt, zero publication, zero Rollback, and one Close when a mixed scalar/array transaction detects an array snapshot conflict (`5b0ebf7`).
- [x] Add external-package public Session callback-order test: distinct Host ByRef leases are acquired in stable identity order, held throughout reads and write-back, and released in reverse order (`c386435`; CI pending).
- [x] Add internal lease cleanup idempotency regression: after a release callback returns an error, repeated cleanup calls return nil and never invoke the adapter callback again (`d90f6b7`; CI pending).
- [ ] Execute gofmt, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a functioning Go 1.23 runner.
- [ ] Diagnose Actions jobs failing without step/log payloads.

---

## 2026-12-05 — Array transaction cancellation

- [x] Cancel context during ReadArray and verify rollback/no publication.
- [x] Cancel context during StageArray and verify rollback/no publication.
- [x] Verify context.Canceled identity and exactly-once cleanup.
- [x] Inspect CI workflow definition; no abnormal job steps found in YAML.
- [x] Add external-package public Session multi-argument Lease acquisition-failure test: earlier Lease is released exactly once in reverse acquisition order, acquire and release errors remain discoverable, and no Host write occurs (7b03736; CI pending).
- [x] Cover cancellation after the final successful Stage and before Commit: cancellation is checked before the terminal state transition, so Commit is not invoked and rollback/close run exactly once (`dddaf88`, `3023148`; CI pending).
- [ ] Obtain actual Go 1.23 job logs; current Actions API payload has no steps/log URL.

---

## 2026-12-05 — Partial-Begin and array isolation

- [x] Verify partial Begin handle + Close returned error aggregation.
- [x] Verify ReadArray results are detached from the transaction snapshot.
- [x] Verify StageArray inputs and metadata are cloned before later caller mutation.
- [ ] Add context cancellation coverage during ReadArray and StageArray.
- [x] Add external-package public Session multi-argument Lease acquisition-failure test: earlier Lease is released exactly once in reverse acquisition order, acquire and release errors remain discoverable, and no Host write occurs (7b03736; CI pending).
- [ ] Diagnose Go 1.23 CI jobs returning failure without steps/logs.

---

## 2026-12-05 — Array and partial-Begin panic coverage

- [x] Add ReadArray panic conformance test.
- [x] Add StageArray panic conformance test covering mixed scalar + array atomicity and metadata preservation.
- [x] Add partial Begin handle + Close panic test, preserving both errors.
- [x] Add external-package public Session coverage for partial Begin handle + returned Close error; preserve both errors.Is causes and assert exactly-once Close with no Rollback/Commit (d5af877, c9c0ea5; CI pending).
- [ ] Audit cancellation at StageArray and array metadata cloning.
- [ ] Verify Run #7027 and obtain usable Go 1.23 test/race/vet results.

---

## 2026-12-05 — Adapter panic containment

- [x] Add external Session test for Read panic with Rollback and Close panics.
- [x] Add external Session test for Stage panic and verify rollback.
- [x] Preserve error-valued panic payloads with `errors.Is` through transaction panic conversion.
- [ ] Add StageArray panic coverage and verify array transaction cleanup.
- [ ] Test Begin partial-handle Close panic and preserve Begin error identity.
- [ ] Verify Run #7021 and obtain full Go 1.23 test/race/vet results.

---

## 2026-12-05 — Transaction cleanup error aggregation

- [x] Add external Session conformance coverage for simultaneous Stage, Rollback, and Close failures.
- [x] Assert all three errors survive wrapping/aggregation via `errors.Is`.
- [x] Assert no Host publication and exact Begin/Commit/Rollback/Close lifecycle counts.
- [ ] Verify focused and full test suites on a functioning Go 1.23 runner.
- [ ] Add panic coverage for Read/StageArray/Rollback/Close adapter callbacks.
- [ ] Complete cancellation-race and terminal-outcome coverage for scalar and array transactions.

---

## 2026-12-05 — Host transaction Commit-boundary cancellation

- [x] Add an external-package Session test that cancels the invocation from inside the terminal Commit callback.
- [x] Assert Commit is attempted exactly once, Rollback is never called, Close runs once, and Host state/version remain unchanged for a definitive adapter cancellation error.
- [x] Assert no automatic Commit retry after the terminal callback has begun.
- [x] Specify and test definitive Commit failure versus unknown outcome: definitive errors must leave storage unchanged; unknown outcomes use `ErrHostArgumentCommitOutcomeUnknown`; Commit panic is wrapped with the sentinel and remains terminal (`4471969`, `1f4e98c`, `32b25b8`, `77fc36d`; CI pending).
- [x] Test cancellation combined with Rollback/Close cleanup failures: preserve `context.Canceled`, Rollback and Close error identities; Commit remains unattempted and cleanup runs once (`89ae66a`; CI pending).
- [ ] Obtain Go 1.23 CI/local results; run gofmt, focused tests, `go test ./...`, race detector, and `go vet ./...`.

---

## 2026-12-05 — Host transaction cancellation before Commit

- [x] Add external-package cancellation test that cancels after VBA execution and staging but before Commit.
- [x] Assert `context.Canceled`, unchanged Host values/version tokens, and exactly one Rollback and Close with no Commit.
- [x] Assert Rollback receives a cancellation-detached context.
- [ ] Obtain a real Go 1.23 CI/local result for cancellation and context propagation tests; run gofmt, `go test ./...`, race detector, and `go vet ./...`.
- [ ] Add cancellation at the Commit boundary and document/verify no rollback or automatic retry after Commit has been attempted.
- [ ] Verify cleanup-error aggregation when cancellation and Rollback/Close failures occur together.

---

## 2026-12-05 — External Host transaction context propagation

- [x] Add a public-package Session conformance test that verifies caller context values reach Begin, Read, Stage, and Commit.
- [ ] Obtain a real Go 1.23 CI/local result for the context propagation test and full quality gate (gofmt, `go test ./...`, race detector, and `go vet ./...`).
- [ ] Add cancellation-before-publication coverage proving staged ByRef changes are rolled back and Host values remain unchanged.
- [ ] Add cancellation/Commit-boundary coverage and document that cancellation cannot reverse a Commit that has already begun or whose outcome is unknown.

---

## 2026-12-05 — Panic-safe Host transaction cleanup

- [x] Add a test-only lifecycle harness that attempts Rollback and Close after callback panic, then re-panics.
- [x] Preserve original panic payload and rollback/close failures in a structured wrapper.
- [x] Aggregate callback, rollback/commit, and close errors without losing error identity.
- [x] Verify Close failure cannot cause an already committed operation to be retried.
- [x] Remove obsolete store-wide version/baseVersion bookkeeping; use location versions only.
- [x] Cover Commit failure combined with Close failure without losing either cause.
- [ ] Obtain usable Go 1.23 runner logs and run gofmt, focused tests, full tests, race detector, and vet.
- [ ] Define production Adapter behavior for rollback failure and uncertain Host state before promoting this test model to an API.

---

## 2026-12-05 — Transaction lifecycle state machine

- [x] Model Active, Committed, CommitFailed, RolledBack, RollbackFailed, and Closed explicitly.
- [x] Preserve the terminal business outcome after resource Close.
- [x] Reject Close while Active without mutating state.
- [x] Distinguish Commit failure from uncertain Rollback failure.
- [x] Cover Close failure and repeated terminal operations.
- [ ] Run gofmt, focused tests, full suite, race detector, and vet in Go 1.23 CI.
- [ ] Review panic-safe transaction cleanup and error aggregation.
- [ ] Promote reference model to public adapter contract only after validation.

---

## 2026-12-05 — Per-location conflict model

- [x] Replace global-version false conflicts with per-location versions.
- [x] Capture scoped values and versions under one lock.
- [x] Validate read snapshot locations atomically before commit.
- [x] Allow unrelated location writes without aborting the transaction.
- [ ] Verify race behavior and run Go 1.23 formatting/tests/vet in CI or a trusted local environment.
- [ ] Continue lifecycle state-machine and panic cleanup coverage.
- [ ] Keep the model test-only until its contract is reviewed.

---

## 2026-12-05 — Coordinator negative-path coverage

- [x] Reject a location belonging to a different coordinator instance before Begin.
- [x] Preserve injected Begin errors and ensure no transaction is returned or Host state changed.
- [ ] Run formatter, unit tests, and vet in a trustworthy Go 1.23 environment.
- [ ] Move from reference model to public API only after complete model validation.

---

## 2026-12-05 — Transaction coordinator model: scoped Begin

- [x] Model one coordinator and one transaction domain for a complete location set.
- [x] Reject mixed coordinator/domain and unknown locations before Begin.
- [x] Deduplicate aliases and snapshot only the declared canonical location scope.
- [x] Add regression tests for one Begin and scope isolation.
- [ ] Review transaction model lifecycle and run gofmt/go test/go vet in a trustworthy environment.
- [ ] Define public transaction capability and Session integration only after model review.
- [ ] Diagnose GitHub Actions failure; current job metadata still contains no step/log diagnostics.

---

## 2026-12-05 — Host Location Registry foundation

- [x] Centralize per-invocation Host ByRef location canonicalization.
- [x] Use the same canonical location key for lease grouping and staging.
- [x] Keep identity-less references isolated and registry lifetime scoped to one invocation.
- [x] Add registry aliasing and scope tests.
- [ ] Add a public API-level regression test for the exported re-entrancy error.
- [ ] Obtain a trustworthy CI/local test result; GitHub Actions currently exposes no step/log diagnostics.
- [ ] Design a Session-level transaction coordinator and explicit transaction-domain identity; do not confuse it with the invocation-local registry.

---

## 2026-12-05 — Re-entrancy guard cleanup

- [x] Verify same-context Host re-entry is rejected before nested Host callbacks.
- [x] Verify the guard resets after a Host callback panic and the same context can be used again.
- [ ] Obtain a trustworthy CI or local Go test result; current GitHub Actions job metadata has no step/log diagnostics.
- [ ] Continue toward cross-context transaction coordination only after defining ownership and shared-domain rules.

---

## 2026-12-05 — Host callback re-entrancy safety

- [x] Reject synchronous Host ByRef re-entry through the same EvaluationContext before any Host callback executes.
- [x] Export `ErrHostArgumentInvocationReentrant` through the public root package.
- [x] Add regression coverage for re-entry from a Host Read callback and outer-call cleanup.
- [ ] Add public API and panic/early-error guard-reset coverage.
- [ ] Diagnose GitHub Actions immediate failure and obtain a trustworthy Go test result.
- [ ] Design a transaction context stack only after defining supported cross-context Host re-entrancy.

---

## 2026-12-05 — Host transaction boundary and VBA error semantics

- [x] Add Host ByRef regression tests for handled and unhandled errors in nested VBA Procedure calls.
- [x] Clarify that ordinary VBA call frames share the outer Host working copy and are not independent transaction savepoints.
- [ ] Diagnose GitHub Actions immediate failure and obtain a trustworthy Go test result.
- [ ] Define re-entrant Host call policy and transaction-domain ownership before adding production transaction-context stack integration.

---

## 2026-12-05 — Nested Host transaction savepoint ordering (test model only)

- [x] Enforce strict LIFO ordering for nested savepoint rollback/release; reject outer Commit while nested savepoints remain active.
- [ ] Inspect Session/Host invocation re-entrancy and VBA error-frame boundaries; define a production transaction-context stack only after the execution semantics are proven.
- [ ] Add public adapter conformance coverage for nested transaction success, handled inner failure, unhandled outer failure, and cleanup-error aggregation.

The completed item is a test-only contract model, not a production transaction implementation. It does not change the current Host ByRef execution path.

---

## 2026-12-05 — Nested Resume retry boundary clarified

- Documentation now explicitly records a remaining semantic boundary: after an error in a nested block, plain `Resume` currently retries the enclosing AST statement. Exact source-line retry without replaying earlier side effects in the same nested block remains open. Do not claim this behavior is fully VBA-compatible until implemented and regression-tested.
- Documentation commit: `fdd01eb3b838cc3ebb9d047129d9240f5c8fb798`.

---

## 2026-12-05 — Handler re-entry while replaying nested continuation

- Fixed a recovery-tail loss: synthetic `BlockStatement` now executes its children through the normal `EvaluationContext.Execute` statement-list loop. If a later statement in the saved nested continuation fails, the new execution frame captures its remaining suffix and propagates it to the procedure-level handler.
- Added `TestOnErrorResumeNextReentersHandlerForFailureInSavedContinuation`: two failures in the nested execution/recovery path must activate the handler twice; the second `Resume Next` must preserve and execute the remaining inner/outer statements.
- Commits: `79cf64480c8df68f399945c815db0b51386f3e26`, `73067eabe3561dc80ff7b1d1c99b6991da029579`; docs `425c00f80c1caea20ac359cd6763214fefb2b793`, `9bc214217e1291ca52226a446e5d7b1ee4c3b5bd`.
- Local gofmt/compile/test/race/vet and CI verification remain unavailable; do not treat this change as validated until a Go runner executes the suite.

---

## 2026-12-05 — Nested handler Resume dispatch

- A `Resume` statement inside a nested block of the error-handler section now propagates its control-flow signal to the procedure-level Execute loop. This prevents the nested block's local program counter from consuming a procedure-scoped resume target.
- Added `TestResumeInsideNestedHandlerBlockReturnsToProcedureExecutionLoop`.
- Commits: `f288a5264f3cdd96b1f93be1f06940fc4b447461`, `74c98206af95ced2ce0f726fb3ab21039e5c33c2`; devlog update `57846488cb049a55f899609b1d7ceaed68e326fd`.
- CI/local test status remains unverified; workflow logs are unavailable.

---

## 2026-12-05 — Resume Next restores nested block continuation

- Fixed a same-procedure nested-block recovery gap: when a procedure-level `On Error GoTo label` handles an error raised inside nested executable blocks, each unwinding block now preserves its remaining statements. `Resume Next` reinserts the continuation at the original fault boundary in inner-to-outer order, then proceeds with the enclosing procedure.
- `Resume` continues to retry the procedure-level faulting statement; `Resume label` discards the saved continuation and transfers to the procedure label. Procedure invocation saves/restores the continuation field with the other procedure-scoped error state.
- Added `TestOnErrorResumeNextContinuesInsideNestedBlocks`, covering two nested If blocks and inner/middle/outer successor statements.
- Commits: `10f7435984078910e84f86c881072cb0f975a5c7`, `2d02a83efb40ad59de614393247ef87b626fb68e`, `a74701323905381ba1edb1d5c133a8f1d675a803`, `f4df07ca330aa52b7b6716536541e624a5b44aea`; docs `2201c02c1a8139b116666f8d859b455bb2b38b13`, `d827b699a06f978b777707b41543846c3473b685`.
- Reference: Microsoft VBA Resume statement, including the distinction between same-procedure faults and errors returned from a called procedure. CI/local execution remains unverified.

---

## 2026-12-05 — Resume without active error maps to VBA Error 20

- Added `runtime.ErrResumeWithoutError`, VBA error catalog entry 20, and MapError classification. Executing Resume outside an active handler now raises VBA runtime error 20 instead of the generic unsupported-statement sentinel.
- Added interpreter regression tests for the error number/description and for `On Error Resume Next` handling error 20; added runtime mapping coverage.
- Implementation commits: `6025a70a3113450bbeb954585b574b543ddad991`, `5b610a36ac58a82e69e52553466b043bfcb73c9a`; tests: `104b6e4bee1ca131d969e47e41542e2e9ba5c0a1`, `54e2b98b44c3800e4b1fb36167cad0bbc83ecca8`; docs: `b974b92b35e2022890f672c375dbd8392632dedc`, `fcd264775602591018f7c1804cd8d738228378c6`.
- Reference: Microsoft VBA Resume statement and Error 20 documentation. Full test/format/race/vet status remains unverified until a usable Go runner is available.

---

# 2026-12-05 开发增量：支持 On Error GoTo -1

## 实现范围

- Parser 现在识别 `On Error GoTo -1`，将负号和整数 1 作为一个保留形式消费，并将语句 Span 覆盖完整文本。
- Interpreter 复用当前过程级错误处理禁用路径：清除 Err 状态、退出 Resume Next/GoTo label 策略并清除活动 handler 状态。它不会把 -1 当作跳转标签。
- `On Error GoTo 0` 保持既有行为；`On Error GoTo label` 和 `On Error Resume Next` 不变。
- 新增 parser 测试 `TestParseOnErrorGoToMinusOne`，以及 interpreter 测试 `TestOnErrorGoToMinusOneClearsAndDisablesCurrentHandler`，覆盖 Err.Number 清零和后续错误不再进入旧 handler。

## 规范依据

- [MS-VBAL — On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a) 将 `GoTo -1` 纳入语法。
- [Microsoft Learn — On Error Statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement) 记录过程级错误处理策略、活动 handler 与调用者 handler 的传播规则。GoVBA 当前对 -1 的处理复用禁用并清理当前 handler 的执行路径；更细粒度的 Microsoft VBA 参考环境差分仍待补充。

## 提交与验收

- Parser：`44f7687cf7eac3f60fb4df3eb3646ea2330127ce`
- Parser test：`624e2ed6038030a3abf353934cf6b019a40a5e0c`
- Interpreter test：`a50a073f56c1c214b638521ce93a1883e4bea926`
- Go 1.23 Runs #6379 / #6381 均报告 failure，但 Jobs API 没有 steps 与 logs URL；无法判断失败发生在 checkout、setup-go、编译或测试阶段。没有本地 Go 工具链结果，不宣称 gofmt、go test、race 或 vet 通过。

---
## 2026-12-05 — Err.Raise default Source follows project identity

- `errState` now retains a `defaultSource` independent of the mutable public `Err.Source` property. New EvaluationContext instances default it to `GoVBA`; `SetProjectIdentity` updates it to the trimmed VBA project identity.
- `Err.Raise` now uses `defaultSource` only when the current `Err.Source` is empty. Existing non-empty Source values remain reusable when the optional argument is omitted/Missing; an explicitly supplied Empty still clears Source. `Err.Clear` clears public Err metadata but intentionally retains the project default.
- Added `TestErrRaiseUsesProjectIdentityWhenSourceIsNotAlreadySet` and `TestErrRaiseOptionalSourceReuseAndExplicitEmpty`; implementation commits: c61a477d889a6a1174d74a72b2b53c9a27e44e06 and 9921b1be7eb6e20df6ad2a14c64ad4c1a0c9eac2; tests: f0f760e4b9e4b0389278c550e6ebd3c950529335; Host Adapter contract docs: 99403684cda1214d1eae5ea87599d7e4e8d1204c.
- Semantics checked against Microsoft VBA Raise method and [MS-VBAL] Raise runtime semantics: omitted optional values reuse uncleared Err properties; when no prior Source exists, current project identity supplies the default. Explicit Empty remains a supplied value, not an omitted argument.
- Go workflow Run #6373 (ID 47458881406) for the implementation commit failed with no job steps or logs URL; diagnostics remain unavailable. The test-only and docs commits did not produce separately observable workflow runs. Do not claim Go 1.23 tests, race, vet, or formatting passed. Next: obtain a runner with usable logs and run gofmt -l ., go test ./..., go test -race ./..., and go vet ./....

---
## 2026-12-05 — End-to-end lease cleanup after transaction identity panic

- 在上一轮 identity callback panic 防御基础上，新增 TestHostProcedureReleasesLeaseWhenTransactionIdentityCallbackPanics：两个别名分别提供 Versioned Scalar 与 Lease，Lease provider 的 transaction identity callback panic 时，调用返回 HostArgumentCapabilityPanicError，errors.Is 保留原始 cause，已获取 Lease 仍被释放，且 Versioned Read/CAS 与 Host 写回均未发生。
- 新测试提交：b8d59732c64360eba3ca2446de2d8996a5c89d0f。Go 1.23 Run #6368（ID 47458261536）failure；Jobs API 仍返回 steps=null、logs_url=null，job logs 下载不可用。已请求重跑，但尚未取得可诊断日志。
- 本轮实现/测试/公开别名/契约文档分别见 0cc4fdfffcc7110699d9b6709fc8d1cf20b05d4f、ecfa651ce8fc75cc7e1957ed7222c806e3529dba、3a67e857e2a800b3d3832fe109940b3692e5e803、a38bc555a99313b45bbad9b1ded327642c9a938f；测试格式调整提交 63a7a03729e46fd2cc8a31e81a394843bd16b050。
- 尚未获得本地 Go 1.23 执行结果；不得标记 gofmt、go test、race 或 vet 通过。下一步优先拿到可诊断 Runner 日志，再验收本轮新测试及全量 Host ByRef 测试矩阵。

---
## 2026-12-05 — Contain Host identity capability callback panics

- 修复 ArgumentReferenceIdentity() 与 HostArgumentTransactionIdentity() 回调直接 panic 时逃逸解释器的问题。
- 新增 HostArgumentCapabilityPanicError，保留能力名称和原始 panic payload；当 payload 是 error 时支持 errors.Is / errors.As。普通 identity callback panic 在 Lease acquisition 前转换为返回错误；transaction identity callback panic 在 Lease 已获取后转换为返回错误，并由现有 defer 正常释放 Lease。
- transaction identity 配对校验改为返回 (bool, error)，两侧 callback 各采样一次；缺失能力/空身份/身份不匹配仍拒绝配对。
- 新增 TestHostArgumentIdentityCallbacksConvertPanicsToStructuredErrors，覆盖 identity 与 transaction identity 两种 panic、错误链和单次回调。
- 实现提交：0cc4fdfffcc7110699d9b6709fc8d1cf20b05d4f；测试提交：ecfa651ce8fc75cc7e1957ed7222c806e3529dba；公开错误别名：3a67e857e2a800b3d3832fe109940b3692e5e803；契约文档：a38bc555a99313b45bbad9b1ded327642c9a938f。
- Go 1.23 Run #6361（ID 47457926308）failure；Jobs API 没有 steps，job log 下载返回 404 BlobNotFound。未取得可诊断执行结果；本轮未标记测试通过。需要在可用 Go 1.23 runner 上执行 gofmt -l .、go test ./...、go test -race ./...、go vet ./...。

---
## 2026-12-05 — Invocation panic cause preserved through Lease cleanup wrapper

- 修复 `HostArgumentInvocationPanicError.Unwrap`：与 acquisition panic wrapper 一致，改为多错误 unwrap；当 invocation 期间的原始 panic payload 是 error 时，`errors.Is` / `errors.As` 可同时遍历原始 panic cause 与 Lease cleanup failure。
- 强化 `TestHostProcedurePreservesInvocationPanicAndLeaseReleaseFailure`：Host Read panic 使用 sentinel error，并断言原始 panic cause 和 release failure 均可由 `errors.Is` 找到，原有 typed cleanup error、WritesCommitted=false、Lease 归零及无写回断言继续保留。
- 更新 `docs/HOST_ADAPTER.md`，正式记录 Lease acquisition/release 回调契约、部分获取后的 cleanup 顺序、panic 错误包装、WritesCommitted 含义，以及 Lease 仅提供同一逻辑 location 的协作式互斥，不构成跨 location 全局原子事务。
- 实现提交：`2db10c6149dcf1df142f21c2dacc208e70d44808`；测试提交：`ce18757e05af375b128ca4e39cfac210d2c723b6`；契约文档提交：`6c02e34d7c592279c32976f98873def1e1de67b9`。
- 尚未取得本轮本地 Go 测试结果。CI 前序 run 持续 failure 且 job log endpoint 返回 404 BlobNotFound；本轮不宣称测试通过。
- 下一步：检查多错误 unwrap 在所有 panic wrapper 的一致性；补充 panic payload 为非 error 值时的可观测性测试；继续排查 CI failure 是否来自 runner/log storage 基础设施。

---

## 2026-12-05 — Lease acquisition panic cause is now discoverable

- 修复 `HostArgumentLeaseAcquirePanicError.Unwrap`：由只暴露 `CleanupError` 的单错误 unwrap 改为多错误 unwrap；当原始 panic payload 是 `error` 时，同时暴露原始 panic cause 与此前 Lease 清理错误。原始非 error panic payload 仍保留在 `Value` 字段中。
- 强化 `TestHostProcedurePreservesCleanupFailureWhenLeaseAcquirePanics`：原始 panic 改为 sentinel error，并同时断言 `errors.Is(panicErr, panicValue)` 与 `errors.Is(panicErr, cleanupFailure)` 成立。
- 实现提交：`e9322bb8d10bba05ebb3efe2f9350cc4d3a7dd65`；测试提交：`624c9cb422f4bbe547e5772ffe2ae083970eb01d`。
- 该修复补齐 acquisition panic 的错误链可观察性；仍保留原有 panic 传播语义，不把 Adapter acquisition panic 静默转换为普通调用错误。
- CI 尚未取得针对本轮代码的可用执行日志；未在本地运行 Go 测试，不能标记为通过。前序 Actions job 日志接口曾返回 404 BlobNotFound，继续单独追查。
- 下一步：检查 HostArgumentLeaseAcquirePanicError 多错误 unwrap 是否在所有调用边界（尤其是外层 invocation panic 包装）都可发现；继续审查 Host Adapter 契约文档中关于 panic/cleanup 的约定。

---

## 2026-12-05 — Partial lease cleanup panic cause verification

- 强化 `TestAcquireHostArgumentLeasesAggregatesPartialCleanupPanic`：部分 Lease 的 Acquire 返回 error 和 cleanup 函数；cleanup 函数现在以 sentinel error panic。测试不仅确认之前已获取的 Lease 仍按 LIFO 释放，还通过 `errors.Is` 验证该 panic cause 穿过 `callHostLeaseRelease`、`errors.Join` 和 `HostArgumentLeaseAcquireError.CleanupError` 保持可发现。
- 代码/测试提交：`f29402012c1a0f524569a109dd3e2e017f2abfa9`。
- CI 最新可见 Run #6139（ID `47444398122`）为 failure；Jobs API 只返回单个失败 job，`steps=null`、`logs_url=null`。尝试读取 job logs 返回 404 BlobNotFound，无法确定失败原因。未取得本地 Go 测试结果，不能声称测试通过。
- 当前判断：部分 cleanup panic 的实现路径已有测试覆盖；接下来优先定位 GitHub Actions 失败是否为 runner/日志基础设施问题，避免在没有证据时改动 CI workflow；同时继续审查 acquisition panic 的原始 panic payload 与已获取 Lease cleanup failure 的组合可观察性。

---

## 2026-12-05 — Lease release panic cleanup and error-chain preservation

- 新增 `TestHostProcedureContinuesReleasingLeasesAfterReleasePanic`：两个不同 Host location 均成功获取 Lease、执行 VBA 并提交写回；后获取的 Lease 在释放时 panic，断言释放仍按 LIFO 继续处理前一个 Lease、两个 held 计数归零、写回结果保留，并返回 `HostArgumentLeaseReleaseError` 且 `WritesCommitted=true`。
- 修复 `callHostLeaseRelease`：当 Lease release 回调 panic 的 payload 本身是 error 时，使用 `%w` 保留原始 cause，使调用方可用 `errors.Is` 检查；非 error payload 仍转换为描述性错误。
- 代码提交：测试 `88d27d9fb5e61123360dcbfd635356e280642c73`；实现修复 `912c2bfe7e0e77ae7507908b715c04975353d082`；强化 errors.Is 断言 `01dfadcac9bdff3c4b963d35890ddf70eea26d69`。
- CI：最新提交对应 Run #6138（ID `47444325463`）当前 queued；前序 Run #6137/#6136 failure。尚未获得本地 Go 测试结果，不能标记验收通过。
- 后续：继续核对跨类型别名解析边界；验证 Lease acquire 返回 error 同时返回部分 cleanup 函数且 cleanup panic 时，之前已获取 Lease 是否仍严格 LIFO 释放；检查 panic cause 的 errors.Is/errors.As 可观察性。

---

## 2026-12-05 — Reject Lease providers without transaction identity capability

- 新增数组负向测试 `TestHostProcedureRejectsArrayLeaseWithoutTransactionIdentityCapability`：Lease alias 不实现 `runtime.HostArgumentTransactionIdentity`，versioned array alias 声明事务身份；调用必须以 `ErrUnsupportedArgument` 拒绝，且拒绝前不执行数组 snapshot/CAS，Lease 必须释放。
- 新增标量负向测试 `TestHostProcedureRejectsScalarLeaseWithoutTransactionIdentityCapability`：Lease alias 缺少事务身份接口，而 versioned scalar alias 声明事务身份；调用必须拒绝，versioned provider 不得读取或 CAS，Host 值保持不变，Lease 释放。
- 两个测试分别提交：数组 `a48051ad6ddcb251707d32a273317554dfc718fc`；标量 `50bc271c17ad218ee13f5df03af8adb6cc92037a`。
- CI Runs #6131/#6132 仍为 failure；Jobs API 返回 `steps=null`、`logs_url=null`，无法确认具体失败步骤。尚无本地 Go 执行结果，因此测试验收未完成。
- 下一步：跨类型 transaction identity mismatch 组合矩阵，以及多 Lease release 错误的聚合边界检查。

---

## 2026-12-05 — Mixed Array + Scalar Lease/Versioned capability composition

- 新增 `TestHostProcedureCombinesArrayAndScalarLeasesInOneTransaction`（`internal/interpreter/host_procedure_versioned_array_test.go`）：一次 VBA 调用包含数组 Lease alias + versioned array alias，以及标量 Lease alias + versioned scalar alias；每组 alias 使用独立 ByRef identity，但都声明相同的非空 Host transaction identity。
- 成功路径断言数组和标量各自完成一次快照/CAS，标量选择了预期 versioned provider，两组 Lease 均在调用结束后释放，Host 数组元素和标量值均符合 VBA 计算结果。
- 该用例验证的是跨类型、多 ByRef location 的能力组合；当前实现对每个 ByRef identity 分别校验 Lease 与 Versioned provider 的 transaction identity，不把不同 location 强制合并为一个全局事务，也不声称跨 location 原子提交。
- 测试提交：`f19bd5fed02b864d921a9e90ff546537b6b9cd4d`。
- CI Run #6128（Go 1.23）报告 failure，但 Jobs API 仍返回 `steps=null` 且无日志 URL，无法区分 gofmt、go test、vet 或 runner 故障；本轮未获得本地测试执行环境，验收仍未确认。
- 后续：为该混合用例增加 Lease/Versioned transaction identity mismatch 的跨类型矩阵；补充 Lease 缺少 identity interface 的拒绝测试；继续审查多个 location 的 lease acquire/release 顺序与失败聚合。

---

## 2026-12-05 — Mixed versioned Array + Scalar ByRef commit/compensation

- 在 `internal/interpreter/host_procedure_versioned_array_test.go` 新增 `TestHostProcedureCommitsVersionedArrayAndScalarTogether`：同一 VBA 过程同时修改 versioned array 与 versioned scalar，分别断言数组快照/CAS 和标量 CAS 成功一次，Host 值均正确提交。
- 新增 `TestHostProcedureRollsBackVersionedArrayWhenLaterScalarCASConflicts`：数组先提交，后续标量 CAS 因外部更新发生冲突；解释器必须使用数组提交后返回的新 token 执行补偿，恢复数组值和 metadata，同时保留标量外部更新。
- 这组测试覆盖混合类型、多 location 的成功提交与部分提交回滚；不代表跨 location 原子事务，也不替代并发/race 验收。
- 最新测试提交：`b08100a97f81a8a186257e55d7cb5361b4399725`（测试体与 fixture 参数名修正：`607f3032530fd886a0f471539f8d97d51852d285`；初始测试：`e3afe98fd60ae8dd0408af54fa08f7398605e535`）。
- CI Run #6123（commit `e3afe98`）以及随后 #6124（commit `b08100a`）报告 failure；Jobs API 返回 `steps=null`，日志下载返回 BlobNotFound。当前无法确认失败发生于 gofmt、go test、go vet 或 runner/日志服务阶段；本地也未能执行测试，因此不得标记验收通过。
- 下一步：为混合提交增加 Lease + 共同 transaction identity 组合测试；补充缺失 transaction identity interface 的负向覆盖；继续处理多 location 回滚失败与 lease release 错误聚合。

---

## 2026-12-05 — Host Lease acquisition panic 的清理错误保留

- [x] 新增 `HostArgumentLeaseAcquirePanicError`，保留 Adapter 原始 panic 值、触发 panic 的 location key，以及此前已获取 Lease 的清理错误。
- [x] Lease acquisition panic 时仍按逆序释放已获取 Lease；清理失败不再被丢弃。
- [x] 增加回归测试：第二个 location acquisition panic，第一个 location release 同时失败；验证 panic 原值、location、清理错误、释放顺序和零 Host 写回。
- [ ] 评估调用方对 panic 值类型的兼容约束；当前由原始 panic 改为包装类型，原始值保存在 `Value`。
- 生产提交：`b695817`；测试提交：`4f4d80d`。尚未执行本地 gofmt/test/race/vet。

---

## 2026-12-05 — Host Lease acquisition 与前序清理错误分类

- [x] 新增 `HostArgumentLeaseAcquireError`，区分当前 location 的获取失败与此前已获取 Lease 的清理失败。
- [x] 使用多错误 Unwrap 保留 acquisition cause 和 cleanup cause，支持 `errors.Is` / `errors.As`。
- [ ] 覆盖 Lease acquisition panic 后清理失败的可诊断错误语义；当前 panic 仍向上传播，清理错误不能替代原 panic。
- 测试覆盖：第二个 location 获取失败、首个 location 的 release 同时失败。
- 生产提交：`413b012`；测试提交：`440a1c4`。尚未获得可诊断 CI 日志，未执行本地 Go 验收。

---

## 2026-12-05 — Host ByRef 写回、补偿与 Lease 释放的联合错误

- [x] 增加多 Host location 场景：前一位置提交成功，后一位置写回失败，逆序补偿也失败，同时多个 Lease release 返回错误。
- [x] 验证调用方可通过 `errors.As` 同时发现 `HostArgumentWriteError` 与 `HostArgumentLeaseReleaseError`。
- [x] 验证 `errors.Is` 可分别发现主写回错误、每个补偿错误和每个 Lease release 错误。
- [x] 验证部分提交失败时 `WritesCommitted=false`，且所有 Lease release callback 均已执行。
- [ ] 继续定义 Host Adapter 对 release callback 返回错误后的资源隔离、重试与恢复契约。

测试提交：`368b616`。尚未获得可诊断 CI 日志；未执行本地 gofmt/test/race/vet。

---

## 2026-12-05 — Host ByRef Lease Release 结果分类

- [x] 为 lease release 错误提供独立类型 `HostArgumentLeaseReleaseError`，保留原始错误链。
- [x] 明确区分 Host 写回已提交后释放失败，与 VBA 执行/写回前释放失败；增加两种阶段的回归测试。
- [ ] 增加多个 Host location 中部分写回成功、后续失败、lease release 同时失败的聚合错误测试。
- [ ] 评估 release 失败是否需要 Host Adapter 恢复/隔离协议，以及如何报告仍被锁定的资源。

代码提交：`cf09586`；测试提交：`9000ffe`、`08fb1e4`。本轮未获得可诊断 CI 日志，测试尚未执行验收。

---

## 2026-12-05 — Host Array 别名声明预检补强

- [x] 同一 Host 数组被不同 VBA 声明别名引用时，逐个验证所有参数声明。
- [x] 为每个输入槽返回独立的元数据副本，避免调用方修改快照时产生交叉污染。
- [ ] 增加完整 Host 调用测试，证明声明预检失败时 Host Read/Write 均为零。
- [ ] 验证多个数组参数的写回失败、回滚与错误聚合。

测试提交：`016a53d`。CI Run #5631 无步骤日志，已请求重跑；尚无可确认的 Go 测试结果。

---

## 2026-12-05 — Host Array 元数据预检快照

- [x] 抽取 Host Array metadata preflight，集中完成参数元数据采样与声明验证。
- [x] 相同非空 storage identity 的 wrapper 共享一次元数据快照。
- [x] identity mismatch 在元数据采样前拒绝。
- [x] identity-less wrapper 保持逐个采样的兼容行为。
- [ ] 增加端到端 Host 调用测试：元数据冲突时 Host Read/Write 均为零；元数据一致时底层数组仅 Read 一次。
- [ ] 覆盖多参数数组写回失败、回滚及错误聚合。

代码提交：`9c31743`、`9a21717`、`3ecc440`。尚无可确认的 Go CI 结果。

---

## 2026-12-05 — Automation ByRef 快照失败与 Handler 失败隔离

- 新增 `TestAutomationEventByRefSnapshotFailurePreventsAllWrites`（代码提交 `0ab6db8`）：第二个参数读取快照失败时，验证第一个参数也没有被写入，且底层引用保持原值。当前实现先完成全部快照，再进入写入阶段，此测试将其固定为回归约束。
- 新增 `TestAutomationEventByRefHandlerFailureDoesNotWriteBack`（代码提交 `0ab6db8`）：VBA WithEvents Handler 执行 `Err.Raise` 失败后，宿主 ByRef 引用保持原值，确认失败 Handler 不会进入写回阶段。
- 本轮只增加测试，没有改变生产逻辑；生产代码已有“快照阶段任一 Read 失败立即返回”和“invokeNamedProcedure 失败立即返回”的顺序保护。
- 尚未本地执行 Go 测试；CI 待检查。

---

## 2026-12-05 — Automation ByRef 别名顺序与回滚错误链

- 生产修复（`4bf9076`）：当 Automation ByRef 写回失败且回滚也失败时，改用 `errors.Join` 同时包装原始写回错误与回滚错误。调用方现在可分别通过 `errors.Is` 识别两类底层错误，而不只是从错误字符串中看到回滚信息。
- 新增测试（`11b5b83`）：`TestAutomationEventByRefAliasedArgumentsUseParameterOrder` 固定同一引用被两个参数别名引用时按参数声明顺序写入，成功情况下后一个参数的值 22 成为最终值。
- 新增测试（`11b5b83`）：`TestAutomationEventByRefRollbackErrorRemainsDiscoverable` 验证第二次写入失败且回滚也失败时，`errors.Is` 能分别发现写入错误和回滚错误。
- 之前已有别名回滚测试覆盖：第二次写入失败但回滚成功时，共享引用恢复到最初值。以上行为是当前 GoVBA 写回策略的明确约定，不宣称所有第三方 COM Server 都必然采用相同的内部参数别名语义。
- 本轮已复核生产代码和测试 diff；未在本地执行 Go 测试。CI 结果待检查。

---

## 2026-12-05 — Automation ByRef 别名参数回滚

- 新增 `TestAutomationEventByRefAliasedArgumentsRollbackToOriginalValue`（代码提交 `0d8ff26`）：两个 Automation 事件参数指向同一个 DispatchReference，第二次写入注入失败；验证回滚后共享引用恢复为最初的值 10。
- 该用例覆盖普通多参数回滚之外的别名边界：参数引用可能重合，不能假设每个 ByRef 参数都对应独立存储单元。
- 本轮只增加回归测试，未改写回算法；已复核代码 diff，尚未本地执行 Go 测试。现有算法按参数顺序提交写回，并在失败时逆序尝试回滚；本测试将验证这一策略对别名引用的表现。
- 后续还需明确成功写回时同一引用出现多次的最终值规则，并覆盖 rollback 本身失败时错误信息是否同时保留原始写回错误与回滚错误。
- CI 验收待跟进；无 steps/logs 的失败不能当作测试结果。

---

## 2026-12-05 — 事件订阅者参数隔离

- 新增 `TestRaiseEventGivesEachSubscriberIndependentArgumentValues`（代码提交 `3afd8e5`）：第一个宿主订阅者替换收到的参数切片元素，第二个订阅者仍必须观察到原始事件值 41。
- 该测试固定 `executeRaiseEvent` 对每个回调分别 Clone 参数 Variant 的隔离约束，避免订阅者通过修改参数切片污染后续回调。与 Automation ByRef 写回不同，此处验证的是普通事件分发的 ByVal/值隔离。
- 本轮仅增加测试，未改生产代码；已复核 diff，尚未本地执行 Go 测试。
- CI 验收待跟进；若无可诊断 job steps/logs，不得视为通过。

---

## 2026-12-05 — 多个 WithEvents 订阅者的局部错误恢复

- 新增 `TestWithEventsLocalHandlerRecoveryDoesNotStopNextSubscriber`（代码提交 `8a71481`）：同一事件源依次绑定两个真实 VBA WithEvents 接收者。第一个接收者通过 `On Error GoTo Failed` 捕获并恢复错误 779，随后继续处理事件参数；第二个接收者仍须收到同一次事件。
- 断言覆盖第一接收者的后续语句、捕获的 Err.Number=779，以及第二接收者收到的参数值 41。该场景区别于“回调返回 nil”的宿主层测试，直接经过 VBA Handler 与事件订阅链路。
- 本轮只增加集成回归测试，未改动生产运行时代码；已复核 GitHub commit diff，尚未在本地执行 Go 测试。
- 后续 CI 需要确认该测试可编译、可运行；若通过，再补充两个接收者先后顺序及未处理错误阻断的对照场景。既有 `TestRaiseEventPropagatesHandlerErrorAndStopsCurrentDispatch` 已覆盖宿主订阅者未处理错误时停止分发。
- 当前尚未观察到该提交的 push workflow run，不得标记验收通过。

---

## 2026-12-04 — Host ByRef 同一引用身份的声明类型预检

- invokeNamedProcedure 在读取 Host ArgumentReference 之前，对具有相同非空 ArgumentReferenceIdentity 的 ByRef 参数执行声明类型预检。
- 在 Host Adapter 没有提供静态存储类型元数据的现状下，同一物理引用仅允许由声明类型签名一致的 ByRef 形参共享；Long/Double、Long/Variant、Object/Variant、标量/数组等冲突在 Read/Write 之前 fail closed。不会根据当前 Variant 值推断存储类型。
- 类型签名包含类型名、Object/Variant 标记、数组形状和固定长度字符串标记。固定长度字符串表达式当前未做常量归一化，后续需要补充长度一致性处理；UDT/Enum 跨 Project 声明身份也仍需加强，不能把本轮视为完整的 VBA 类型兼容矩阵。
- 新增 TestHostByRefAliasRejectsIncompatibleDeclaredTypesBeforeReading，覆盖 Long/Double、Long/Variant、Long/数组、Object/Variant；断言错误发生前 Host 引用 Read/Write 均为 0，原值不变。已有同类型 Long 别名测试继续覆盖兼容路径。
- Runtime API 文档明确 ArgumentReferenceIdentity 只声明身份，不声明 Host 静态类型；同身份别名必须满足解释器声明类型预检。代码提交：5b18ac8、d123d60、6f78843、e481202、947e072。
- 本轮尚未取得 CI workflow run；没有本地 Go 工具链执行结果，不宣称 gofmt、定向测试、go test ./... 或 go vet ./... 通过。
- 当前任务清单统计：533/903（59.0%），仅代表登记任务完成率。

---

# 2026-12-04 A → B → C Project Reference UDT identity

- 新增 `TestReferencedUDTGraphImportPreservesIdentityAcrossProjectReferenceChain`。
- 构造 First Consumer → Second Library → Third Library 的引用链：Second 导出的 `EnvelopeRecord` 字段使用 Third 导出的 `LeafRecord`。
- 从 First 只通过 Second 的直接引用导入 `EnvelopeRecord`，验证导入器递归解析 Second 自己的引用图，并保留 Envelope 与 Leaf 各自所属 Project 的身份。
- 注册模块后执行 `item.Leaf.Value = 137`，验证嵌套 UDT 字段实际可写且身份和值均正确。
- 代码提交：`f50f82e`。
- 之前跨 Project 同名类型冲突与回滚测试：`26f4597`。
- 未执行本地 gofmt、`go test ./...`、`go vet ./...`；测试尚未验收。
- 下一步：补充同名 UDT 在引用链不同层级出现时的遮蔽/绑定测试，检查 resolver 的声明作用域规则；随后继续排查 CI 快速失败。

---

# 2026-12-04 跨 Project 同名 Public UDT 冲突回滚

- 新增 `TestReferencedPublicUDTImportRejectsSameNameFromDifferentProjectsAtomically`。
- 构造两个独立 Project，各自导出同名 Public `SharedRecord`；第二个类型还依赖 `ExtraRecord`。
- 先导入第一个 Project 的 UDT，再尝试导入第二个 Project 的同名 UDT。
- 验证冲突被拒绝，原声明指针与 Project Identity 保持不变，并且第二个导入过程中暂存的 `ExtraRecord` 不会泄漏到 EvaluationContext。
- 代码提交：`3575a98`（测试初版）；`26f4597`（加强为含嵌套依赖的回滚验证）。
- 本轮未执行本地 gofmt、`go test ./...`、`go vet ./...`；测试尚未验收。
- 下一步：继续覆盖不同 Project 同名 UDT 的限定解析和引用链路，随后跟进 CI 的快速失败及 Annotation。

---

# 2026-12-04 CI 复查补记

- `d12200c` 对应 Run `47326967781` 已结束，结论 failure。
- Job `145020495390` 在约一秒内结束，`steps` 为空，`logs_url` 为空；Check Run 有 1 条 annotation，但当前 GitHub fetch 通道不能读取 annotation 端点。
- 该结果不能证明新增测试编译失败或通过；仍无法定位失败阶段。
- 暂无本地 Go 测试执行结果，代码仍未验收。

---

# 2026-12-04 Project Reference Public UDT Variant Property Get

- 新增 `TestReferencedPublicUDTVariantPropertyGetSharesImportedDeclaration`。
- 测试从独立 Library Project 导入 Public `SharedRecord`，由 Class Module 通过 Variant Property Let 保存数组，再通过 Variant Property Get 返回给另一个标准模块。
- 验证目标数组可成功接收，元素身份仍等于源 Library Project 的 `SharedRecord` 声明身份，并验证数组下界和字段值。
- 代码提交：`d12200c`。
- 对应 Actions Run `47326967781` 在记录时 queued，尚未验收。
- 本环境未执行本地 gofmt、`go test ./...`、`go vet ./...`；不宣称测试通过。
- 下一步：补两个不同引用 Project 各自声明同名 Public UDT 时的 resolver/import 身份隔离与冲突行为测试；继续跟进 Actions 无 steps/logs 的快速失败。

---

# 2026-12-04 UDT 数组类型不匹配的目标原子性

- 扩展 `udt_cross_module_identity_test.go` 中 Variant Function 和 Variant Property Get 的 foreign UDT 数组拒绝测试。
- 不再只验证目标数组未分配时拒绝赋值；现在先分配目标数组并写入哨兵值，再执行同名异声明 UDT 数组赋值。
- 两条路径均断言返回 `ErrUDTTypeMismatch`，且目标数组仍保持原分配状态、原下界/元素及哨兵字段值。
- 代码提交：`29c8fbc`。
- 对应 Actions Run `47326479950` 在检查时仍 queued；尚无测试验收结果。
- 本环境未执行本地 gofmt、`go test ./...`、`go vet ./...`；不宣称测试通过。
- 下一步：跟进本次 CI；继续补跨 Project Reference 的 Public 同名 UDT 声明隔离与 Variant 数组传递测试，并检查类型导入/引用解析边界。

---

# GoVBA 开发任务与实施大纲

> 本文是任务分解基准。任务状态以 `docs/DEVELOPMENT_STATUS.md` 为准；本文件记录范围、依赖和验收条件。
> 每轮开发执行规则与进度统计口径见 `docs/DEVELOPMENT_RULES.md`；每轮结束必须更新状态、计划并汇报累计进度。

## 1. 项目目标

使用 Go 从零构建独立的 VBA 语言实现，采用解释执行路线，逐步实现 VBA 的词法、语法、语义、运行时和对象模型能力。最终通过 Host Adapter 与外部宿主环境集成。

目标是**可验证的行为兼容**，而不是仅能解析 VBA 代码。兼容范围必须分层说明，不得将未经验证的行为标记为兼容。

## 2. 范围与边界

### 纳入范围
- VBA 项目、模块及源文件加载
- Lexer、Parser、AST 与语法诊断
- 符号表、作用域、名称解析和语义检查
- 解释器与执行上下文
- Variant 值系统、类型转换、变量存储和 ByRef
- 数组、过程、属性、类、接口和事件等语言能力
- VBA 错误处理与 Err 运行时对象
- 内置函数、常量和基础运行时对象
- Host Adapter 协议、能力控制和安全边界
- 自动化测试、差异测试、回归测试及兼容性文档

### 明确不纳入语言核心
- Excel 工作表、单元格、公式计算引擎
- Word 文档对象模型及排版引擎
- PowerPoint 演示文稿对象模型
- PDF、Office 文件格式解析与渲染
- 对 Office 应用程序本身的完整重实现

上述功能由独立宿主或既有 Office 内核提供，GoVBA 只定义稳定的对象访问与调用协议。

## 3. 工作包与任务

### P0 — 工程基础与规范梳理
- [x] P0-01 建立 Go module、目录布局和基础构建约定
- [x] P0-02 建立开发计划、状态、路线图和决策记录
- [ ] P0-03 梳理 VBA 语言子集、语法特性与版本边界
- [ ] P0-04 建立测试分层、用例格式和兼容性证据规则
- [x] P0-05 建立 CI、格式化、静态检查和基础测试入口
**验收：** 新环境可按文档构建和运行测试；语言范围、状态口径和工程约定明确。

### P1 — 源码模型、词法分析与语法分析
- [x] P1-01 定义源码位置、诊断、Token 类型
- [ ] P1-02 实现 Lexer：标识符、关键字、字面量、运算符、注释和换行（新增独立 Hash token，区分文件号标记与同一物理行内闭合的日期字面量；完整词法兼容仍待完成）
- [ ] P1-03 处理 VBA 续行、行号、语句分隔符和编译指令的词法边界（已有初步实现，边界测试与语义验证进行中）
- [ ] P1-04 定义 AST 与节点位置信息（基础节点模型已提交，完整性与 CI 验收中）
- [ ] P1-05 实现表达式解析与运算符优先级（Pratt Parser 初始子集已提交；完整覆盖与兼容性验证仍在进行）
- [ ] P1-06 实现声明、过程、控制流及模块级语法（新增 Open/Close 文件语句 AST、Parser 和 Executor 首版；Print #、Write #、Input #、Line Input #、Get、Put 待实现）（已提交赋值/表达式语句、If、标签、GoTo、Exit 及 Sub/Function/Property 声明的初始解析子集；已增加 Dim/Static/Const、数组边界、Option 与 Module 汇总入口初始实现；Enum 与 Type 声明已有初始语法解析；事件绑定、完整模块语义和更多控制流待实现；RaiseEvent、For/For Each、Do...Loop、While...Wend、Select Case、With...End With 语句已有初始语法解析；Attribute 已有初始语法解析；Declare Function/Sub 与 Event 声明已有初始语法解析）
- [x] P1-07 建立语法错误恢复和诊断测试（已完成：语句/块级恢复、跨控制结构与同类嵌套策略、换行/冒号同步、AST Span、Parser 诊断契约与编号常量化均有 CI 验证）
**验收：** 词法与语法测试覆盖已声明范围；错误输入有定位明确的诊断；不以“解析成功”宣称运行时兼容。

### P2 — 语义分析与执行骨架
- [ ] P2-01-LOAD-02 提供 semantic 层项目级 validated loading API：统一源码集合、FS 与 VBP 三条入口，完整解析/索引后执行 ValidateProjectSemantics；语义失败不得发布 Project，保留分析诊断（首版代码与测试已提交，CI 验收待完成）
- [ ] P2-01-LOAD-01 工程源码装载闭环（已实现内存源码集合原子装载、fs.FS 文件装载、递归目录发现、VBP Manifest 解析及 LoadVBP；按声明顺序装载 Module/Class，保留设计器资源元数据；Reference 已支持原始值保留、GUID/版本/LCID/路径/描述提取及 Project.Reference 登记；Windows 代码页解码、.frm 设计器/代码分离、引用绑定与类型库加载待实现）
- [x] P2-01 定义模块、过程、类等项目模型（已完成：独立 project 容器层、模块索引、过程索引、类模块视图与项目引用均有测试）
- [ ] P2-02 实现符号表、作用域和名称解析（进行中：Scope/Symbol、Project 声明映射、模块/过程/UDT 作用域、大小写不敏感查找、Property 访问器组、限定模块成员查找、表达式与语句树引用收集已通过 CI；已补充过程体 Dim/Static/Const 的 AST 节点、解析及递归符号收集，并保留 Static 局部变量标志；已新增 Access/ModuleName 符号元数据、显式 Public/Global 标准模块导出、Private 隔离、限定模块查找和公开同名歧义检测（格式修复后的 gofmt、go test、go vet 均通过）；已新增 EffectiveAccess：模块变量/常量默认 Private，过程默认 Public，并将有效访问级别写入所有模块声明符号；新增 SEM008 检查 Friend 仅能用于类/窗体模块过程，SEM009 检查类/窗体模块常量必须 Private；类实例成员查找与标准模块跨模块解析使用有效访问级别。Option Private Module 已纳入 ModuleOptions 并产生独立配置值，SEM011 校验配置语法；属性 Get/Let/Set 访问级别一致性已增加 SEM010 初步检查。项目引用模型新增已加载项目 Target 指针和别名查找；跨项目导出视图初版已实现 Public/Global、标准模块和 Option Private Module 过滤；已新增 ProjectReferenceResolver：按 References 顺序解析未限定名称、提供 alias.module.member 查询 API，并将唯一导出导入每个模块的查找链；AnalyzeProjectSemantics 已接入导入作用域，引用别名已进入语义作用域。剩余：完善引用优先级/声明类别的兼容性证据，并实现 Type Library 引用加载；事件过程自动 Private 仍待实现）
- [ ] P2-02-REF-01 建立已加载 Project 引用图与别名索引（已实现基础模型；跨项目符号导入和可见性过滤待实现）
- [x] P2-02-REF-02 建立跨项目导出视图与 Option Private Module 过滤（初版；类别边界仍需兼容性验证）
- [ ] P2-02-REF-03 实现引用优先级、限定项目名解析及同名歧义诊断（初版 resolver/API 与引用顺序优先级已实现；AST 限定链绑定与源位置诊断已初步实现（SEM012/SEM013）；未限定导入歧义源位置诊断已实现（SEM013））
- [ ] P2-02-TLIB-01 建立 Type Library Provider 与 Project 加载（已实现 typelib.Identity/Library/Type/Member/Parameter 模型、结构校验、大小写不敏感查询、Provider/Registry，以及 Project.ResolveTypeLibraries 的引用顺序、去重、身份校验和原子发布；真实 OLE/注册表/文件 Provider 待实现；已将类型库类型、枚举成员、库级常量及方法/属性签名元数据导入 Semantic Scope，并按类型库声明顺序处理同名类型）
- [ ] P2-03 实现 Option Explicit、Option Compare、Option Base 的模块语义（已新增 ModuleOptions 与模块/项目选项分析入口，覆盖默认值、Binary/Text/Database、Base 0/1 和选项诊断；已增加基于引用绑定的 Option Explicit 未声明标识符诊断入口（SEM007），并新增项目级 AnalyzeProjectSemantics 集成入口；建立独立的 VBA 内置名称作用域，覆盖常用基础类型、常量和内置函数名称；分析过程体、模块声明表达式、参数默认值和数组边界中的词法引用。该工作包仍未完成：内置目录不完整、加载项目的唯一导出已接入模块名称查找；限定成员链绑定已初步实现并产生 SEM012/SEM013；未限定导入歧义已产生 SEM013 源位置诊断；Type Library 的 host-neutral 数据模型、Provider 与 Project 级事务加载已完成首版；类型库类型/成员的完整表达式绑定、DISPID 调度与真实 COM 调用仍未完成，Option Compare/Option Base 尚未接入字符串比较和数组分配运行路径）
- [ ] P2-04-PROJECT-BOOTSTRAP 从已验证 Project 构建 EvaluationContext：保持 Project Identity、模块顺序/Option 与 VBA Project Reference 运行时别名；语义失败不发布上下文（首版 API/测试已提交；引用图只读预检、延后 coordinator 绑定、引用别名大小写冲突拒绝、已标识运行时上下文与 Project Reference Target 的 Project Identity 一致性校验均已实现；跨项目 Enum/UDT/Class 首版自动装配已接入：Enum 保留原项目身份并按引用顺序解析，UDT 递归依赖图导入已实现；显式 VB_Exposed Class Module 可作为类型导出并自动注册，保留拥有项目身份，递归装配同项目 Implements 契约；项目启动已显式注册本地 Class Modules；Class 字段/方法签名/局部声明依赖已扩展为递归扫描，能继续导入引用项目中的 Enum/UDT/Class；跨项目 Class Implements 依赖图已支持递归收集与统一拓扑注册，注册时保留各 Class 的 Project Identity；已增加按 Project Identity + ClassName 索引的 Class Registry，以及显式身份注册/查找/构造 API；传统名称索引仍是主路径，跨项目同名 Class 目前明确拒绝注册，尚未支持并存；对象实例现暴露 VBATypeIdentity/VBAProjectIdentity，Set 赋值支持身份精确校验；身份化 Class 构造已直接使用 classDefinition，不再依赖名称索引；标准模块变量/过程参数/返回值的身份声明传播、ByRef 兼容性和语义绑定仍待完善；New 表达式身份绑定及成员访问身份化仍待完善；跨项目引用环策略与多层间接 UDT 图继续完善；跨多层间接引用 UDT 图继续完善；CI Runner 仍无 steps/logs，待本地或有效 Runner 验收）
- [ ] P2-04 实现执行上下文、调用栈和作用域生命周期（首版已建立模块选项与过程变量环境的 EvaluationContext；调用栈、过程/模块/全局多级作用域及生命周期隔离待实现）
- [ ] P2-05 实现表达式求值及基本语句执行（表达式 evaluator 已接入；支持标识符赋值、表达式语句、嵌套 Block，以及 LocalDeclarationStatement 中标量 Dim/Const 的首版执行；基础标量类型默认值和赋值转换已接入；数组、Static 跨调用生命周期、用户类型初始化、块级 If/ElseIf/Else 已接入执行，循环及完整 Let/Set 默认成员语义待实现）
- [ ] P2-06 建立解释器诊断与运行时错误模型
**验收：** 可执行受支持的最小程序；作用域、名称解析和模块选项有独立测试。

### P3 — VBA 值系统与类型语义

- [x] P3-00 建立声明类型名称解析第一阶段；已提供 Enum 成员/UDT 字段查询 API；P2-02 Property Get/Let/Set 基础签名检查（SEM017–SEM019）已实现；补充 Enum 成员和 UDT 字段查询 API（尚未接入一般 MemberExpression 绑定）（Intrinsic/Variant/Object/Enum/UDT/Class、模块可见性、加载项目引用类型和 SEM014–SEM016；不包含完整表达式类型推导）

- [ ] P3-01 设计 Variant 与明确的子类型表示（部分完成：首版 tagged value 模型、特殊值标签、标量子类型、Decimal/Array/UDT 存储与受检访问已实现；run `46338323300` 的 gofmt、`go test ./...`、`go vet ./...` 通过；隐式转换、完整 Decimal/Date 语义、数组维度及对象比较仍未实现）
- [ ] P3-02 区分 Empty、Null、Nothing、Error 和普通值（首批显式转换边界已实现：Empty 的零值转换、Null 错误 94、Nothing 错误 91、Error 当前映射错误 13；完整表达式传播语义仍待实现）
- [ ] P3-03 实现数值、字符串、布尔值及日期等转换规则（初始 Convert 原语已支持数值/字符串/布尔值部分转换、整数中点舍入到偶数、Currency 缩放与边界检查、Decimal 精确输入；已新增 OLE Automation Date 序列双向转换与 CDate 初始入口（支持数值、Empty 和严格 ISO 日期/时间子集，负数序列、毫秒精度及 civil-time 时区策略有测试）；区域设置、日期字符串格式化和完整 VBA 转换边界仍未实现；已暴露 CBool/CByte/CInt/CLng/CLngLng/CLngPtr/CSng/CDbl/CCur/CDec/CStr 初始入口）
- [ ] P3-04 评估并实现 Currency、Decimal、Date 等专用表示（Decimal 初始数值 envelope 已实现：96-bit 最大系数、scale 28、midpoint-to-even 舍入和溢出测试；VBA 差分验证及算术运算仍待完成）
- [ ] P3-05 实现变量声明、常量、默认值和类型约束（已接入局部标量 Dim/Const、模块级变量/常量独立环境、基础类型默认值及赋值转换；同一 EvaluationContext 内支持 Public/Global 模块变量和常量的唯一名称无限定解析、重名歧义检查及 Private 边界；已实现过程级 Static 局部变量和 Static Sub/Function 的局部变量持久化（模块过程按 moduleRuntime、类方法按类实例保存）；跨 Project 导出、UDT/Enum/Class 类型和完整类型语义仍待实现）
- [ ] P3-06 实现 ByRef/ByVal、可选参数和参数默认值（已覆盖具名 UDT ByVal 数组隔离、混合 ByVal/ByRef 同一 UDT 实参、两层 ByVal UDT 转发；参数错误原子性与 Office 差分仍待完成）（已补充 ByVal 具名 UDT 参数的嵌套数组隔离测试；完整参数模式、错误路径与 Office 差分仍待完成）（已覆盖额外括号强制 ByVal、Variant 多维数组副本隔离、UDT/数组复合值 Clone；解释器级新增 ByVal UDT 标量隔离与嵌套 Host Object 身份共享测试；完整类型/数组边界及 Windows Office VBA 差分仍待完成）
- [ ] P3-06-ARG-ORDER 补齐过程参数求值顺序与绑定失败原子性的源码级回归；覆盖命名参数重排、未知名称、重复名称、命名参数后跟位置参数，并在 Go CI 与 Windows Office VBA 差分环境中验收
- [ ] P3-07-CLASS-ARG-PLAN 类模块 Sub/Function/Property Get 调用统一复用过程参数绑定计划；覆盖命名参数重排、ByRef、Optional、ParamArray、非法参数零副作用
- [ ] P3-08-EXT-ARG-PREFLIGHT 外部 Type Library 调用在实参求值前复用 semantic.BoundExternalMember.BindArguments 完成命名/位置/重复/Optional/ParamArray 结构预检，并覆盖无副作用失败
- [ ] P3-09-EXT-SOURCE-MAP 外部 Automation 参数规划直接返回源码实参到形参槽位映射，解释器按源码顺序求值时只消费映射，不再维护第二套 byName/visible/nextPositional
- [ ] P3-10-EXT-DIRECT-SLOTS 外部 Automation 方法与 Property Get 从统一语义计划直接构造最终参数槽位并 Dispatch，避免求值后再次 BindArguments；保留源码顺序、副作用顺序、ByRef 引用和 ParamArray 顺序
- [ ] P3-11-EXT-SETTER-ONEPLAN Property Put/PutRef 将索引实参与 RHS 合并成同一语义绑定计划，按源码顺序求值索引、填充预先求值的 RHS，直接 Dispatch；覆盖 Optional Missing、ByRef 索引、命名参数及 ParamArray 拒绝
- [ ] P3-12-EXT-ASSIGN-EVAL-ORDER 外部索引属性赋值先完成接收对象/索引实参绑定与求值，再求值 RHS；非法签名在两类表达式求值前失败，并覆盖默认成员与显式成员
- [ ] P3-13-EXT-SETTER-ATOMICITY 为外部默认/显式索引属性 Setter 增加参数结构预检原子性测试，覆盖未知命名参数、命名参数后位置参数、重复命名参数；确认索引表达式与 RHS 均不求值、宿主不 Dispatch
- [ ] P3-07 实现数组维度、上下界、动态数组及 ReDim/Preserve（已实现过程局部与模块级固定/动态数组、多维上下界、ReDim、受限 ReDim Preserve、Erase、Array/LBound/UBound 和元素类型/Let/Set 语义；完整 VBA 数组函数、SAFEARRAY/宿主数组互操作仍待实现；类字段数组已支持实例隔离、固定/动态、多维、类内 ReDim/Erase 和 Public 索引访问/ByRef 回写）
**验收：** 值和转换规则有边界测试；ByRef 修改行为可验证；数组上下界及维度语义有测试。

### P4 — 过程、控制流与错误处理
- [ ] P4-01 实现 Sub、Function 和返回值语义
- [ ] P4-01-HOST-OPTIONAL 修复宿主 InvokePublicProcedure 省略 Optional 默认值的声明模块作用域；覆盖同名调用环境变量遮蔽回归（代码与测试已提交，CI Runner 验收待恢复）（已实现模块注册、模块变量环境及过程所属模块绑定；调用时继承所属模块变量和 Option，支持 CallExpression、隔离调用帧、ByVal/ByRef、Optional、命名参数、ParamArray、Function 同名结果变量、Exit Sub/Function 与递归。已支持 ModuleName.Procedure 限定调用、有名模块同名过程隔离及 Private 过程跨模块拒绝；模块成员支持 ModuleName.PublicVariable/Constant/Array 限定访问；唯一 Public/Global 模块变量还可无限定读取、赋值、下标访问和 ByRef，重名时返回 ErrAmbiguousIdentifier，局部/当前模块变量优先。仍缺少模块级 Property、UDT/Enum 限定成员、跨 Project 导出及完整 VBA 兼容性；类成员源码调用与宿主 InvokeMember 现均支持 Optional 默认值和 ParamArray（宿主 API 仅提供位置参数，不含命名参数/ByRef 左值），待 Go 1.23 CI 验收）
- [ ] P4-02 实现 Property Get/Let/Set（Optional 索引参数省略调用已有首个端到端用例；Getter ParamArray、命名索引、显式 Missing、ByRef 与 Office 差分仍待完成）
- [ ] P4-03 实现 If、Select Case、循环及过程退出语句
- [x] P4-03-SELECT-CASE-LIST-RECOVERY 修复 Select Case 测试列表中空项目恢复：连续逗号/缺失项后仍保留后续合法 Case 测试；补充解析器 AST/诊断及解释器惰性求值测试。（块级 If/ElseIf/Else、Select Case、For...Next、Do...Loop、While...Wend 已接入执行首版；For Each 已支持 Variant 一维数组迭代及 Exit For，Collection/宿主枚举器、多维数组和过程级退出待实现）
- [ ] P4-04 实现 On Error、Resume、Resume Next 和错误传播（已实现 On Error Resume Next、On Error GoTo 0、On Error GoTo label；现已支持 Resume 原语句重试、Resume Next 继续及 Resume label 跳转。处理程序状态在过程调用期间隔离；跨过程 Resume 和完整错误传播语义仍待实现；Err 对象首版已实现）
- [ ] P4-05 实现 Err 对象及错误编号、描述和清除行为（已实现 EvaluationContext 级 Err.Number/Description/Source 读写、Err.Raise、Err.Clear；Raise 支持 1–3 个位置参数并返回带编号/来源的 RuntimeError；运行时错误映射首版覆盖 Type mismatch/Object not set 与除零（11），其他错误暂映射为 5；完整错误号目录及宿主错误策略仍待实现；HelpFile/HelpContext 已实现，LastDllError 当前为无 DLL 子系统的只读 0）
- [ ] P4-06 实现递归、调用栈和过程级状态隔离（已建立父子 Environment 并接入过程调用帧；递归与局部遮蔽有测试，调用深度限制为 256；错误处理状态在调用期间隔离后恢复；模块过程注册采用预检后原子提交，并覆盖重复名称与冲突回滚测试；Static 局部变量按模块/类实例持久化已有测试；完整错误恢复和调用栈诊断仍待实现）
- [x] P4-06-STATIC-RESET 提供标准模块过程级 Static 存储重置 API（ResetModuleStaticLocals / ResetAllModuleStaticLocals）；仅允许在解释器空闲时调用，重置后惰性初始化；不覆盖类实例 Static 与完整 Project Reset。
**验收：** 控制流和错误处理覆盖正常、异常及嵌套场景。

### P5 — 类、对象与 VBA 对象语义
- [ ] P5-01 实现 Class Module、实例生命周期和字段（已支持实例字段、固定/动态多维数组字段及 Public 数组索引成员；字段数组实例隔离、类内 ReDim/Erase 和 ByRef 元素回写有测试；完整默认成员/数组字段整体赋值、跨宿主 SAFEARRAY 映射仍待实现）
- [ ] P5-02 实现对象引用、Nothing 和对象身份（runtime ObjectIs、Nothing 身份规则与 Is 运算符分派已实现；解释器级引用别名/解除引用回归已补；As New 已支持局部/模块/类字段惰性实例化及 Set Nothing 后重建；Class Module 变量/字段/ByVal/ByRef 参数/函数返回值已加入精确对象类型约束；Implements 声明解析、契约成员签名校验和接口类型变量接收实现类已实现初版；接口视图成员调用分派已支持 AST 命名参数与宿主 InvokeMemberWithNamedArguments（契约参数名映射、Optional/Missing、ByRef 写回）；接口继承/多态歧义、外部 COM 类激活与 Type Library 接口仍待实现）
- [ ] P5-03 实现默认成员与属性访问规则（默认成员属性 Get/Let/Set、对象值 Property Get 的索引分派和 ByRef 命名索引已实现初版；宿主类调用新增 Optional/Missing、ParamArray、ByRef 写回与命名参数入口；默认成员递归保护、宿主 Property Setter 命名参数、Office/COM 差分验证仍待完成）
- [ ] P5-04 实现接口、事件及 WithEvents 所需语义（GoVBA Class Module 已支持 Event/RaiseEvent、runtime.EventSource 和 WithEvents 字段按字段名_事件名自动绑定、重绑定/Set Nothing/释放时取消订阅；标准模块/文档模块事件处理过程发现、Office/COM 事件连接及完整签名兼容仍待实现）
- [ ] P5-05 实现集合与枚举等必要语言运行时抽象
- [ ] P5-06 明确对象释放、循环引用和宿主对象所有权策略（ReleaseObject 显式释放及 Class_Terminate 异常签名下清理一致性已补；COM 引用计数、自动生命周期/循环引用回收和宿主对象所有权转移仍待设计）
**验收：** 类实例、对象引用、属性调用和对象生命周期具备独立测试。

### P6 — 标准库与 Host Adapter
- [ ] P6-01 建立内置函数、常量和运行时注册机制
- [ ] P6-02 实现首批核心 VBA 内置函数
- [ ] P6-03 定义 Host Adapter 接口及对象注册协议
- [ ] P6-04 定义属性读取、属性写入、方法调用和枚举协议
- [ ] P6-05 定义宿主错误映射、回调和事件桥接
- [ ] P6-06 定义能力授权、资源限制和安全执行策略
- [ ] P6-07 使用模拟 Host 验证适配协议
- [ ] P6-08 扩展文件系统标准库能力（FileLen/FileDateTime/GetAttr/CurDir、Dir、FreeFile/EOF/LOF/Loc/Seek 及 Open/Close/Print#/Write#/Input#/Line Input#/Get/Put 首版已实现；FileCopy/Kill/MkDir/RmDir/ChDir、Lock/Unlock 已有子集；完整 VBA 文件语义与 Provider/Office 差分仍待完成）
- [ ] P6-08-IO-ERR-DIAG 完善 Sequential/Binary/Random Read/Write/Get/Put 部分读写诊断：错误链保留、实际字节数/记录号上下文、VBA Err.Number 映射及 Go 1.23 CI 验收
- [ ] P6-09 实现 Error / Error$ 错误描述查询：最近引发错误记录、编号目录查找、HRESULT 映射及返回类型/词法兼容（已增加 `HRESULTError` 显式承载与通用错误分类映射；HostError.Number=0 时可由 Cause 推导已知 VBA 错误号，显式非零 Host Number 优先；Runtime 和 VBA 源码 E2E 测试已提交，CI 验收待完成）
- [ ] P6-09-HRESULT-PIPE 将 HRESULT 归一化接入 Host Adapter 的真实 Automation 错误提取：覆盖 Windows COM HRESULT 来源、HostError 元数据合并、未知 HRESULT 保留与 Go 1.23/Windows 差分验收（Error() / Error(number) / Error$ 已有初版实现；覆盖 FACILITY_CONTROL 与常见 Automation HRESULT 的映射及回归测试；Error 与 Error$ 的静态返回类型差异、完整 HRESULT 表、Err 属性在 On Error / Resume / Exit 处的清除时序、CI 与 Office 差分尚未验收）
**验收：** 语言核心不依赖具体 Office 实现；模拟宿主可验证成员访问和错误传递；未授权能力不可调用。

### P7 — 兼容性验证与发布准备
- [ ] P7-01 建立语法和运行时语义兼容性用例库
- [ ] P7-02 建立可重复的参考行为采集流程
- [ ] P7-03 建立回归测试与缺陷复现机制
- [ ] P7-04 按功能公布兼容性矩阵
- [ ] P7-05 建立性能基准与资源限制测试
- [ ] P7-06 完成 API 稳定性、文档和版本发布约定
**验收：** 公开兼容性声明有可复现测试依据；已知差异和未实现能力公开记录。

### P3-UDT-VARIANT-RETURN-IDENTITY — Variant 返回值中的 UDT 数组声明身份

- [ ] Variant Function 返回 UDT 数组时，数组元素及嵌套 UDT 必须保留来源 Project/Module/Type identity。
- [ ] 接收端强类型 UDT 数组赋值必须递归校验元素声明身份；同名 Private UDT 不得跨模块/项目冒充。
- [ ] 校验失败时目标数组及其分配状态保持不变；覆盖 Function 与 Property Get 两种返回入口。
- [ ] 在 Go 1.23 可观测 Runner 上通过定向测试、全量 `go test ./...` 与 `go vet ./...`。
- **# 2026-12-04 Project Reference Public UDT Variant 数组共享身份

- 新增 `TestReferencedPublicUDTVariantArrayReturnSharesImportedDeclaration`。
- 从独立 Library Project 导入 Public `SharedRecord` 声明；两个运行时模块分别声明该 UDT 数组，并通过 Variant Function 从 provider 返回数组给 receiver。
- 断言返回前后数组元素均携带源 Library Project 的同一 UDT 声明身份，并验证数组下界与字段值。
- 代码提交：`fd3254a`。
- 对应 Actions Run `47326766732` 在记录时处于 queued，尚未验收。
- 本环境未运行本地 gofmt、`go test ./...`、`go vet ./...`；不宣称测试通过。
- 下一步：补充 Variant Property Get 的跨 Project 正向共享身份路径；随后针对两个不同 Project 中同名 UDT 的 resolver/import 语义补充隔离测试。持续跟进 CI 无 steps/日志问题。

---

当前进展：** 已覆盖跨模块同名 Private UDT 的 Variant Function 数组返回，以及 Class Property Get As Variant 返回同类数组；两条失败路径均断言目标数组保持未分配。另新增共享 Public UDT 数组经 Variant Function 返回的正向接受测试，并检查非零下界与元素字段值。本轮增加 Project Reference 导入的 Parent.Children() 嵌套 UDT 数组执行测试，并分别经 Variant Function 与 Variant Property Get 返回该数组，检查元素仍保留源 Project 的 Child 声明身份及字段值。最新 CI Run 仍在无可读 steps/logs 的情况下快速失败，未验收。
- **验收边界：** Variant 可以承载数组，但不能抹除数组元素的 UDT 声明身份；此任务不等同于支持 `Function ... As SomeUDT()` 强类型数组返回语法。

## 4. 任务执行规则

1. 每项工作使用唯一任务 ID，例如 `P1-02`。
2. 开始任务前，在状态文档中标记“进行中”，注明目标和验收条件。
3. 实现过程中保持任务范围聚焦；新问题登记，不隐式扩大范围。
4. 完成后运行相关测试，并记录实际命令、结果和未覆盖项。
5. 只有满足验收条件才能标记“已完成”；部分实现标记“部分完成”。
6. 架构取舍记录到 `docs/DECISIONS.md`。
7. 影响兼容性时同步更新 `docs/COMPATIBILITY.md`。
8. 每次开发会话结束时更新状态、下一步任务和阻塞项。

## 5. 状态定义

| 状态 | 含义 |
|---|---|
| 未开始 | 尚未进入实现 |
| 进行中 | 已开始，尚未满足全部验收条件 |
| 部分完成 | 已交付部分能力，仍有明确缺口 |
| 已完成 | 验收条件满足，测试通过且文档已更新 |
| 阻塞 | 因外部依赖或未决问题无法继续 |
| 暂缓 | 经明确决定暂不实施 |

不得将“已设计”“计划实现”或“代码可编译”等同于“功能已完成”。


### Runtime 运算层补充任务（先行实现）

- [ ] P3-R01 Variant 算术运算原语：Add/Sub/Mul/Div/IDiv/Mod/Power/Concat 已有首版 API 与单元测试；尚待完整 VBA 类型提升规则、参考环境差分测试和 AST evaluator 接入。
- [ ] P3-R02 Variant 比较运算：待实现。
- [ ] P3-R03 Null/Error 运算传播与三值逻辑：已有算术/连接和逻辑运算的初步传播规则；Null 逻辑细则及完整三值语义待差分验证。


### P3 Runtime 运算层扩展任务

- [x] P3-R01 Variant 算术运算原语：Add/Sub/Mul/Div/IDiv/Mod/Power/Concat 已有首版 API 与单元测试；完整 VBA 类型提升、差分测试和 evaluator 接入仍待完成。
- [x] P3-R02 Variant 比较运算与统一分派：六种关系运算和 `EvalBinary` 已实现首版；Option Compare、完整隐式转换、逻辑运算和 Is 尚未实现。
- [x] P3-R03 Variant 逻辑运算首版：And/Or/Xor/Eqv/Imp/Not 已实现受限 Boolean/整数子集；Null 当前统一传播，精确 Null 语义、隐式转换、VBA 差分测试及 evaluator 接入仍待完成。
- [x] P3-R04 对象身份比较首版：`ObjectIs` / `BinaryIs` 已实现 Nothing 与 Nothing、对象引用身份比较；宿主对象要求指针承载，值类型宿主对象拒绝按值比较。完整 AST 绑定、对象生命周期及 Microsoft VBA 差分验证仍待完成。
- [x] P3-R05 AST evaluator 首版接入：新增独立 `internal/interpreter` 包，将 AST 二元/一元运算符映射到 Runtime；支持标量字面量、标识符 Resolver、括号、算术/比较/逻辑/Is、模块级 Option Compare Binary/Text。当前不包含 Call/Member/Index/New 求值、语句执行、完整隐式转换或 Database Collation；这些仍需后续任务完成。


### P4-04 错误处理程序增量

- [x] Parser 接受 `On Error GoTo label` 并产出标签模式 AST（运行时调度仍待实现）。
- [ ] 在语句列表执行器建立标签索引，支持错误转移、handler-active 防重入及 Resume 状态恢复；随后实现 Err 对象。


### P4-05 标签跳转与错误处理执行首版

- [x] 在单个语句列表中建立大小写不敏感标签索引，并实现 GoTo 跳转。
- [x] 实现 On Error GoTo label 的错误转移、handler-active 防重入和 Resume Next 的后续语句恢复。
- [ ] 扩展跳转作用域至嵌套块和过程执行帧；实现 Resume 原语句重试、Resume label、数字行号标签及 Err 对象。
- **验收边界：** 未完成完整过程调用栈与 VBA 错误状态隔离前，不宣称完整错误处理兼容。


### P4-06 过程帧作用域基础（增量）
- [x] Environment 支持父作用域查找和最近已有绑定赋值。
- [x] 子作用域声明独立存储，同名局部变量遮蔽父级变量。
- [ ] 将父子 Environment 接入 Sub/Function 调用帧，实现递归与过程级状态隔离。
- [ ] 实现 Optional/ParamArray 与完整参数语义；ByVal/ByRef 及 Function 返回值已有首版，ByRef 目前限标识符实参。
- **验收边界：** 当前仅为作用域基础原语，不代表过程调用已经可执行。


### P4-01 / P4-06 Sub、Function 调用首版
- [x] 注册模块中的 Sub/Function 声明并按不区分大小写的名称查找。
- [x] 支持 CallExpression 形式的函数/过程调用。
- [x] 建立父子 Environment 调用帧，支持递归和局部变量遮蔽。
- [x] 支持必需 ByVal 参数、基础类型参数转换、Function 同名结果变量及 Exit Sub/Exit Function。
- [x] 设置最大调用深度，避免无界递归耗尽栈。
- [ ] 实现 Optional/默认值、ParamArray、命名参数和遗漏参数；ByRef 标识符引用传递与嵌套转发已有首版，复杂左值与兼容性仍待实现。
- [ ] 支持无括号 Sub 调用、Property Get/Let/Set 调用和过程级静态变量。
- **验收边界：** 当前仅为过程调用首版，不宣称完整 VBA 参数和过程调用兼容。


### 2026-11-30 — P4-06 注册原子性与格式门禁
- 将过程注册改为预检/提交两阶段，模块中任一声明冲突时不写入任何新过程。
- 新增重复过程及已有过程冲突的原子性测试。
- CI 曾因 `context.go` 中 Resume handler 的多余缩进失败；已依据 Actions 日志修复，并移除临时诊断命令。


### P4-06 ByRef 引用参数首版（2026-11-30）
- [x] 以 Environment 变量存储单元实现引用绑定，避免将 ByRef 降级为值拷贝。
- [x] 调用实参按形参 PassingMode 分派；ByRef 仅接受标识符左值。
- [x] 验证调用方回写、ByVal 隔离、嵌套 ByRef 转发、常量及非变量实参拒绝。
- [ ] 扩展成员/索引左值，并补齐 VBA ByRef 精确类型兼容性规则。
- [ ] 实现 Optional/默认值、ParamArray、命名参数与遗漏参数。
- **验收边界：** 此增量仅覆盖标识符变量引用。ByRef 的最终兼容性结论须以 CI 和后续 VBA 参考行为测试为准。


### P4-06 ByRef 首版验收记录
- 代码与测试提交：`a8f34510d4261f56789e773ecbb0190f6619fdc0`。
- GitHub Actions Run 737：gofmt、`go test ./...`、`go vet ./...` 全部通过。
- 该验收仅覆盖标识符变量 ByRef、ByVal 隔离、嵌套引用转发和非法实参拒绝；不代表成员/索引实参或全部 VBA 类型兼容规则已完成。


### P3-07 / P5-04 数组与 WithEvents 运行时增量（2026-11-30）

- [x] Variant 数组维度模型：新增 runtime.ArrayBound，保存每一维 inclusive lower/upper bounds；数组按 row-major 顺序存储，支持多维下标、越界和下标数量检查，并限制最大元素数。
- [x] 局部数组声明：区分 Dim values() 动态数组和带维度的固定数组；固定数组按声明类型初始化元素，动态数组保留元素默认类型供后续 ReDim 使用。
- [x] ReDim：Parser/AST/Interpreter 接入 ReDim、ReDim Preserve；支持一条语句中的多个目标，数组 bounds 表达式在执行时求值，默认下界使用当前模块 Option Base。
- [x] ReDim Preserve：保留重叠元素；当前限制为维度数量与所有 lower bound 不变，只允许最后一维 upper bound 改变。该规则不覆盖 VBA 所有数组/SAFEARRAY 互操作边界。
- [x] Erase：固定数组重置为声明元素默认值并保留 bounds；动态数组释放分配并保留未来 ReDim 的元素默认类型。
- [x] 数组元素赋值：按声明元素类型执行转换；Variant 数组的元素写入区分 Let 和 Set，拒绝 Let 存储对象引用及 Set 存储普通值；多维数组元素也可作为 ByRef lvalue。
- [x] WithEvents：新增 runtime.EventSource 能力接口。Class Module 的 WithEvents 字段在 Set 对象源时扫描同类 Sub 字段名_事件名 处理过程并订阅；字段重新 Set、Set Nothing、接收对象 ReleaseObject 或初始化失败时取消订阅。
- [x] 事件回调：复用事件声明和 RaiseEvent 签名检查；订阅令牌按字段保存，重新绑定采用新订阅成功后再替换旧订阅，失效 generation 阻止旧回调继续执行。
- 测试：增加 internal/runtime/array_bounds_test.go、internal/interpreter/array_runtime_test.go、internal/interpreter/with_events_test.go；扩展 internal/parser/statements_test.go 覆盖 ReDim/Erase AST 和非法输入。
- CI：Actions run 46401647009（提交 dd19a4a）的 gofmt、go test ./...、go vet ./... 全部通过。
- 限制：数组声明/分配当前接入过程局部 Dim；模块级数组、类字段数组、Option Base 与项目/模块装载器的全链路绑定、完整多维 Preserve/UBound/LBound/Array 函数和 SAFEARRAY 互操作仍待实现。WithEvents 当前仅覆盖 GoVBA Class Module，事件源需实现 runtime.EventSource；不代表标准模块、Document/Form 模块及 Office/COM 事件已接通。对象引用仍采用显式 ReleaseObject，不实现 COM 引用计数或自动 Set Nothing 析构。


### P4-01 模块限定成员访问增量（2026-11-30）
- [x] 通过 MemberExpression 上下文回调解析 ModuleName.PublicVariable 与 ModuleName.PublicConstant。
- [x] 支持对限定模块变量执行 Let/Set 赋值；常量沿 Environment 只读约束拒绝赋值。
- [x] 支持 ModuleName.PublicArray(index...) 多维数组读取、写入和作为 ByRef 实参；索引与转换复用统一数组路径。
- [x] Private 模块变量/常量只能在所属模块的过程或 ExecuteModule 期间访问；当前 Project 内 Public 成员不受 Option Private Module 限制，该选项仅影响跨 Project 导出，后者待项目引用层实现。
- [ ] 模块级 Property、跨 Project 的变量导出过滤、限定模块 UDT/Enum 成员以及完整 VBA 名称解析仍待实现。


### P4-07 过程级错误处理状态与跨过程传播

- [x] 调用进入时保存调用方 On Error Resume Next、错误标签、handler-active、Resume 索引和执行深度。
- [x] 被调用过程拥有独立错误处理状态；过程返回后恢复调用方状态，防止子过程的 Resume Next/GoTo handler 配置泄漏。
- [x] 子过程未处理错误传播到调用表达式所在语句，由调用方当前错误处理策略接管。
- [x] 子过程自身错误处理程序发生错误时，错误退出子过程并可由调用方处理程序接管。
- [x] 增加跨过程集成测试，覆盖调用方 GoTo Handler + Resume Next、调用方 Resume Next、子过程 Resume Next 隔离，以及子过程处理程序自身失败。
- [ ] 后续补充 Err 状态生命周期、跨层错误源/调用栈、错误编号映射和宿主错误分类测试。
- **边界：** Resume 仅能恢复当前仍在执行的过程语句列表；不支持调用方 Resume 回到已退出子过程的内部语句。该增量不代表完整 VBA 错误处理兼容。


### P4-08 结构化错误上下文与调用栈

- [x] RuntimeError 增加源位置 Location 和结构化 CallStack。
- [x] 定义 ErrorFrame：Module、Procedure、CallSite。
- [x] 过程调用进入/退出时维护调用帧，覆盖模块过程及类实例过程入口。
- [x] 执行语句失败时记录 AST 源范围；错误携带调用栈快照。
- [x] 保留 Err.Raise 显式 Number、Description、Source、HelpFile、HelpContext；普通 Go 错误转换为 RuntimeError 5 并保留 Cause。
- [x] 未显式提供 Source 时，以最内层过程名补充。
- [ ] 下一步扩展错误编号映射、宿主错误转换策略、属性过程/事件回调等调用入口的调用链覆盖。
- **限制：** Span 无效的 AST 不会产生伪造行列号；CallStack 是错误快照，不支持跨过程 Resume。


### P4-09 VBA 错误目录与宿主错误适配

- [x] 建立常见 VBA 错误目录与按编号查询 API。
- [x] 建立统一 MapError，将 RuntimeError、HostError 和普通 Go error 归一化。
- [x] 新增 HostError 边界协议，传递 Number、Description、Source、HelpFile、HelpContext、Cause。
- [x] 宿主显式编号/描述优先；编号为零时根据 Cause 分类。
- [x] Err 状态改为复用 runtime.MapError，统一错误编号和描述映射。
- [x] 区分除零与溢出底层错误，避免错误分类串线。
- [x] 增加错误分类、宿主元数据保留、Cause 链及 Err 属性回写测试。
- [ ] 扩充数组越界、无效过程调用、参数数量错误等解释器错误到标准 VBA 编号；补齐宿主适配器与 Office 内核的实际桥接包。
- **边界：** 当前目录仅覆盖常见错误，不宣称覆盖 VBA 全部错误编号；具体 Office 内核错误需由适配层显式转换为 HostError。


### P4-10 VBA 错误映射深化与宿主元数据优先级

- [x] 扩展错误目录：对象必需（424）、对象不支持属性/方法（438）、参数非可选（449）、参数数量错误或属性赋值无效（450）。
- [x] 为新增错误类别建立独立 sentinel cause，支持 errors.Is 分类，不依赖错误字符串匹配。
- [x] 修正 MapError 的宿主优先级：HostError 显式编号/描述覆盖嵌套 RuntimeError；宿主编号为零时继承嵌套 RuntimeError 分类，并合并宿主 Source/Help 元数据。
- [x] MapError 深拷贝 CallStack，避免返回值与原 RuntimeError 共享可变切片。
- [x] 增加目录、错误分类、嵌套 RuntimeError、宿主元数据合并及调用栈隔离测试。
- [ ] 将参数绑定、对象成员解析、属性过程及事件回调的具体错误产生点逐一映射到上述错误号；本阶段只提供稳定分类原语，不将尚未接线的错误号描述为解释器已全面使用。
- **边界：** 450 在 VBA 中涵盖参数数量错误及无效属性赋值等情形，实际调用点应按具体语义选择；438 仅用于已解析到对象但该对象不支持目标成员的场景。未知 Go 错误仍回退 5。


### P4-11 过程与类成员参数错误的 VBA 编号接线

- [x] 新增 448 Named argument not found，并接入 runtime.MapError。
- [x] 标准模块过程参数绑定：缺少必需参数映射 449；超出参数数量、重复提供参数及位置参数跟随命名参数映射 450；未知命名参数映射 448。
- [x] 类实例方法参数绑定采用相同编号规则，避免标准模块与 Class Module 行为分叉。
- [x] 对象成员调用：非对象接收者映射 424；宿主对象不支持方法调用映射 438。
- [x] 增加标准过程、类方法及错误目录的回归测试。
- [ ] 继续将属性 Get/Let/Set 参数签名、数组未分配/越界、索引维度错误和事件回调错误接入具体 VBA 编号。
- **兼容性说明：** 448 用于命名参数不存在；449 用于必需参数缺失；450 用于参数数量/组合不合法。错误描述仍保留具体过程和参数名，便于诊断。


#### P4-12 — 属性、数组与事件错误语义深化（进行中）
- [ ] 将 Property Get/Let/Set 访问器缺失、参数列表、值参数及 Let/Set 对象赋值语义接入统一 VBA 错误编号。
- [ ] 将数组未分配、下标越界、维度不匹配、LBound/UBound 参数错误及 ReDim Preserve 非法操作映射到稳定错误原因；禁止依赖错误字符串分类。
- [ ] 定义事件订阅/派发失败的错误包装约定，保留事件源、回调过程、原始 Cause 与调用栈；没有实际执行路径的能力不得标记为已实现。
- [ ] 增加 Host Adapter 错误契约测试，验证宿主错误编号与上下文进入 VBA Err 对象。
- **本轮进展：** 数组未分配、下标越界、维度数量不匹配已建立独立 sentinel，并映射为 VBA 错误 9；非法 ReDim Preserve 使用独立 sentinel 并保留应用定义错误分类。详见 `DEVELOPMENT_STATUS.md` 的 2026-12-01 P4-12 记录。


### P4-13 — VBA 控制流与过程错误目录扩展

- [x] 增加 Return without GoSub、Out of memory、Out of stack space、Sub or Function not defined、For loop not initialized、Property Let procedure not defined 的错误定义。
- [x] 为可由语言核心和宿主适配器产生的错误定义独立 sentinel，并通过 errors.Is 分类。
- [x] 增加错误编号、目录项及描述映射测试。
- [ ] 将 sentinel 接入具体 Interpreter 执行失败路径；目录存在不代表执行器已经产生该错误。
- [ ] 在 CI 通过后记录 gofmt、go test ./...、go vet ./... 的真实结果。


### P4-13 补充 — Interpreter 错误转换边界
- [x] 新增 Interpreter 到 Runtime 的错误转换入口，映射过程调用深度耗尽为 VBA 28、未知过程为 VBA 35。
- [x] 保留既有 RuntimeError 元数据及原始 Cause；增加 nil、已映射错误和 Interpreter 错误分类测试。
- [ ] 将转换接入所有面向 VBA Err 状态和 Host Adapter 的执行错误出口。
- [ ] 取得本轮 gofmt、go test ./...、go vet ./... 的 CI 结果后再验收。


### P4-13 补充 — Execute 错误分派接线
- [x] Execute 在语句失败后先补充源位置/调用栈，再通过 MapExecutionError 归一化错误，最后更新 Err 状态并执行 Resume Next/GoTo handler 策略。
- [x] Err.Number 对未知过程返回 35、过程调用深度超限返回 28。
- [x] 保留既有 RuntimeError 来源信息，并以错误目录的标准描述覆盖通用描述。
- [ ] 验证最终提交的 gofmt、go test ./...、go vet ./...。
- [ ] 将统一错误转换扩展到不经过 Execute 语句分派的宿主事件/回调边界。


### P4-13 验收修正
- [x] 补齐错误分类代码实际引用的五个 Runtime sentinel 定义。
- [x] 修正新增测试文件格式，使 CI 能继续进入测试步骤。
- [ ] 等待修复提交的 GitHub Actions 完成，并根据日志处理后续编译/测试问题。


### P4-13 补充 — 错误上下文与分类顺序
- [x] 先分类原始 Interpreter 错误，再添加 RuntimeError 源位置与调用栈，避免 Cause 在包装阶段不可见。
- [ ] 确认新增集成测试通过，并执行 go vet ./...。


### P4-14 — Property Let 缺失与只读属性错误（进行中）
- [x] Property Let/Set 统一保留最后一个实参作为属性值，支持 Optional 索引参数默认值和 Missing Variant；覆盖普通及索引属性赋值入口。
- [x] 回归测试覆盖省略索引参数使用默认值、显式索引参数和属性值绑定；CI run 46522787496（Go 1.23）gofmt、go test ./...、go vet ./... 全部通过。


- [x] 标量 Property Get 缺少 Property Set 时，普通及索引属性的 `Set` 赋值映射为 VBA 451；回归测试和 Go 1.23 CI 通过（run 46521995808，commit a6e72ee）。


- [x] 普通属性与索引属性使用同一只读标量 Getter 判定，避免索引属性将对象/未知返回类型错误映射为 451。
- [x] Property Let 缺少必需参数映射 449；超出访问器形参数量映射 450。
- [x] 索引属性执行级回归测试覆盖 451、449、450；Go 1.23 CI 全部通过（run 46521481363，commit dcb03ed；此前测试提交因 gofmt 未通过，修正后重新验证成功）。


- [x] Class Module 普通属性赋值：无 Property Let、存在标量 Property Get 且无同名字段时，映射为 VBA 451。
- [x] 带索引参数的属性 Let 赋值采用相同的缺失访问器分类入口。
- [x] 保留同名字段赋值行为；普通不存在成员不误报为 451。
- [x] On Error Resume Next 后 Err.Number 可读取 451。
- [x] Go 1.23 CI：gofmt 检查、go test ./...、go vet ./... 全部通过（run 46520593435，commit 3cfd8c3）。
- [ ] 完成 Property Set 缺失与对象返回 Property Get 的赋值语义，按 VBA 实际语义区分 451、438 及对象默认成员行为。
- [ ] 完成 Property Get/Let/Set 参数签名、参数数量和索引参数绑定的 448/449/450 分类。
- **边界：** 当前 451 映射只覆盖明确声明为非对象返回类型的 Property Get；未知返回类型和对象返回类型不套用 451。

### P4-13 验收结果
- [x] 补齐五个 Runtime sentinel 定义。
- [x] Execute 统一分派先映射原始错误，再附加 RuntimeError 源位置和调用栈。
- [x] Err 状态与 Execute 返回错误共用统一映射。
- [x] Go 1.23 CI：gofmt 检查、go test ./...、go vet ./... 全部通过（run 46519736221，commit 30b6c3d）。


### P4-13 最终验收
- [x] 补齐五个 Runtime sentinel 定义。
- [x] Execute 统一分派先映射原始错误，再附加 RuntimeError 源位置和调用栈。
- [x] Err 状态与 Execute 返回错误共用统一映射。
- [x] Go 1.23 CI：gofmt 检查、go test ./...、go vet ./... 全部通过（run 46519736221，commit 30b6c3d）。

- [x] P4-14-SET-ARGS — 统一索引 Property Set 参数绑定（复用专用 setter binder；Optional 索引参数默认值/Missing、最后 Value 参数位置和 449/450 错误映射复用 Property Let 规则；CI run 46523642499 成功）

- [x] P4-15 — 类实例索引 Property Let/Set 支持命名索引参数、Optional 默认值/Missing 和调用方 ByRef 索引参数写回（Property Let 回归测试及 CI run 46527118464 通过）。
- [ ] P4-15 后续 — 补齐默认成员赋值路径、Property Set 专项回归、ByRef 最终 Value 参数、宿主对象命名索引参数与 ParamArray 语义。


- [x] P4-15-SET-REGRESSION — 为索引 Property Set 增加命名索引参数、Optional 默认值、ByRef 调用方写回及对象引用身份专项回归；与 Property Let 共用 AST 驱动 setter binder。
- [ ] P4-16 — 将 `VB_UserMemId = 0` 默认成员元数据贯通到赋值/读取/调用三类表达式路径，并补齐对象返回 Property Get 的默认成员委派语义（已实现类实例返回对象的零参数 Property Get → 默认成员调用委派；宿主对象协议与隐式默认成员转换仍待实现）。


- [x] P4-15-SET-REGRESSION — 索引 Property Set 命名索引参数、Optional 默认值、ByRef 写回及对象引用身份专项回归；CI run 46538339615 通过。
- [x] P4-16-ASSIGN — 类实例默认成员索引赋值保留 AST 命名参数与 ByRef 左值，复用 Property Let/Set 绑定器；覆盖 VB_UserMemId=0 默认成员赋值回归。
- [ ] P4-16 后续 — 默认成员读取/调用的完整命名参数和 ByRef 绑定、对象返回 Property Get 的多层委派、宿主对象默认成员协议与隐式默认成员转换。（已覆盖 GoVBA 类实例返回对象的默认成员读取/调用及索引 Let 赋值；GoVBA 类实例返回对象的索引 Let/Set 均已有回归；宿主对象路径与多层委派仍待实现。）


### P5-03 — Implements 接口视图与调用分派

- [x] 接口类型变量赋值时创建静态接口视图，保持具体对象身份。
- [x] 接口视图将方法及 Property Get/Let/Set 映射至实现类的 `_IInterface_Member`。
- [x] 同名成员通过静态接口名解析，支持一个类实现多个接口时的隔离分派。
- [x] 接口方法调用保留 AST 参数，支持命名参数、Optional/Missing、ParamArray 和 ByRef 左值绑定；命名参数按接口契约名称映射到实现过程的参数名称。
- [x] 索引 Property Let/Set 通过 AST 保真路径分派，支持命名索引参数和调用方 ByRef 单元；具体类型变量接收接口视图时恢复底层 Class Module 引用。
- [x] 接口默认成员通过接口变量直接调用及索引赋值：依据接口类模块的 `VB_UserMemId = 0` 元数据，映射到实现类的对应 Property Get/Let/Set。
- [ ] 接口变量作为 ByRef 参数的静态视图传递规则、事件接口及宿主 COM/Type Library 接口。


- [x] P5-03 — ByVal 接口参数在过程帧中保留静态接口视图；Function / Property Get 的接口返回类型在结果出口包装为对应接口视图（代码与执行级回归已通过 Go 1.23 CI run 46553786891）。
- [ ] P5-03 — ByRef 接口形参的静态视图、引用单元类型约束和写回规则。


### P6-09 — VBA Date 算术的时区中立语义

- [x] `DateAdd`、`DateDiff` 和 `DatePart` 的日期值先按 VBA/OLE Automation 的民用日期时间字段解释，不将宿主时区的 UTC offset / DST 变化当作日期值的一部分。
- [x] `DateAdd` 的日、周、小时、分钟、秒运算统一在 UTC civil representation 上进行，保留日期字段的算术连续性。
- [x] `DateDiff` 的小时、分钟、秒边界按民用时间计算；周索引采用数学 floor division，修复 Unix epoch 之前负时间戳的 Go 截断除法偏差。
- [x] 增加跨 America/New_York 春季 DST 跳变、DateAdd 小数 interval 银行家舍入、1899 年 OLE epoch 附近跨周边界测试。
- [ ] 仍需与 Windows Office VBA 在不同时区、Calendar 设置及系统区域性下做差分测试；本轮不声称已覆盖 Hijri Calendar 或 NLS 的 vbUseSystem 行为。


### P6-10 — Host-backed VBA 文件流运行时基础

- [x] 增加可选 `FileSystemIO` 能力及 `VBAFileStream` 合约；不改变现有仅支持 Stat/CurrentDir/ReadDir 的 Provider 接口。
- [x] 在 EvaluationContext 中按上下文隔离文件号表；实现 FreeFile 号码分配（1–255 / 256–511）、Open/Close 生命周期及 Provider 更换时的 best-effort 关闭。
- [x] 实现文件流基础操作 API：Read/Write、文本行读取、EOF、LOF、Loc、1-based Seek；Output 截断和 Append 定位由 Provider 实现。
- [x] 增加内存 Provider 回归，覆盖输入文本 CR/LF/CRLF、输出与追加、文件号复用、权限限制、能力缺失、EOF 与定位。
- [x] P6-10 — 提供 UTF-8 文本记录写入原语 `WriteLineFileNumber`，支持可选 CRLF 行终止符，复用文件号与读写权限校验。
- [x] P6-10 — Open/Close/Print #/Line Input #/Write #/Input # 已接入 VBA 语法、AST、执行器初始子集。
- [ ] P6-10 后续 — 补齐 Random record length、Lock/Shared、Get/Put、编码和错误号映射。
- [ ] 与 Office VBA 做文件 I/O 差分验证；当前阶段仅交付 host-backed stream primitives，不声称已完成 VBA 文件语句语法兼容。


### P1-02 文件号标记词法增量（2026-12-01）

- 新增 `token.Hash`，供后续 `Open ... As #n`、`Close #n` 等文件语句使用。
- 以同一物理行内是否存在闭合 `#` 作为日期字面量的词法判别条件；编译指令仍先于普通 Hash/Date 处理。
- 回归用例覆盖 `Open ... As #1`、`Close #1` 与 `#1/2/2020#`。
- 验收边界：尚未实现文件语句 AST、Parser 与 Executor；日期字面量与 VBA 类型后缀的完整歧义规则仍需继续完善。


### P6 文件 I/O 语句首版（2026-12-01）

- [x] 文件号 Hash token（独立文件号标记与日期字面量区分）
- [x] Open 语句 AST / Parser / Executor 初始接入
- [x] Close 全部及指定文件号列表 AST / Parser / Executor 初始接入
- [ ] Open Lock、Len 子句及完整 Random 记录语义
- [x] Print #、Line Input #、Write #、Input # 语句初始子集
- [ ] Print Zones 完整语义、Get、Put 语句
- [ ] 对照 Microsoft VBA 参考环境验证路径、权限、锁定和错误编号


### P6 文件 I/O 语句进展（2026-12-01）

- [x] Open / Close 语句 AST、Parser、Executor 初始实现
- [x] Print # 输出表达式列表及分隔符初始实现
- [x] Line Input # 文本行读取与赋值初始实现
- [ ] Print # 固定 Print Zones、数值/日期格式及区域设置语义
- [ ] Write #、Input # 结构化字段序列化/解析
- [x] Get / Put Binary 与 Random 底层字节/固定记录 API
- [ ] Get / Put / Seek 语句 AST、Parser、Executor 及 VBA 类型布局
- [ ] 对照 Microsoft VBA 参考环境验证错误编号、权限、锁定和 EOF 边界


### P6 文件 I/O 语句进展（2026-12-01，第二批）

- [x] Write #：结构化字段序列化（字符串引号转义、布尔、Null、Empty、日期和数值初始子集）
- [x] Input #：单行字段解析、类型恢复及目标变量赋值初始子集
- [x] Write # → Input # 源码级往返集成测试
- [ ] Input # 跨行字段扫描、目标字段数严格语义、错误编号与恢复
- [ ] Currency / Decimal / Single 精度保持及区域性数字/日期格式
- [ ] Get / Put Binary 与 Random 记录语义
- [ ] Office VBA 差分测试与文件锁定/共享访问

### P6-10 — Binary / Random 文件访问原语（2026-12-01）

- [x] Binary 模式原始字节 Get/Put API：支持显式 1-based 字节位置和当前文件位置。
- [x] Random 模式固定记录长度配置及按 1-based 记录号 Get/Put/Seek API。
- [x] 对 Get/Put 执行文件模式、读写权限、位置和记录长度检查；短读不返回部分成功记录。
- [x] 使用字节缓冲区作为二进制边界，不依赖 Go struct 内存布局。
- [x] 将 `Open ... Len =` 接入 AST/Parser/Executor，并将 Len 传给 Random record length primitive；Random 未指定 Len 时采用 128 字节默认记录长度。
- [ ] 将 `Get #`、`Put #`、`Seek #` 接入 AST/Parser/Executor，定义可支持的 VBA 类型序列化子集。
- [ ] 明确 VBA 固定长度类型、String、Variant、UDT 的字段宽度、字节序、对齐与填充；与 Office VBA 参考环境差分验证。
- [x] 补齐 Random 模式 Loc/Seek 的记录编号语义；EOF 的 Random 模式语义与错误编号仍待实现。



### P6-11 — Get / Put / Seek 文件语句

- [x] 定义 GetFileStatement、PutFileStatement、SeekFileStatement AST，保留文件号、可选记录号和目标/值/位置表达式。
- [x] Parser 支持 Get # / Put # 的省略记录号形式，以及显式记录号形式；支持 Seek # 文件号与位置。
- [x] Lexer 正确区分 Get/Put/Seek 的文件号 `#` 标记与 `#date#` 日期字面量。
- [ ] 将 AST 接入执行器：Binary 模式按字节读取/写入；Random 模式按记录号读取/写入；Seek 语句设置当前文件位置。
- [ ] 扩展 VBA 文件序列化协议：当前已实现 Byte/Boolean/Integer/Long/LongLong/Single/Double/Currency/Date 固定宽度标量；String、Variant、Decimal、LongPtr、数组、UDT 的布局仍待实现。不得直接序列化 Go struct 内存布局。
- [ ] 覆盖错误编号、短读、未分配缓冲区、UDT 固定布局、字符串长度及记录边界测试。
- **当前边界：** AST/Parser 已覆盖 Get/Put/Seek，Lexer 文件号标记已修正；仅 Seek # 已接入执行器。Get/Put 尚不能执行，VBA 类型编码器仍待实现。

- [x] `Get #` / `Put #` 支持一维、已分配、非空、同子类型数组的连续标量读写；Binary 按字节，Random 按固定记录，保留目标数组边界与元素子类型。
- [ ] 扩展数组文件格式：多维数组、Variant 异构数组、String 数组及 SAFEARRAY/边界元数据；完成后再进入 UDT 字段布局。


### P6-09 — 多维数组文件读写
- [x] 在受限标量数组 codec 中支持已分配的多维同类型数组，沿 Runtime row-major 顺序连续编码；Get 保留目标 bounds 与元素 subtype。
- [ ] 后续补充与 VBA 原生 Binary/Random 文件布局的兼容性对照；在验证之前不将该内部负载描述为 Office 原生 SAFEARRAY 格式。
- [ ] 继续评估 Variant、String、UDT 的文件布局及字段/类型元数据。


### P6-12 — 变长 String 文件序列化
- [x] Binary String：无长度前缀，Get 按目标字符串当前长度读取。
- [x] Random String：2 字节 little-endian 长度描述符 + 字符数据；Get 根据描述符恢复字符串长度。
- [ ] 增加宿主 ANSI code page 策略，覆盖非 ASCII 字符编码与解码；当前明确限制 ASCII。
- [ ] 支持大于 65534 字节的扩展长度描述符、固定长度 String 与 UDT String 字段。
- [ ] 接入 Variant String 的 VarType + 长度描述符，验证 Binary/Random 两种模式。


### P6-13 Variant 文件序列化（进行中）
- [x] 为变量存储增加独立于当前值 Kind 的 As Variant 声明元数据。
- [x] 在声明执行路径保留隐式 Variant 与显式 As Variant。
- [x] 建立 MS-VBAL 两字节 Variant VarType descriptor codec，并覆盖当前已支持的数值/Empty/Null/String 子集。
- [x] 将 Variant codec 接入 Get/Put，按变量声明类型决定是否读写 descriptor；当前限定简单变量标识符。
- [x] Binary Variant String 无长度前缀，按目标当前 String 长度读取；Random Variant String 依据 16-bit 长度描述符恢复长度，并在 Random 记录内校验负载宽度。
- [ ] 扩展声明类型识别到可验证的模块成员、属性/索引变量等路径；未识别的表达式继续拒绝 Variant 自动推断。
- [x] 补齐 Decimal 与 Error payload codec：Error 使用 4-byte HRESULT；Decimal 使用 16-byte DECIMAL（96-bit coefficient + scale/sign），并增加 Random 文件级往返测试。
- [x] 实现 Random 动态数组 descriptor（2-byte rank + 每维 4-byte size + 4-byte lower bound）及同类型标量数组数据区；区分动态数组变量、固定数组和普通 Binary 数组。
- [x] 扩展 Random 动态数组到 String 元素数组（逐元素 16-bit 长度 + ASCII 数据；支持 Erase 后 Get 恢复 bounds）。
- [x] 扩展 Random 动态数组到 Variant 元素数组：每个元素使用独立 2-byte VarType descriptor 与对应 payload，支持异构标量、Empty、Null、String、Decimal、Error；对象/数组等不支持子类型明确拒绝。
- [ ] 扩展动态数组到 UDT/对象数组，并完成 Windows Office VBA 字节级差分验证。
- [ ] Binary 动态 String 数组的逐元素长度/目标读取契约仍待定义；当前明确不支持。
- [ ] 覆盖 Variant 数组与动态数组 descriptor（区分 Variant scalar containing array 与真正 Variant array）。


### P6-14 补充 — Random 动态 Variant() 数组（2026-12-01）

- [x] 对声明元素默认类型为 Variant 的动态数组（运行时以 Empty 默认值标识），每个元素按独立 Variant 记录序列化：2-byte VarType descriptor + 对应 Random payload。
- [x] 支持异构标量元素，不要求所有元素具有相同运行时 Kind；覆盖 Long、String、Null、Empty、Error，并复用既有 Decimal / 数值子类型 codec。
- [x] Get 按每个元素的 descriptor 解码并恢复原始子类型；数组 rank、维度长度和 lower bound 仍由动态数组 descriptor 恢复。
- [x] 增加对象元素拒绝测试，避免把 Host 对象引用或 Go 内存布局写入文件。
- **兼容性边界：** Variant 元素数组当前仅在 Random 动态数组路径启用；Variant 元素中的 Object、Array、Nothing/Missing 等未定义或不支持的子类型仍明确拒绝。Binary 动态 Variant 数组、Office 字节级差分验证尚未完成。
- **提交：** codec `4a264fa8`；测试 `0db6715c`。CI 正在执行，结果以 Actions 为准。


### P6-14 补充 — Random 动态 Variant() 数组 CI 修复（2026-12-01）

- 前一轮 CI run `46604809740` 失败原因为测试文件仍有三处未格式化的单行 if；Run Tests 与 Vet 因格式门禁失败而跳过。
- 已在提交 `46be9511` 修正三处格式。后续以该提交对应的 Actions 结果为准。


### P6-15 — UDT 显式布局与序列化基础

- [x] 建立 UDT 字段布局模型：名称、Kind、显式 offset、固定宽度及总记录长度。
- [x] 校验字段名称唯一性（大小写不敏感）、字段重叠、offset/size 合法性和固定宽度标量类型支持情况。
- [x] 实现基于显式布局的 UDT Encode/Decode；允许显式 padding，编码时 padding 置零，不依赖 Go struct ABI。
- [x] 增加 UDT 字段往返、显式 padding、非法布局、缺字段和短记录测试。
- [ ] 将 UDT 布局与 Get/Put 语句执行链集成，并补充 Random record Len 边界校验。
- [ ] 增加固定长度 String、嵌套 UDT、数组字段描述器；每一类字段必须先明确 VBA/Office 字节布局和宿主代码页策略。
- [ ] 在 Windows Office VBA 环境对照 Type ... End Type + Put/Get 的实际字节，确定字段对齐、填充及平台差异；未差分前不自动推导偏移。
- **当前限制：** 目前是显式 offset 的固定宽度标量子集，不是完整 VBA UDT ABI 实现，也尚未接入语言层声明和 Get/Put。


- CI 记录：UDT 测试格式问题已在 `a0f55202` 修复；对应 run `46605886667` 待验收。此前 Random Variant() 解码 Empty 元素前置校验也已在 `bce02c01` 修复。


### P3 UDT 运行时值桥接增量（2026-12-01）

- [x] 为 Runtime UDT 值保存可选类型名，并提供大小写不敏感字段读写及深拷贝。
- [x] 增加显式 UDT 布局与 Runtime 值的 Encode/Decode 桥接 API。
- [x] 增加 SEM017 重复 UDT 字段名诊断。
- [ ] 将 UDT 字段访问接入表达式求值与赋值左值。
- [ ] 将显式布局接入 Get/Put 记录执行链；后续再评估自动布局和 ABI 差分验证。


### UDT 表达式执行增量（2026-12-01）

- [x] 普通表达式读取 UDT 字段。
- [x] UDT 字段赋值接入语句执行链，支持嵌套字段回写。
- [x] 增加执行级回归测试。
- [ ] 注册模块中的 Type 声明并初始化 UDT 变量及嵌套字段默认值。
- [ ] 依据声明字段类型校验赋值和 ByRef 传递。
- [ ] 将 UDT 记录布局与 Get/Put 执行链连接。



### UDT Runtime 注册阶段（进行中）

- [x] 模块注册时预扫描 `Type ... End Type`，支持变量引用模块中声明的 UDT。
- [x] 按字段声明递归创建标量及嵌套 UDT 默认值，并保证注册失败回滚。
- [x] 将 UDT 声明字段类型约束接入字段读写和 ByRef 写回（内置标量转换、嵌套 UDT 类型匹配）。
- [ ] 支持 UDT 局部变量、数组字段及类/项目模块类型可见性。
- [x] 基于显式布局描述符接入 Binary/Random `Get #` / `Put #`，支持固定宽度标量 UDT 字段和显式 padding；不推断平台 ABI padding。
- [ ] 扩展固定长度字符串、数组字段和嵌套 UDT 的显式记录布局，并补充目标 Office / 平台差分验证。

### P6-15 增量 — 显式 ASCII 固定长度 String 字段（2026-12-01）

- [x] UDT 布局支持 `StringKind` 固定宽度字段：必须显式指定正数 `Size`（字节）及 `Encoding: "ASCII"`。
- [x] Encode 以 ASCII 空格补齐字段；超宽内容和非 ASCII 字符明确报错，不静默截断或依赖宿主代码页。
- [x] Decode 按固定宽度读取并去除尾部 ASCII 填充空格；测试覆盖 padding、往返、编码缺省、超宽和非 ASCII 拒绝。
- [ ] 扩展嵌套 UDT 与固定边界数组字段描述器；动态数组仍须独立定义文件表示，不得复用 SAFEARRAY 内存布局。
- [ ] 补充 Binary/Random Get/Put 源码级集成测试，覆盖固定字符串以及未来嵌套/数组字段组合。
- [ ] 在 Windows Office VBA 环境对照固定长度 String 的实际 Put/Get 字节，确认编码、填充、尾随空格与平台差异；当前 ASCII codec 仅为显式配置格式，不是 VBA 默认 ABI 声明。

### P6-16 增量 — 嵌套 UDT 与固定边界数组记录字段（2026-12-01）

- [x] 嵌套 UDT 布局引用：显式子布局、递归 Encode/Decode、运行时 UDT 类型名校验。
- [x] 固定边界数组字段：显式 bounds、ElementKind、连续 row-major 元素编码、维度/上下界/元素 Kind 校验。
- [x] 动态或未分配数组拒绝；不复用 Variant SAFEARRAY 或 Go 内存布局。
- [x] 测试嵌套 UDT 往返、类型名不匹配、固定数组往返、bounds 不匹配、动态数组拒绝及数组元数据缺失。
- [ ] 补充 Binary/Random Get # / Put # 源码级集成测试，组合固定字符串、嵌套 UDT 和固定数组。
- [ ] 对照 Windows Office VBA 的 Type/Put/Get 实际字节，验证 String 编码、数组布局、字段对齐与平台差异；当前仍只承诺显式布局 codec。

### P6-16 增量 — UDT 固定数组边界溢出保护（2026-12-01）

- [x] 在计算固定数组维度长度时，先检查 inclusive span 再执行加一，避免 MinInt64..MaxInt64 等范围的 uint64 回绕为零。
- [x] 对完整 int64 范围、超限负区间和超限正区间增加回归测试。
- [x] GitHub Actions Run 46614955568 已通过 gofmt、go test ./... 与 go vet ./...。


### P6-15 增量 — UDT 布局描述符输入隔离

- [x] 父 UDT 布局递归快照嵌套子布局元数据，避免调用方后续修改原始子布局而破坏已验证布局。
- [x] Encode 严格拒绝未知字段，同时保留缺失字段检查。
- [x] 增加嵌套布局快照和未知字段回归测试。
- [ ] 后续继续检查布局对象在手工构造、循环嵌套及外部修改情况下的健壮性；不得把显式 offset codec 等同于自动 VBA ABI。


### P3/P4 增量 — UDT 固定数组字段

- [x] 固定边界数组字段初始化及默认元素值。
- [x] UDT 字段数组的索引读取、元素赋值和父 UDT 写回。
- [x] 数组元素类型转换与非法值拒绝。
- [x] UDT 动态数组字段无固定边界时创建未分配数组，并保留元素声明默认值；模块注册失败仍保证回滚。
- [x] UDT 数组字段的 Erase/生命周期语义：动态字段释放后可重新 ReDim，固定字段 Erase 重置元素并保留边界。
- [ ] UDT 数组字段的完整 ByRef 参数兼容矩阵、嵌套多维动态数组及 Binary/Random Get/Put ABI 差分测试。


### P3-06 / P3-07 增量 — UDT 数组字段参数与多维索引

- [x] UDT 固定数组元素作为 ByRef 实参并验证调用方回写。
- [x] 数组元素声明类型在 ByRef 绑定时参与类型检查。
- [x] UDT 固定数组字段的多维边界初始化、索引读取和写入。
- [x] 动态 UDT 数组字段及 ReDim/Preserve/Erase 已通过 P3-12 完整生命周期链覆盖。
- [ ] 对象数组 ByRef、数组整体参数传递、完整 ByRef 类型兼容矩阵和 Office 行为差分测试。


### P3-08 增量 — UDT ByVal 参数复制边界

- [x] 验证 UDT ByVal 参数对标量字段和固定数组字段执行深拷贝隔离。
- [ ] 覆盖嵌套 UDT 字段、对象引用字段、UDT Function 返回值和跨过程返回复制。
- [ ] 与 Microsoft VBA 在 ByVal/ByRef UDT 参数、数组和对象字段语义上进行差分验证。


### P3-08 增量 — 嵌套 UDT ByVal 与 Function 返回

- [x] 已添加源码级集成测试：嵌套 UDT + 固定数组字段经 ByVal 进入 Function。
- [x] 测试函数内部对参数副本进行嵌套字段及数组元素修改，并生成同类型 UDT 返回值。
- [x] 测试调用方源 UDT 保持原值，且修改接收返回值的变量不污染源值。
- [x] Go 1.23 CI Run 46619922719：gofmt、go test ./...、go vet ./... 全部通过。
- [ ] 后续覆盖 UDT 对象引用字段的引用身份语义、Function 返回值跨模块/属性链路，以及 Office VBA 差分测试。


### P3-09 — UDT 声明类型约束

- [x] 模块级 UDT 变量赋值按声明类型名校验，拒绝不同 UDT 类型。
- [x] 嵌套 UDT 字段赋值按字段声明类型名校验。
- [x] ByVal UDT 参数在绑定时检查类型；ByRef UDT 参数检查调用方存储单元声明类型。
- [x] Function UDT 返回变量在过程内部赋值时检查返回类型。
- [x] 增加错误类型和同类型正向回归，并通过 Go 1.23 的 gofmt、go test ./...、go vet ./...（Run 46621284655）。
- [ ] 后续扩展跨模块可见性、数组元素和 Office VBA 差分验证；Class Module Property Get 的 UDT 返回类型已在 P3-10 覆盖。


### P3-10 — Class Module UDT 字段与 Property Get 返回链（2026-12-01）

- [x] Class Module 实例化 UDT 字段时保留声明类型名，字段赋值复用变量单元的 UDT 类型校验，拒绝不同 UDT 类型。
- [x] Property Get 返回 UDT 时保留 ReturnType 声明约束，错误类型赋值在 getter 内被拒绝。
- [x] 增加端到端测试覆盖：同类型 class field 赋值、异类型 field 赋值拒绝、UDT Property Get 正常读取及错误返回拒绝。
- [ ] 扩展 Class Module UDT 字段的 ByRef / Property Let / Property Set、跨模块可见性和 Office VBA 差分矩阵。
- **实现提交：** `9b52818192b80cd22669a9ff9187a7e69080f1df`。
- **测试提交：** `1a56977825e92c25a0158b18a84f509f208680b9`（格式及测试作用域修复后为 `277e1f860000b8b37fad6d36c5c20b81154b216e`）。
- **CI 验收：** Run `46622182736`，Go 1.23 的 gofmt、go test ./...、go vet ./... 全部通过。
- **边界：** 本轮覆盖 Class Module 内的 UDT 字段与 Property Get 返回值，不代表 UDT 在不同 VBProject / 引用库间的类型身份已实现，也不替代 Office VBA 差分验证。


### P3-11 — UDT 数组元素声明类型传播（2026-12-01）

- [x] 从数组声明的默认元素值提取 UDT 类型名，并将其写入数组元素 ByRef 单元的声明类型元数据。
- [x] UDT 数组元素 Let 赋值复用 Environment UDT 类型校验，拒绝同为 UserDefinedKind 但类型名不同的值。
- [x] 增加回归测试覆盖同类型 ByRef 成功、异类型 ByRef 拒绝、元素赋值正反向检查，并通过 Go 1.23 CI（Run 46622998493）。
- [x] 动态 UDT 数组字段 ReDim/Preserve/Erase 已在 P3-12 实现并通过 CI。
- [ ] 数组参数整体传递、跨模块数组声明类型传播；在 Windows Office VBA 中进行行为差分。


### P3-12 — UDT 动态数组字段生命周期（2026-12-01）

- [x] AST 为 ReDim/Erase 增加可赋值目标表达式，保留旧的 Name/Names 字段以兼容既有调用方。
- [x] Parser 支持 `ReDim record.Items(...)`、`ReDim Preserve record.Items(...)` 和 `Erase record.Items` 形式的 UDT 成员目标。
- [x] UDT 动态数组字段初始化为带元素默认类型的未分配数组；字段 lvalue 保留 `arrayDeclared`、`arrayFixed` 和元素默认值元数据。
- [x] ReDim/Preserve/Erase 通过字段 lvalue 写回父 UDT；动态字段 Erase 后可重新分配，固定数组字段拒绝 ReDim、Erase 后保留 bounds 并重置元素。
- [x] 回归测试覆盖动态字段初始未分配、ReDim、元素读写、Preserve 数据保留、LBound/UBound、Erase、重新 ReDim，以及固定数组字段的 ReDim 拒绝和 Erase 重置。
- [ ] 扩展嵌套 UDT 中的动态数组字段、字段数组整体参数传递和完整多维 Preserve 边界测试。
- [ ] 在 Windows Office VBA 中对照动态数组 UDT 字段的声明、分配、保留和 Erase 行为；未完成差分前不宣称 Office 兼容。
- **代码提交：** `854e3687`、`24c72351`、`a1aa725b`、`5831415a`、`a2d92fa1`、`57e68deb`、`91a35eb4`、`db6365ec`、`6c90c206`、`82d8da0c`、`34b479b9`、`6d1badc2`、`f73a9fd0`、`bba90986`。
- **CI 验收：** Run `46635095704`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。早期提交中格式门禁和测试预期曾失败，已逐项修正；最终以本 Run 为准。
- **边界：** 目前只支持 UDT 成员字段链的 ReDim/Preserve/Erase；不代表 UDT 动态数组在所有 VBA 参数、模块、项目和 Office 文件 I/O 场景下均兼容。

### P3-12 / P6-15 回归扩展 — 嵌套 UDT 动态数组字段

- [x] 验证嵌套 UDT 成员链 `outer.Inner.Items` 的动态数组初始状态、ReDim、元素读写、Preserve、LBound/UBound、Erase 和重新分配。
- [x] 通过 Parser + Interpreter 源码级执行覆盖完整生命周期，确保嵌套字段代理存储逐层写回。
- [ ] 后续扩展嵌套多维 Preserve 边界、数组整体 ByRef 与 Binary/Random Get/Put 组合场景；对照 Windows Office VBA 参考行为。


### P3-12 / P6-15 — 嵌套 UDT 多维动态数组 Preserve 回归（2026-12-01）

- [x] Runtime 覆盖多维动态数组 Preserve 扩大最后一维时的数据保留。
- [x] Runtime 覆盖 Preserve 缩小最后一维时，仅保留新边界内元素。
- [x] Runtime 覆盖禁止改变非末维上界、任一维下界及数组维数；失败不得污染原数组。
- [x] Parser + Interpreter 覆盖嵌套 UDT 字段链上的二维 ReDim / Preserve / 索引访问 / LBound / UBound。
- [ ] 增加 Windows Office VBA 差分用例，确认边界错误编号与实际运行行为。
- [ ] 完成 UDT 数组整体 ByRef 参数传递与回写链。
- [ ] 完成 UDT 动态数组字段与 Binary/Random Get/Put 的显式布局序列化链。


### P3-12 / P6-15 — 数组整体 ByRef 参数传递

- [x] 完成动态数组整体 ByRef 传递，过程内修改元素能够写回调用方。
- [x] 对数组参数与标量参数进行形态校验，并对 Long 等基础元素类型及 UDT 元素类型执行约束。
- [ ] 覆盖 UDT 数组同类型/异类型绑定、数组字段作为实参、ByVal 数组副本及错误路径。
- [ ] 对照 Windows Office VBA 验证数组参数的边界、维数和 ByRef/ByVal 语义。


### P3-12 / P6-15 — VBA 数组 ByRef 与 Variant ByVal 隔离

- [x] 按 VBA 规则拒绝声明数组直接传给 ByVal 数组参数；支持 Variant 参数承载数组并通过值复制隔离。
- [x] 验证 Variant 数组 ByVal 的多维数组元素修改与 ReDim Preserve 重分配隔离（Go 1.23 CI Run 46642650854）。
- [ ] 验证 Variant 数组 ByVal 的嵌套 UDT 元素、对象引用和失败路径的复制边界。
- [x] 验证嵌套 UDT 动态数组字段作为整个 ByRef 数组实参，包含 ReDim 后传递及过程间转发。
- [x] 实现/验证在 ByRef 数组参数调用点使用括号强制按值传递的 VBA 行为。
- [ ] 对照 Windows Office VBA 验证错误类别、参数传递和数组副本语义。


### P3-12 / P4-01 — Call 调用与 ByRef 参数转发回归（2026-12-01）

- [x] 覆盖显式 `Call` 形式下的额外括号强制 ByVal：`Call Increment((number))` 不回写调用方；`Call Increment(number)` 保持普通 ByRef 写回。
- [x] 覆盖 ByRef 数组形参经过两层过程帧转发后仍绑定原数组存储，最终元素修改可由调用方观察。
- **测试提交：** `ab6340b4f99d9900bcb69dfc342420eca6f2d323`。
- **CI：** Run `46642650854`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **兼容性边界：** 当前是解释器内部回归验证；Call 命名参数、对象/UDT 括号传递及 Windows Office VBA 差分仍待补充。


### P3-08 / P3-12 — Variant 复合值复制与对象引用身份（2026-12-01）

- [x] Runtime `Variant.Clone` 对嵌套 UDT、UDT 内部数组和多维数组中的 UDT 元素递归复制；修改源复合存储不污染副本。
- [x] 复制 UDT/数组时保留其中 Host Object 的引用身份，不克隆宿主对象实例。
- [ ] 补充 Interpreter 级 ByVal Variant/UDT 参数组合测试，覆盖嵌套 UDT 内对象字段的成员调用、失败路径及调用方隔离。
- [ ] 在 Windows Office VBA 中差分验证对象字段身份、UDT 值复制与 Variant 数组 ByVal 的组合行为。
- **代码提交：** `29df1ece50fdf5f9d785df6c4b28c5f52d094106`。
- **CI：** Run `46643664729`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **语义边界：** 这是 Runtime Clone 契约测试；不能单独证明所有 Interpreter ByVal 调用路径或 Office VBA 的复合对象语义均兼容。


### P3-13 — UDT ByVal / Function 返回链补充验收（2026-12-01）

- [x] 验证嵌套 UDT 经 ByVal 参数进入 Function、作为同类型 UDT 返回，并在调用方独立修改返回值时不污染源值。
- [x] 验证 Function UDT 返回变量拒绝写入不同声明类型的 UDT。
- [x] 取得上述回归测试的 Go 1.23 CI 证据（gofmt、go test ./...、go vet ./...）；Run 46647632003 全部通过。
- [ ] 后续补齐 UDT/Variant 中嵌套 Host Object 字段的引用身份与 ByVal 复合值隔离测试。
- **当前提交：** `90ba1e45916269df180844efd2bffe8f85110b08`（测试代码；CI 尚无可见运行记录）。
- **边界：** 新增测试覆盖解释器内部值语义，不构成 Windows Office VBA 差分证据。


#### P3-13 CI 夹具修正记录

- 首次 Run `46647260233`：格式检查通过；`go test ./...` 因两条 ByRef UDT 测试使用宿主注入变量而缺少声明类型元数据失败。
- 修复提交 `4032122c9c40456180c70097496eea3f3c7d085e`：改用模块级 VBA UDT 变量声明；增加宿主注入值的类型元数据边界测试。
- 修复提交对应 Run `46647632003` 已通过：gofmt、go test ./...、go vet ./... 全部成功。


### P3-14 — ByVal Variant/UDT 中的 Host Object 引用身份

- [x] 通过解释器过程调用验证 ByVal Variant 承载 UDT 时，普通 UDT 字段修改不回写调用方。
- [x] 验证 UDT 内嵌 Host Object 字段保留同一对象引用；过程内成员调用对调用方持有的对象可见。
- [x] 取得 Go 1.23 CI 证据（gofmt、go test ./...、go vet ./...）；修复提交 Run 46648070939 全部通过。
- **提交：** `a8ea08209ed7275bc9868e943aaefac74c4f537a`；CI 待验收。
- **边界：** 此测试使用 Host 注入的 UDT/Variant 复合值，不主张 VBA 源码 Type 声明允许任意对象字段；测试验证的是 Variant.Clone 与过程 ByVal 绑定的宿主对象身份契约。


#### P3-14 CI 编译修正记录

- 首次提交 `a8ea08209ed7275bc9868e943aaefac74c4f537a` 的 Run `46647936522`：格式检查通过，但测试编译失败；原因是将 int64 传入 `runtime.Long`，而该构造器参数为 int32。
- 修复提交 `7cb676f608dae807b9bb9234c8c35c7d0fd95ba5` 将计数值转换为 int32。
- 修复提交对应 Run `46648070939` 已通过：gofmt、go test ./...、go vet ./... 全部成功。


### P3-15 — 跨 Project 的限定 UDT 类型解析 API

- [x] 通过项目引用别名、模块名和类型名解析 Public UDT，并保留原始声明 Symbol 身份。
- [x] Private UDT 与 Option Private Module 中的类型不得从外部项目导出或限定访问。
- [x] 过程、变量等非类型符号不得被接受为限定类型。
- **实现提交：** `8251873c3bd713742572359e68715bf6c27d6c1b`。
- **测试提交：** `5a01a7e4d64620345d563ca1e18da19b0ca4b9e9`；Go 1.23 CI Run `46648905665` 待验收。
- **边界：** 本 API 为语义解析层能力；Interpreter 中跨 Project UDT 实例化、参数传递和返回值绑定仍是后续独立工作包。


#### P3-15 CI 失败与修复记录

- Run `46648905665`：gofmt 通过，测试编译失败；原因是一次并行文件更新误将测试文件内容覆盖到 `project_references.go`，导致既有 resolver 类型/函数缺失。
- 已通过提交 `eda5d343ec507ef0bd8bd5c35840c324a550accd` 恢复 resolver 实现并加入限定类型解析方法。
- 修复 Run `46649136108` 已通过：Go 1.23 的 gofmt、`go test ./...`、`go vet ./...` 全部成功。


### P3-16 — UDT 声明图完整性验证

- [x] 模块注册阶段验证所有 UDT 声明，不依赖该类型是否已被模块变量实际引用。
- [x] 检查 UDT 字段名大小写不敏感重复、字段类型引用有效性及跨声明前向引用。
- [x] 检测直接/间接递归值类型，并确保验证失败不会提交模块或污染项目 UDT 注册表。
- **实现提交：** `887c9254b26cc299e4449376078f060754d416ad`、`ee49add94337673ace655d842f4bbc1460180f0c`、`17398ace4fcf40025b7a20bc4da52dae711b270d`。
- **测试/格式修正提交：** `45377c5c473525f042b831e3bbae24fb31ae8cb2`、`1418a22f82a597699b9133ab33feacba43d52ab3`、`1e7a8c9ec5fcb1ced73aef9b7c2b7614eea988fa`。
- **验收：** GitHub Actions Run `46650153763`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **边界：** 本任务验证 UDT 声明图结构，不等于跨模块 Private/Public 类型身份已打通，也不提供 Office VBA 差分证据。


### P3-17 — 模块级 UDT 注册表与可见性隔离（2026-12-01）

- [x] 为每个 `moduleRuntime` 保存独立 UDT 类型作用域；模块私有声明不再进入项目级公共类型表。
- [x] 将 Public/Global UDT 暴露到项目级类型注册表，并在模块类型解析中提供公共类型回退；允许 Private UDT 在本模块遮蔽同名公共类型。
- [x] 变量默认值初始化、UDT 字段模式解析和嵌套字段类型校验使用当前模块作用域；不同模块同名 Private Type 可以并存。
- [ ] 将 UDT 声明身份（项目、模块、类型）传播到运行时 Variant、变量单元、ByVal/ByRef 形参及 Function 返回，拒绝同名但不同声明的 UDT 互相赋值/传参。
- **代码提交：** `fd00a099369270f2b38b9b06fab147cadd612264`、`e6ee088d28fe17ae90cb2483222603b2a8b76f2f`、`b474ec6b54ac9f4a4b2419c4a1624127fc39174b`。
- **测试提交：** `3df3acfd8a27bfca8995abb5170fbea83acc0420`、`7020a54de80ff6a158d7ea818366aff469998100`、`808a368384797967207f6309f4ef729a67241a47`、`f56807b12dd37dc23ad07102ec8c95cd5a87c03e`、`7339eafe656ad14671060f81d317c8eadfb17226`。
- **CI 验收：** Run `46651258654`（Go 1.23）和最终扩展测试 Run `46651699584`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **边界：** 当前运行时 UDT 值仍以类型名称标识；同名 Private UDT 的稳定声明身份及跨模块 ByRef/ByVal 类型安全尚未完成，保留为本工作包下一项未完成任务。


### P3-18 — UDT 稳定声明身份（2026-12-01）

- [x] Runtime Variant 增加独立于 UDT 名称的声明身份字段；提供带身份构造器和读取 API，Clone 保留身份。
- [x] Interpreter 根据 UDT 声明所属模块生成稳定身份；Public UDT 在所有引用模块中使用其声明模块身份，Private UDT 使用所属模块身份。
- [x] 将声明身份元数据接入 Environment 变量单元；初始化和赋值均拒绝空身份或不同声明身份，且 ByRef 引用绑定保留目标单元的身份约束。
- [x] 将身份写入变量默认值、UDT 嵌套字段和数组元素，并在赋值时校验身份；同名不同模块的 Private UDT 必须拒绝互相赋值。
- [x] 将身份校验贯穿 ByVal、ByRef、Function 返回值和跨模块过程调用；无身份 Host 注入值仅在声明名唯一且符合明确兼容路径时允许。
- [x] 完成同名同结构/异结构 UDT 的跨模块赋值、参数、返回值正反向测试。
- **Runtime 提交：** `30613e076f63a755dad233cda49d2a0922e744ba`；测试/格式修正：`17f5122d46825cef172695c59b6be167bdf381e6`、`b5268f20bb410f1c47513ec3125ce52186d3b248`。
- **Interpreter 实现：** `2b0d5ae681979e8ea4e23db553e4a834700ea67b`、`9e71b2346d67155b2eea6222a60de3c5dd883ccc`、`5afb4c33eb0002332f5ea0a22fb9716be2522f2e`、`4ae26d4b915144442b170bb5bbb998c3012c4c5d`、`05c5b8f9ab282ebfce5d982b2eb913fe4fefad52`、`ebfe28635ed2dc23c642147aebe99af8dba4c72e`、`7365689a3e68b4c9e0d2f22c71cbe39f3453a850`、`26514c8882af7b2d518f755b0859fd08766dfd44`、`fd2ea8514bfdb0ecb79a7896d9d4dab3530a3250`、`3dd1bbb1adfa0a9aebe714e094b821edb2feb79e`、`620812d9e31529817f97d8afd6f450346bd0fc34`、`ba1c2c962785feab78f8448eccc9e9f05402ba2d`。
- **跨模块测试：** `30fd4d791486e0525df60cdcc7012466bf39709f`、`1a76c5553de58d93dca1cf082ffba971f821eaac`、`06246f95db6d4f48224fafa7af67aa206acf43a7`、`2c6dc1c1d53f4a516d2e86772b002161dc43123c`、`568198a62ca257e17bc090153309bf915790e53e`、`0249f4305895cf5ca7fc011bf490caa508a65628`、`91bd29b1a54ea3443a9a3a092a81a5301947c2b8`、`c36792a6ded65fa435f9f3058e3f6c6a658bbba8`。
- **最终 CI 验收：** Run `46656951577`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **语义边界：** 当前身份粒度为单一 EvaluationContext 内的模块声明身份；尚未加入 Project ID，因此跨 VBA Project 引用中的同名 UDT 运行时身份与实例化仍是后续工作。Host 注入且无身份的 UDT 只在唯一声明可判定的兼容路径中接受；同名 Private 声明有歧义时拒绝推断。

### P3-19 — 跨 VBA Project 的 UDT 运行时身份

- [x] 为运行时 UDT 声明身份加入 Project 身份维度，避免不同 VBA Project 中同名模块/类型发生碰撞；Project GUID 优先，缺失时使用规范化项目名回退。
- [ ] 将 ProjectReferenceResolver 的限定 Public UDT 解析结果连接到 Interpreter 的跨 Project 类型实例化、参数和返回值路径（语义层已将 ProjectIdentity/ModuleName 保留到 ResolvedType，运行时实例化与调用链待完成）。
- [ ] 验证跨 Project Public UDT 引用、Private UDT 拒绝、同名类型冲突和引用链错误诊断。


#### P3-19 进展 — Project 身份基础（2026-12-01）

- `project.Project` 新增 GUID 元数据和 `Identity()`：优先返回规范化 GUID；无 GUID 时返回规范化项目名身份。若同名项目可能同时加载，加载器必须提供 GUID。
- `EvaluationContext.SetProjectIdentity` 必须在模块注册前调用；项目身份设置后不可变。模块 UDT identity 现在采用 ProjectIdentity + ModuleName + TypeName。
- `ProjectScopes`、`Symbol`、`ProjectExportView` 和 `ResolvedType` 保留 ProjectIdentity；`ResolveQualifiedType` 返回的 UDT 类型信息带有目标项目身份和声明模块名。
- 测试覆盖 GUID 优先、大小写规范化、同名项目不同 GUID、运行时同名 UDT 跨项目身份隔离、限定项目引用类型身份保留。
- 代码/测试提交：`bbe3b699adc809abb36cae1cb2112fa9d57c0427`、`43852d6314bcc88f7507b5fd991f56c00fe31b3e`、`35cbe744501c3d81d7a33330d7fddad80fc7d8c4`、`f59baae5a0fb8e9793acc615b732a86411f0deec`、`2062344686cd736f162aea386aa224a5a5514bd9`、`619bc05839646d62485493ed28618d16264c7157`、`8891ffc786c28bf21d70cb1a717331883941d242`、`6d4ea6f673bd3711592dc9d73fcf58c184f01f55`、`4c0fd961cadcf3eec1ddf74a201d406a6fd29e7e`、`712ba5e0ee6e905653086561112589896d11ce68`、`1fb6fbd1e1b4c916916f961b3793a731bc1dafbd`、`b3951918fb0701c8f365023ba49f134f3ef1fe01`、`85bd0397b3c1f5bbd87caa7d615ff034bbb422cc`、`bcd04bba56ee611951ae9b1644ac037829d5dcea`、`885692bf6e12e62de14ba4f6e7c7d6a38a51f187`、`1aa6927e09bbf31de0ec6a30eb2cdfcabe153e18`。
- 最终 CI：Run `46658994947`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。


#### P3-19 运行时导入接口推进（2026-12-01）

- Interpreter 新增 `EvaluationContext.ImportReferencedUserType(ResolvedType)`：接收语义层已经解析并通过导出检查的 UDT 描述，校验 UserDefinedType / UserTypeSymbol / Public 或 Global / 声明节点 / ProjectIdentity / ModuleName。
- 外部类型以目标项目身份 + 声明模块 + 类型名写入消费上下文的公共类型视图；同名但来自不同项目的外部类型拒绝覆盖。导入必须发生在消费项目 RegisterModule 之前，确保模块类型视图一致。
- 明确边界：当前是受控的单类型导入入口，尚未自动调用 ProjectReferenceResolver，也未递归导入嵌套外部 UDT 依赖；限定 TypeReference 语法绑定、外部过程执行上下文与跨项目参数/返回链仍待完成。因此 P3-19 第二项保持未勾选。
- 实现提交：`4e766824031be52a7eaf1bba68a96adc5c6c5669`；测试：`ca422fc1bfaa94cad65d73e567f6a8483b873a05`；格式修正：`756c3933fa9e9b95a50278dff562f4ca045be4b6`、`46ccfee2a2d7bcbd35a1a656548ffaba1b115755`、`cead02935c71a131cc2affe25de1737643f4e5c2`、`d0ada2b87ce978bad281ed885742ac9a22ac6539`。
- 最终 CI：Run `46661389067`（Go 1.23）格式检查、`go test ./...`、`go vet ./...` 全部通过。
- 当前计划统计仍为 252/404（62.4%）；新增实现是未完工作包的内部进展，不增加完成项。


#### P3-19 — Resolver 驱动的外部 Public UDT 导入（2026-12-01）

- 新增 `EvaluationContext.ImportReferencedUserTypeFromResolver(resolver, alias, module, type)`，直接调用 `ProjectReferenceResolver.ResolveQualifiedType`，再把解析结果交给运行时类型导入校验；调用方不再自行组装 `ResolvedType`。
- 端到端测试验证：目标项目 Public UDT 通过引用别名导入后，可用于消费项目模块变量声明及默认值初始化；生成的 Variant identity 仍为来源项目 GUID + 原始声明模块 + 类型名。
- 错误路径测试覆盖未知引用别名、未知模块、未知类型、Private UDT，以及 nil resolver；通过 `errors.Is` 保留语义层错误类别。
- 实现提交：`169ee9eab969f55c6f27f8618245ac7fceb3a8f4`；端到端测试：`25256a2cc1eab89c36a42ac79e180510a3db9ab9`。
- CI Run `46663099932`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **边界：** 当前完成单个已导出 UDT 的 resolver 驱动导入与变量实例化；嵌套外部 UDT 依赖递归导入、跨项目过程调用的 ByVal/ByRef/Function 返回值及调用上下文仍未完成。P3-19 第二、三项保持未勾选。
- 计划完成率仍为 252/404（62.4%）；此项属于未完成工作包内的增量，不提前增加复选框完成数。


#### P3-19 — 外部 Public UDT 嵌套依赖图导入（2026-12-01）

- 新增 `EvaluationContext.ImportReferencedUserTypeGraphFromResolver`：以引用别名、声明模块和根类型为入口，递归解析 UDT 字段依赖；先导入依赖，再导入根类型。
- 每个依赖都通过 `ProjectReferenceResolver.ResolveQualifiedType` 解析，因此只允许引用项目导出视图中的类型；嵌套 Private UDT 不会因为字段名可见而绕过项目边界。
- 使用来源 ProjectIdentity + ModuleName + TypeName 识别节点，重复依赖去重，检测循环依赖并返回字段路径上下文。
- 测试覆盖 Parent -> Child 嵌套 UDT 默认值实例化、Child 的来源项目身份，以及 Public 根类型引用 Private 子类型时拒绝导入。
- 实现：`f40962c6f5a6f0e0d566b3f40e5b4c3592737160`；测试修正：`39d55b24fe5867130ab3447f3c5dc5996afd7742`。
- CI Run `46664101015`（Go 1.23）gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **边界：** 递归依赖目前限定在同一个直接引用项目的导出模块中；尚未穿透被引用项目自己的二级 Project References。跨项目过程调用和 UDT ByVal/ByRef/Function 返回链仍未完成。P3-19 后续验收项保持未勾选。
- 计划完成率仍为 252/404（62.4%），本轮为未完成任务内的增量。

#### P3-19 — 外部 UDT 依赖图原子提交（2026-12-01）

- [x] 依赖图导入使用独立 staging 类型表；递归解析、Public 可见性和每个 UDT 声明校验全部成功后才发布。
- [x] 后续依赖失败时回滚整个导入事务；已访问的 Public 子节点不得残留在消费项目上下文。
- [x] 回归覆盖 Parent -> Public Child -> Private Hidden 的失败路径，并验证失败后上下文仍可导入其他合法类型。
- [ ] 继续支持被引用项目自身的二级/多级 Project References，保留每一跳的原始项目身份及引用别名诊断。
- [ ] 接通跨项目过程执行上下文，完成 Public UDT ByVal/ByRef 参数与 Function 返回的端到端调用链。

最终代码提交：00b73d0bf529b623d1b9cdea50400e11af9bf7bd；Go 1.23 CI Run 46668102529 的 gofmt、go test ./...、go vet ./... 全部通过。当前登记任务：255/409（62.3%），仅表示计划复选框交付率，不代表 VBA/Office 兼容率。


#### P3-19 — 多级 Project Reference 类型路径解析（2026-12-01）

- 新增 ProjectExportView 对来源 project.Project 的只读关联，供显式引用路径逐跳构建下一层 resolver。
- 新增 ProjectReferenceResolver.ResolveQualifiedTypePath(aliases, module, type)；例如 A -> B -> C 通过两个层级各自的引用别名逐级解析，最终类型从 C 的导出视图读取。
- 结果保留 C 的 ProjectIdentity、原始声明模块与 Symbol；每一跳均按该项目自己的 Reference alias 查找，不将 C 的声明改写为 B 的声明。
- 新增多级 Public 类型成功、最终 Private 类型拒绝、第二跳未知 alias、显式路径重复项目循环检测测试。
- 代码提交：ca109579c729f8c312188b81c0b3f0d6a1dda5c1、6ad83792d9176cf5d85a1c92c708a059a64d334e、17e2c83de88fb6b389ba8f7804cb50f71d06f680、循环检测修正 d0e20043daa60dff98c003aada0ed1f63a409078。
- 范围边界：这是语义层显式引用路径 API；Interpreter 的 UDT 依赖图递归尚未消费 alias path，也未自动推断/记录完整调用方引用路径。因此 P3-19 多级依赖图集成任务保持未勾选，不增加完成项。


#### P3-19 — Interpreter 多项目 UDT 依赖图穿透（2026-12-01）

- 新增从声明项目自身导出视图解析字段 UDT 的能力；字段类型不在声明项目内时，再使用该声明项目自己的 Project Reference Resolver 解析其直接引用。
- 依赖图递归携带 ResolvedType 与声明项目对象；每个节点保留 ProjectIdentity、ModuleName 和原始 Symbol，支持 A 引用 B、B 引用 C、C 引用 D 的逐层依赖。
- 依赖仍先于使用者导入 staging EvaluationContext；任意深层字段解析或可见性检查失败都不会发布部分类型。
- 新增 A->B->C->D 的端到端导入测试，以及深层 Private 依赖失败后上下文无残留的原子性测试。
- 代码提交：cfae2f773a0956efa7fcded571bb735b6aa364d2、cc1e7aa90ea37ad3b9af5d13c0daa89253b60df0、5381ddea13d757078c6a6b5630fda3884557434f、50b01a434c33f5cdc091496d5ccffaadebf3abe0、df03acc6f1f1008aceca68417e44a309cb8fca1c、4b612179708c320b1729264b9aea5482c32fb635、5ab1c340d6bac21764c10e94ab601bf61355ac70、e5b909680a4cb8834eaf12bdcdff5778ebc0f0e0、5e5a7c4d44ff76b73bd49a6445aab45f71e055f6、f19cf0b5ee7db6baa3f5d83b242e0a1244d3330c。
- 验收边界：多项目 UDT 依赖图代码及测试已实现；最新提交 CI 尚待最终结果。本条不提前勾选跨项目过程执行、ByVal/ByRef/Function 返回等后续任务。


- 多项目 UDT 解析补充边界：声明模块中的 Private 本地 UDT 会遮蔽同名引用导出，不能错误回退绑定到外部同名 Public UDT；新增拒绝及失败原子性测试。提交：3898748ff7c84f79fb449d70a73980a580a51027、bfbd01e826b7ed014184d60da059a3212e72a1fb。


#### P3-19 — Project 级公共过程执行桥接（2026-12-01）

- [x] 新增显式 Host/Loader 调用 API：目标 Public Sub/Function 在目标 EvaluationContext 的模块变量、Option、Static 与 UDT 类型作用域中执行；不复制外部过程 AST。
- [x] 新增跨 EvaluationContext 的变量引用句柄，支持 ByRef 对调用方变量单元写回；ByVal 复用现有参数复制与类型身份校验。
- [x] 端到端测试覆盖目标项目模块状态隔离、跨上下文标量 ByRef、Public UDT ByVal + Function 返回身份保持，以及 Private 过程拒绝。
- [x] 拒绝来自 `Option Private Module` 的外部 Host/Loader 调用，并通过回归测试验证。
- [x] 新增项目引用 alias 注册与 `InvokeReferencedPublicProcedure` 路由 API，目标过程仍在目标 EvaluationContext 执行。
- [ ] 将项目引用 alias 与源码级 `ProjectName.ModuleName.ProcedureName` 调用解析接入表达式求值，自动路由并保留 ByRef/UDT 语义。
- [x] 为多个 EvaluationContext 建立共享 ProjectExecutionCoordinator，统一调用深度与运行时错误帧；引用图中的后代上下文递归加入同一协调器。
- [ ] 接入源码级 A->B->A 嵌套调用后验证递归保护、异常恢复及错误帧完整性。
- [ ] 在 Windows Office VBA 中差分验证 Public/Private、Option Private Module、ByRef UDT、ByVal UDT 和 Function 返回规则。

代码提交：`6128e16a13cfbe64d8c99e7425cf69d3c6495c4b`、`57863e0cd9b640e82b355ef7b1d0379b3951da56`、`9e46b30ce8f83cf398aed6a91158ce17156e423f`、`2013da21a8cd8059110d6acbea933d5953951c1f`、`e7cf2ca48b9935b4655741798f9ca527e2330a18`、`ea5acc3b455b9d973a8a2a40ed8f4617add417c6`、`6a7ccd952a61fb4d41b1a3cfec9d744ca10c88b9`、`0d244902559cfe626d76b837ff490ea469fa17b1`、`7f532aa1bd474b55fb50ba169b950a723e2383a5`、`801c4b937ef8d3f218429548662f4509d12e67f5`、`0156a987f95d464c5266f5d2567e903edb7cbc2c`、`750b7b649fc7144c05a40319099a7000a5db8391`、`00fbb2489f62183d2dd45f6d4fb8f9b014d7a885`；共享执行协调器及项目 alias 路由提交：`063b0c64a755ac09cc99ba4185bde32db0165929`、`9befd7a453fd665af06c68b1c1660cc230ecaa68`、`c0b01dfa8a0bda20ddc7fa8be44f5f97266d95f8`、`19c38593f099147efb6b6abe0abef94e6f5f860b`、`3d209ff40f7a4bdc24b47833d2d53ec8484ba871`、`cd09ed083bb30e98450048422b222ea1e6f1116d`、`a83736ad81f882cd32693055287ce772656f72ec`、`905b64efb9aa3791d58c07cc94cbbfa5f629a399`、`ecd5d09163253430c2c66e32f51a5b396a4d0ed2`、`9432deceb4c69421e61c843737b0b2eeef17319d`、`6885027ab806c7c580ea39e32e9592a10a174705`。
CI Run `46673619710`、`46674351048`、本轮最终 Run `46677120565`：gofmt、`go test ./...`、`go vet ./...` 全部通过。

边界：本里程碑交付的是显式 Host/Loader 桥接 API，不代表 VBA 源码中的跨项目限定调用已可执行；Option Private Module 的外部可见性已在 Host/Loader API 中拒绝；源码级限定调用与 A->B->A 端到端递归/异常验证、Windows Office 差分仍待完成。


#### P3-19 — 源码级 Project 限定过程调用基础接入（2026-12-02）

- [x] 在 Interpreter 的 CallExpression 分派中识别 `ProjectAlias.ModuleName.ProcedureName(...)` 三段限定调用，并通过已注册的 project alias 路由到目标 EvaluationContext。
- [x] 保留既有调用方参数绑定路径：调用方负责表达式求值与 ByRef lvalue 解析，目标上下文负责过程帧、模块变量、Option、Static 和 UDT 声明作用域。
- [x] 源码级回归覆盖跨项目 Function 调用、标量 ByRef 写回、目标项目模块变量状态，以及 Private procedure / Option Private Module 拒绝。
- [x] 补齐源码级跨项目 Public UDT ByVal/ByRef/Function 返回组合的端到端验收：导入目标项目类型声明，ByRef 修改写回，ByVal Function 返回保持原 Project/Module/Type identity，修改返回副本不污染源变量（Go 1.23 CI Run 46736559509 通过）。
- [x] 覆盖跨项目命名参数重排、Optional Missing 占位和 ParamArray 尾参打包；调用方参数绑定结果由目标项目过程帧消费，Go 1.23 CI Run 46737664964 通过。
- [x] 覆盖源码级 A→B→A 嵌套调用；A/B 项目含同名 Api 模块，验证 alias 路由、目标上下文隔离和共享调用深度/调用栈正常归零（Go 1.23 CI Run 46737664964 通过）。
- [x] 覆盖目标项目运行时错误传播、调用帧 unwind，以及错误后继续执行后续正常跨项目过程（Go 1.23 CI Run 46737664964 通过）。
- [x] 为 Go panic 注入路径增加可控测试夹具，验证跨项目 panic 后 defer 恢复 currentModule、Variables、Options、Static、错误处理状态、调用栈与协调器帧（Go 1.23 CI Run 46739192285 通过）。
- [ ] 在 Windows Microsoft Office VBA 中差分验证跨项目调用、命名参数、Optional/ParamArray、错误处理与可见性语义。
- [x] 在跨项目目标过程运行期间捕获共享错误帧快照，验证调用者→被调用者的嵌套顺序、模块/过程归属、大小写不敏感 alias 路由，以及错误传播后的帧清理（Go 1.23 CI Run 46740362121 通过）。
- [x] 验证跨项目 ByVal Variant 数组参数的可变数组存储隔离：目标项目修改数组元素不回写调用方数组；通过真实 VBA 源码调用链验收（Go 1.23 CI Run 46740362121 通过）。
- [x] ProjectExecutionCoordinator 在首次过程帧进入时冻结整个项目引用图；执行结束后仍禁止增删引用，重复 alias 诊断优先级保持兼容（Go 1.23 CI Run 46739192285 通过）。
- [x] 支持首次执行前多个 alias 指向同一目标项目，并验证所有 alias 共享同一 coordinator；已执行目标不得并入其他项目图，失败不污染调用方注册表（Go 1.23 CI Run 46739192285 通过）。
- [x] UseProjectExecutionCoordinator 采用全图预校验后统一提交的事务式重绑定；验证后代上下文冻结时不会产生部分 coordinator 替换（Go 1.23 CI Run 46739192285 通过）。

实现提交：`9a06e7b7fb961a58d2fe0ccd4a617581d3fc08a5`；源码级测试提交：`4c9fa03a30865e035839540f54488ef7fd8158b8`；格式修正提交：`267af5a01c1546f103bf53197992aca98818c855`、`893143d3f0e3220c8236e7b59198bf24d1a4a824`。最终 CI Run `46735628366`（Go 1.23）Check formatting、`go test ./...`、`go vet ./...` 全部通过。

当前任务登记统计：274/432（63.4%）。注意：本节拆分新增 5 项、完成 3 项；整体百分比只表示 DEVELOPMENT_PLAN 显式复选框交付率，不表示 VBA/Office 兼容率。

### P3-19 — 跨项目数组 ByRef 参数语义扩展（2026-12-02）

- [x] 增加跨项目同名 UDT 数组身份冲突验收：两个 Project 分别声明同名 Record，ByRef 数组参数按声明 identity 拒绝错配，callee 不进入且 caller 数据不变（Go 1.23 CI Run 46771458628 通过）。

- [x] 源码级跨项目调用支持声明数组整体 ByRef：目标过程可修改多个元素，调用方数组共享同一存储；覆盖固定/动态数组、多层过程转发及二维非零下界数组（Go 1.23 CI Run 46768939764 通过）。
- [x] 源码级跨项目调用支持数组元素 lvalue ByRef，并验证额外括号强制按值与整个数组 ByRef 的区别；整个数组经额外括号不得被接受为 ByRef 数组；补齐 UDT 数组元素字段 lvalue（items(1).Count）写回（Go 1.23 CI Run 46768939764 通过）。
- [x] 扩展跨项目数组类型矩阵：Long/String/Variant/UDT 元素约束、上下界与维数不匹配、未声明数组、ByVal 声明数组拒绝、ByVal Variant 数组副本隔离；String() 正反向类型匹配、非零下界写回及 ByVal String() 拒绝由源码级跨项目回归覆盖（Go 1.23 CI Run 46770898967 通过）。
- [x] 对数组参数绑定失败增加目标过程未进入断言，并验证 caller/callee/coordinator 状态无残留；同时检查 Variables、Options、currentModule、callStack、coordinator frames/depth 和 callee Static-local 未被污染（Go 1.23 CI Run 46770052920 通过）。

本轮新增源码级测试：
- TestSourceLevelCrossProjectByRefArrayAndElementWriteBack：同一跨项目调用链覆盖整个数组 ByRef 与数组元素 ByRef 写回。
- TestSourceLevelCrossProjectParenthesizedArrayByRefIsRejected：覆盖额外括号数组实参拒绝路径。
- TestSourceLevelCrossProjectByRefMultidimensionalArrayPreservesNonZeroBounds：覆盖二维数组、负下界和非零下界的跨项目 ByRef 写回。
- TestSourceLevelCrossProjectByRefArrayRankMismatchDoesNotEnterCallee：数组秩不匹配在过程体进入前拒绝。
- TestSourceLevelCrossProjectByRefUDTArrayPreservesForeignDeclarationIdentity：验证外部 Public UDT 数组 ByRef 的声明身份校验及字段写回。
- TestSourceLevelCrossProjectByValVariantArrayPreservesObjectReferenceIdentity：验证 ByVal Variant 数组复制存储时保留宿主对象引用身份。
- resolveUDTFieldParent 现在可通过 CallExpression/IndexExpression 解析数组元素 UDT 的字段存储，修复 items(1).Count 被误判为宿主对象成员的问题。
- ByRef 数组绑定现在校验已分配数组的维数（rank）；只比较维数，不要求调用方数组的上下界与形参声明的示例边界一致；未分配动态数组暂时没有运行时 bounds，跳过此项 rank 检查。

当前登记任务统计：276/436（63.3%）。本工作包四项中前两项已验收，数组类型矩阵及绑定失败后的完整状态无残留仍待完成；此统计仅表示计划任务交付率，不代表 Office VBA 兼容率。基础固定数组/元素/括号测试提交 67a3fc378df2bb736545b68b93dd6b5c30df3df0 对应 Go 1.23 CI Run 46742724993 已通过；动态数组转发/错误绑定隔离补充提交 63c205ebfa5f00172e455c92545d527e88fd6951 对应 Run 46742954234 的 format、test、vet 全部通过；本轮最终代码与测试提交 c3c01698439251faee7d2b90698bcc2c9f6d0506 对应 Go 1.23 CI Run 46768939764 的 format、test、vet 全部通过。



### P3-19 追加验收记录（2026-12-02）

- Variant 数组 ByRef 增加双向测试：Variant() 可接收 Variant 数组并保留元素子类型；Variant() 不接受 Long() 等强类型数组。类型不匹配在过程进入前拒绝。
- 未分配动态数组 ByRef 增加跨项目测试：调用方声明 Long() 但尚未 ReDim，目标过程通过 ByRef 参数执行 ReDim 并写入，调用方观察到相同分配结果。
- 修复过程绑定的副作用顺序：所有参数验证和绑定成功前，不再创建 module/class procedure Static-local 环境；失败调用不会留下空的 Static-local 条目。
- 新增状态快照测试：参数绑定失败后验证 caller/callee 的 Variables、Options、currentModule、callDepth、callStack、共享 coordinator depth/frames 均恢复；callee Static-local 未创建，目标过程体未执行。
- 代码提交：Variant 数组约束 `5252d064b95c27b2d500a46d98d04eef264f3145`；动态数组/Variant 类型回归 `437b14bc7dbac5de7ea9d1a91dfa7c196ccb3dc4`；Static-local 延迟创建 `87f5d1345fe354a85f26ed009d1cd3314130c150`；状态回归 `628d60d31ec227723d3d7143a1ac1401d21ff924`；Variant 数组正向子类型回归 `9587203eb2b0c729aa199cb30242c1942e3d31ad`。
- 对应 Go 1.23 CI Runs `46769726088`、`46769766242`、`46769845045`、`46769890169`、`46770052920` 均通过 format、`go test ./...`、`go vet ./...`。
- P3-19 当前四项中前三项已完成，数组类型矩阵仍未完成；计划统计更新为 277/436（63.5%）。该比例只代表显式任务交付率，不代表 Office VBA 兼容率。


#### P3-19 — 跨项目数组类型矩阵验收补充（2026-12-02）

- 新增 `TestSourceLevelCrossProjectStringArrayByRefTypeAndBoundsMatrix`，补齐 String() 数组的 ByRef 正向写回、负下界/非零上界保持、Long() → String() 类型错配拒绝，以及 ByVal String() 声明数组拒绝。
- 与已有 Long()、Variant()、Public UDT() 数组测试合并后，覆盖强类型数组与 Variant 数组的元素类型约束；已分配数组 rank 检查、未分配动态数组由 callee ReDim、ByVal Variant 数组副本隔离和宿主对象引用身份也有独立回归。
- 最终代码提交：`8e6a9c69ae874250217982aabc1f2debee937277`；Go 1.23 CI Run `46770898967` 的 Check formatting、`go test ./...`、`go vet ./...` 全部 success。
- 本项勾选后，计划统计为 **278/436（63.8%）**。这只是显式任务交付率，不是 Microsoft VBA/Office 兼容率。


#### P3-19 — 跨项目同名 UDT 数组身份冲突（2026-12-02）

- 新增 `TestSourceLevelCrossProjectByRefUDTArrayRejectsSameNamedForeignDeclaration`：两个独立 Project 各自声明同名 `Record`，调用方将本地 `Record()` 数组传给目标项目的 `ByRef items() As Record`。
- 绑定阶段按 UDT declaration identity 而不是名称判断，返回 `ErrUDTTypeMismatch`；目标过程入口计数保持 0，调用方数组字段值保持原值。
- 最终代码提交 `5ef0af0fa5f6905904ef1866d6bf04e693c3847f`；Go 1.23 CI Run `46771458628` 的 Check formatting、`go test ./...`、`go vet ./...` 全部 success。
- 本次新增一项并完成，计划复选框统计为 **279/437（63.8%）**。此为登记任务交付率，不代表 Microsoft Office VBA 兼容率。

### P3-19-NESTED-01 — 跨项目嵌套 UDT 字段 ByRef 写回（已完成）

- [x] 验证 Public UDT 依赖图导入后，调用方嵌套 UDT 字段可作为 ByRef 实参传入引用项目。
- [x] 验证被调用项目可修改嵌套 UDT 标量字段及其动态数组元素，调用方读取到完整写回。
- [x] 验证嵌套 UDT 的 Project/Module/Type 声明身份在跨项目调用后保持不变。
- [x] 通过 Go 1.23 CI 的 gofmt、go test ./...、go vet ./...。

### P3-19-NESTED-02 — 嵌套 UDT 数组字段跨项目 ByRef（已完成）

- [x] 将嵌套 UDT 的动态数组字段直接作为跨项目 ByRef 数组实参，验证目标项目元素修改写回调用方。
- [x] 覆盖负下界/非零上界数组边界保持。
- [x] 验证 Long() 嵌套字段不能绑定到 String() ByRef 数组形参，失败时目标过程不进入且原数组值不变。
- [x] 通过 Go 1.23 CI Run 46772572088 的格式、测试和 vet 检查。

### P3-19-NESTED-03 — 三层 UDT 字段链的数组元素 ByRef（已完成）

- [x] 验证跨项目 ByRef 标量参数可直接绑定到三层 UDT 字段链末端的动态数组元素。
- [x] 验证被调用过程写入后，调用方最深层数组元素读取到新值。
- [x] 验证负下界及其他数组元素保持不变。
- [x] 通过 Go 1.23 CI Run 46773362044 的格式、测试和 vet 检查。
- [x] 验证越界与未分配的深层数组元素 ByRef 在绑定阶段拒绝，类型不匹配不进入目标过程，且 caller 调用深度、执行深度和调用栈在失败后恢复（Go 1.23 CI Run 46773952355 通过）。
- [x] 为三层 UDT 深层数组元素 ByRef 的越界、未分配和类型不匹配失败路径增加目标模块 Static-local map 前后快照，验证绑定失败不会创建或替换持久化局部环境（Go 1.23 CI Run 46774953003 通过）。


### P4-17 — Optional / ParamArray 形参组合约束

- [x] Interpreter 参数绑定拒绝 Optional 参数之后出现必需参数；ParamArray 与同一过程签名中的任何 Optional 参数互斥，并继续要求 ParamArray 为末尾 Variant 参数。增加本地及跨 Project 源码级回归。
- [x] Parser 阶段检查 Optional 顺序、ParamArray 位置/类型/修饰符及 Optional 默认值约束，并为非法声明提供参数源码 Span 诊断（PAR210–PAR216）。
- [x] Semantic 模块注册阶段对宿主直接构造的 AST 执行同等签名校验；覆盖 Procedure / Event / External 声明，诊断携带形参源码 Span，Interpreter 运行时保护继续保留，形成 Parser → Semantic → Interpreter 三层防线。
- [x] Optional ByRef 参数省略时，将默认表达式求值结果作为 callee 局部值绑定，不伪造 caller ByRef 引用；沿用声明类型转换与既有执行帧清理路径，并覆盖局部修改和 Long 类型默认值转换。
- **验收范围：** IsMissing 对省略的 Optional Variant 返回 True；显式 Empty / Null 返回 False；ParamArray（包括零元素数组）IsMissing 恒为 False；ParamArray 覆盖 0 / 1 / N 个元素。Optional 与 ParamArray 分别测试，不再组合成无效 VBA 签名。
- **参考：** [Sub statement (VBA)](https://learn.microsoft.com/en-us/office/vba/Language/reference/user-interface-help/sub-statement)、[IsMissing function](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/ismissing-function)。
- **CI：** Go 1.23 Run 46776771919（提交 `f2b767a57e33e2b0212152c5f2006f6cb974a486`）Check formatting、`go test ./...`、`go vet ./...` 全部通过。


### P4-18 — Optional 默认表达式常量语义

- [x] Semantic 阶段验证 Optional 默认表达式为编译期常量：允许字面量、一元/二元常量运算、模块 Const、枚举成员（含 Enum.Member）和 VBA 内置常量；拒绝变量/未知标识符、函数调用、一般成员访问及其他运行时表达式。诊断 SEM026 使用默认表达式 Span；覆盖直接函数级矩阵及 Project 集成测试。
- **CI：** Go 1.23 Run 46785744190，Check formatting、`go test ./...`、`go vet ./...` 全部通过。
- **边界：** 此检查验证表达式形态和标识符声明类别，不执行完整常量折叠，也不验证常量表达式的最终类型/溢出；后续单独处理默认值常量求值与参数类型转换。


#### P4-18 — Optional 默认值 Const 依赖闭包校验

- [x] 对 Optional 默认值引用的模块 Const 递归检查其初始化表达式，不能仅因外层符号声明为 Const 就接受。
- [ ] 对 Const 依赖图进行循环检测；循环、缺失初始化值或依赖变量/运行时表达式时输出 SEM026。
- [ ] 对 Enum.Member 与未限定枚举成员递归校验显式枚举值；隐式枚举序号仍视为编译期常量。
- [ ] 通过 Go 1.23 CI 的格式、测试与 vet 检查。
- **范围边界：** 本项只校验常量依赖闭包，不执行数值/字符串常量折叠，也不完成目标参数类型转换与溢出诊断。


#### P4-18 — Optional 默认值常量求值器（2026-12-02）

- [x] 建立独立 ConstantValue 值模型与递归求值入口，覆盖基础整数/十六进制/浮点/字符串字面量、Const 引用、枚举显式值与隐式序号、部分内置常量。
- [x] 实现受限一元/二元运算：正负、Not、整数加减乘、浮点除法、整数除法、Mod、幂、比较、字符串拼接及基础 And/Or/Xor。
- [x] 对 Const 循环、整数加减/乘法溢出、除零和不支持的运行时表达式 fail-closed；增加 parser→semantic 的表达式测试。
- [ ] 按 VBA 类型提升和 Variant 子类型规则补齐运算矩阵；当前数值模型仍是 int64/float64 的子集，不等于 VBA 完整数值语义。
- [ ] 覆盖日期、Decimal、Currency、数值类型后缀、类型转换函数及 VBA 精度/舍入边界。
- [ ] 将求值结果接入 Optional 参数默认值语义诊断，校验默认值到形参声明类型的转换、范围和溢出。
- **CI：** Go 1.23 Run 46790462562，Check formatting、go test ./...、go vet ./... 全部通过。
- **边界：** 当前 EvaluateConstantExpression 是独立的受限子集 API，尚未接入 Optional 默认值最终类型转换；未完成 Windows Microsoft Office 差分验证。


#### P4-19 — Optional 默认值求值与形参类型转换（2026-12-02）

- [x] 在 Project Semantic 的 Optional 默认值检查中接入常量表达式求值，区分表达式类别错误、求值失败和目标类型转换失败。
- [x] 新增 SEM027：常量表达式不能在当前受支持的编译期值模型中求值（例如除零）。
- [x] 新增 SEM028：常量结果不能转换为目标形参类型或超出受支持类型范围。
- [x] 增加 Variant、Boolean、Byte、Integer、Long、Single、Double、String 的受限转换检查与范围测试。
- [x] 覆盖 Byte/Integer/Long 边界与溢出、Boolean 数值、String 转换、Variant Null、Date 暂不支持、除零。
- [ ] 按 Microsoft VBA 的官方语义补齐真实类型提升、整数舍入/溢出、String/Boolean 强制转换及所有 Variant 子类型规则；当前转换器是保守子集。
- [ ] 支持 Date、Currency、Decimal、LongLong、LongPtr 等未覆盖类型，并验证 32/64 位差异。
- [ ] 增加 Windows Office VBA 差分用例，确认默认值类型、错误编号与编译阶段行为。
- **CI：** Go 1.23 Run 46791457487，Check formatting、go test ./...、go vet ./... 全部通过。


#### P4-20 — Enum 编译期值与 Long 范围校验（2026-12-02）

- [x] Semantic 阶段逐个求值 Enum 成员，要求成员值为编译期整数常量。
- [x] 按 VBA Enum 的 Long 基础类型约束检查 -2147483648..2147483647 范围，新增 SEM029。
- [x] 验证显式值对后续隐式序号的影响，并覆盖 Long 最大值后的隐式递增溢出。
- [x] 拒绝超出上下界、浮点和字符串成员值；诊断定位到具体 EnumMember。
- [x] 修复限定 Enum.Member 求值使用临时 Symbol 导致循环引用检测失效的问题，改为复用 Scope 中稳定的 EnumMember Symbol。
- [x] 覆盖限定成员 A→B→A 循环引用及 Project Semantic 集成测试。
- [ ] 补齐 VBA Enum 对表达式类型、常量可见性、跨模块/跨 Project 引用的 Office 差分行为。
- [ ] 处理显式 Enum 成员的更复杂常量表达式与错误诊断优先级，验证是否需要与 SEM026/SEM027 去重。
- **CI：** Go 1.23 Run 46792709471，Check formatting、go test ./...、go vet ./... 全部通过。


#### P4-21 — 跨 Project Const / Enum 编译期求值作用域（2026-12-02）

- [x] 为语义 Symbol 保留声明模块作用域与 ProjectIdentity，导出符号被导入其他项目后仍可回溯其原始声明环境。
- [x] Optional 默认值的 Const 依赖闭包检查在声明项目的模块作用域中递归，允许 Public Const 依赖同模块 Private Const，同时不向消费项目暴露该 Private 名称。
- [x] 常量求值器在求值导入的 Public Const / Enum.Member 时切回声明作用域，保证私有依赖、枚举显式表达式及循环检测使用正确的源项目符号表。
- [x] 增加跨 Project 正向测试：Public Const 与 Public Enum 成员依赖 Private Const，作为消费项目 Optional 默认值时通过 SEM026–SEM029 检查。
- [x] 增加负向测试：消费项目直接引用 Private Const，以及引用 Option Private Module 中的 Public Const / Enum，均保持不可见。
- [x] Go 1.23 CI Run 46793904371：Check formatting、go test ./...、go vet ./... 全部通过。
- [ ] 支持并验证 ProjectAlias.ModuleName.PublicConst 与模块限定 Enum.Member 的常量表达式求值；继续覆盖多引用重名优先级及歧义诊断。
- **边界：** 本轮只修正已导入符号的常量依赖求值作用域；不代表完整跨 Project 名称解析、Office 常量编译行为或完整 VBA 常量表达式兼容。


#### P4-22 — ProjectAlias 限定 Const / Enum 默认值解析

- [ ] 将 `ProjectAlias.ModuleName.PublicConst` 解析为导出常量符号，并在 Optional 默认表达式中完成编译期求值。
- [ ] 将 `ProjectAlias.ModuleName.PublicEnum.Member` 解析为导出 Enum 成员，覆盖显式值和隐式 ordinal。
- [ ] 所有限定查找必须经 `ProjectReferenceResolver.ResolveQualified` 的导出视图；Private、非标准模块成员及 Option Private Module 不得暴露。
- [ ] 支持限定常量与字面量、本地 Const 的一元/二元表达式组合。
- [ ] 增加多引用同名常量、别名隔离、缺失成员、跨模块依赖与循环依赖测试。
- [ ] Go 1.23 CI 的格式、`go test ./...`、`go vet ./...` 全部通过。
- **当前实现：** 已提交限定 Const/Enum 默认值解析及基础正负向测试；等待 CI，尚未勾选完成。
- **边界：** 当前仅处理直接引用项目的显式 alias 路径；跨级依赖闭包和 Windows Office VBA 差分仍独立跟踪。


### P4-23 — 调用参数结构预检与副作用隔离
- [x] 在执行任何实参表达式前，完成参数名、重复绑定、位置/命名混用、Missing 占位符和必需参数结构校验。
- [x] 回归验证结构绑定失败不会执行前序实参中的函数调用或其他副作用。
- [x] Go 1.23 CI 的 gofmt、go test ./...、go vet ./... 全部通过（run `46796816054`）。


### P4-24 — 标准模块 Named + ByRef + Optional 集成回归
- [x] 标准模块过程覆盖 ByRef 必需参数 + 尾随 Optional 默认值，验证命名实参不同排列与调用方存储写回。
- [x] 覆盖 ByRef 与 Optional Variant 的 Missing / Empty / Null 区分，并验证每次调用的 ByRef 写回。
- [x] Go 1.23 CI run 46798100484：gofmt、go test ./...、go vet ./... 全部通过。
- **边界：** 通过 Go 单测不代表 Windows Office VBA 差分验收完成；ParamArray 0/1/N 和多层转发另列任务。


### P4-25 — ParamArray 基数与 ByRef 多层转发
- [x] ParamArray 0/1/N：0 个实参仍传递数组；1 个实参从 0 下标读取；多个实参可按顺序读取并参与计算。
- [x] A → B → C 多层 ByRef 转发保持同一调用方 storage cell，并验证最终写回。
- [x] Go 1.23 CI run 46798428379：gofmt、go test ./...、go vet ./... 全部通过。
- [ ] 验证零元素 ParamArray 的 UBound/LBound 与 Office VBA 行为，并覆盖 ParamArray 的多层转发和元素类型转换。
- **边界：** 当前仅验证解释器内部的数组形态和基本基数；不等于 VBA 所有 ParamArray 声明、数组 ABI 和 Office 版本差异均已兼容。


### P4-26 — LBound / UBound 与空 ParamArray 边界
- [x] 注册 LBound / UBound 内置函数，支持默认第一维和显式维度参数。
- [x] 覆盖零元素 ParamArray 的 LBound=0、UBound=-1，以及 1/N 元素的边界值。
- [x] 覆盖非零/负下界、多维数组、未分配数组、非数组及越界维度的错误路径。
- [x] Go 1.23 CI run 46800641957：gofmt、`go test ./...`、`go vet ./...` 全部通过。
- [ ] 与 Windows Office VBA 实测结果核对空 ParamArray 边界及具体错误号。
- **边界：** 当前返回 Long；维度参数使用现有整数转换子集。空 ParamArray 的 -1 上界是当前 runtime 数组模型的显式契约，仍需 Office VBA 差分确认错误号及版本行为。


### P4-27 — ParamArray 语义收敛与转发回归
- [x] 清理重复的 LBound / UBound BuiltinFunction 注册路径，统一由数组 intrinsic 分派处理，避免两套实现的错误语义分叉。
- [x] 覆盖 Option Base 1 下 ParamArray 仍使用 0-based 边界的行为。
- [x] 覆盖 ParamArray 元素在中间过程重新组织并转发到下游 ParamArray 的完整调用链。
- [x] Go 1.23 CI run 46801312925：gofmt、`go test ./...`、`go vet ./...` 全部通过。
- **边界：** 当前转发测试验证逐个元素展开后的传递；直接将 ParamArray 数组变量作为单一实参传递的 VBA 兼容规则仍需单独确定。


### P4-28 — ByRef 异常退出与调用方错误状态恢复（调查中）
- [x] 建立标量 ByRef 参数修改后 Err.Raise 的回归用例，验证调用方存储保留已完成写入。
- [x] 建立 ByRef 动态数组经两层过程转发后 Err.Raise 的回归用例，验证调用方 Resume Next、Err 元数据、调用栈和执行帧状态恢复。
- [ ] 待有效 Go CI 验证测试编译与运行；结合 Office/VBA 语义复核后再决定是否需要生产代码修复。


### P4-29 — 跨 Project Const / Enum 传递依赖闭包
- [x] Public Const 依赖其声明项目自身的 Project Reference 时，沿来源项目 resolver 继续解析，不复用最初消费项目的 alias 命名空间。
- [x] 覆盖跨 Project Enum 显式成员值及其后续隐式 ordinal。
- [x] 递归常量校验与求值保持同一依赖访问集，拒绝循环依赖；引用图共享 Resolver 与 ExportView 缓存，保证符号身份稳定。
- [x] 增加 Consumer → Middle → Base 多项目集成测试，并增加 ProjectA → ProjectB → ProjectA 循环依赖负向测试。
- [x] Go 1.23 CI run 46804771185：gofmt、go test ./...、go vet ./... 全部通过。
- **状态：** 已完成并通过 CI。
- **边界：** 多引用同名符号的优先级/歧义矩阵、跨 Project Enum/Const 混合循环及 Windows Office VBA 差分仍需独立覆盖。


### P4-30 — Project Reference 歧义边界与 Const/Enum 混合循环回归

- [ ] 覆盖最高优先级 Project 内同名导出歧义时，不得回退到后续 Project 的唯一同名导出。
- [ ] 覆盖首个引用项目存在唯一匹配时，即使后续项目有同名歧义也保持首个匹配。
- [ ] 覆盖前序引用项目没有匹配时，继续查找后续引用项目。
- [ ] 覆盖跨 Project Const → Enum.Member → Const 混合依赖循环，并验证产生 SEM026。
- [ ] Go 1.23 CI 的格式、`go test ./...`、`go vet ./...` 全部通过。
- **兼容性边界：** 引用顺序优先级当前按 resolver 的声明顺序实现；Windows Office VBA 对多引用同名符号的真实优先级与错误诊断仍需差分确认。

### P4-31 — Project Reference 图缓存一致性与限定类型路径

- [ ] 限定多级类型路径解析复用引用图共享的 Resolver / ExportView 缓存，不在每一跳重新构建独立符号快照。
- [ ] 增加回归测试，验证路径解析后再次取得中间 Resolver 时对象可复用，且同一引用图中的导出 Symbol 指针身份稳定。
- [ ] Go 1.23 CI 的格式、`go test ./...`、`go vet ./...` 全部通过。
- **实现说明：** 已将 `ResolveQualifiedTypePath` 的逐级构建改为调用当前 Resolver 的 `ReferencedResolver`；新增缓存身份回归测试，等待 CI 验收。
- **兼容性边界：** 本项验证的是内部引用图快照一致性，不代表 Office VBA 对跨项目类型路径的所有规则已完成差分验证。


### P6-20 — Format 数值格式指令词法边界

- [x] 区分普通百分号/千位逗号/小数点与引号字面量、反斜杠转义内容；增加源码级转义百分比回归。
- [ ] 扩展数值格式 token 化，覆盖转义/引号包围的分组符、小数符、货币符号和科学计数法组合，并验证多段条件格式。
- [ ] 引入可由 Host Adapter 注入的 Locale Provider，定义小数分隔符、分组分隔符、日期/月名和货币格式策略。
- [ ] 使用 Windows Office VBA 参考行为验证 Format 边界；Go 1.23 CI 必须实际执行 gofmt、`go test ./...`、`go vet ./...`。
- **边界：** 当前实现仍为 invariant locale 的受限子集；不得将当前格式化结果宣称为完整 VBA Format 兼容。


### P6-21 — Format 科学计数法 token 边界

- [x] 科学计数法 E/e 与尾数小数点识别忽略引号字面量和反斜杠转义；拒绝无法识别的指数格式片段。
- [x] 增加引号内 E、转义 E、引号内小数点及科学计数法组合回归。
- [ ] 通过 Go 1.23 CI 实际执行 gofmt、go test ./...、go vet ./...；补充 Windows Office VBA 对照结果。
- **边界：** 当前仍是受限科学计数法子集；可选占位符、区域化指数格式和完整 Format grammar 尚未完成。


### P6-22 — Host Locale Provider 首批接入

- [x] 定义宿主可注入的 FormatLocaleProvider 和确定性 invariant 默认实现。
- [x] EvaluationContext 提供执行前配置入口，并校验分隔符与配置时机。
- [x] 普通数值与科学计数法 Format 输出使用宿主小数/分组分隔符。
- [x] 增加本地化数值、科学计数法、非法 provider 和执行期修改回归。
- [ ] 扩展日期/月名/星期名、货币符号与日期输入解析的 locale 数据模型，并做 Office VBA 对照。
- [ ] 运行 gofmt、go test ./...、go vet ./... 并取得可验证 CI 结果。


### P6-23 — Format 日期名称区域化

- [x] 在不破坏旧 Numeric Locale Provider 的前提下增加可选日期名称扩展。
- [x] 将 Format 日期格式器接入宿主月份和星期名称。
- [x] 覆盖扩展 Provider 与仅数字 Provider 的兼容回退。
- [ ] 后续补充区域日期解析；必须由宿主显式提供区域策略。


### P6-24 — Format 日期标点与 AM/PM 区域化

- [x] 增加可选日期标点扩展接口，保持既有 Numeric/Date Locale Provider 兼容。
- [x] 将未引用/未转义日期分隔符、时间分隔符接入宿主区域设置。
- [x] 将 AM/PM、A/P 设计符接入宿主区域设置，并保留英文回退及转义测试。
- [ ] 为 Date 默认输出提供显式宿主策略，并核对 VBA 的 Format 缺省行为。
- [ ] 补充区域日期解析、货币格式与 Windows Office VBA 差分验收。


### P6-25 — Format 货币符号宿主化

- [x] 增加可选货币符号 Provider 扩展，保持现有 Provider 源码兼容。
- [x] 在数值格式前后缀中处理未引用/未转义的 $ 货币占位符。
- [x] 覆盖正负分段、后缀货币符号、引号字面量、转义字面量及旧 Provider 回退。
- [ ] 运行 Go 1.23 CI 与 Windows Office VBA 差分；扩展货币代码、货币精度和舍入规则前先明确语义。


### P6-26 — 数值文本内置函数首批

- [x] 实现并注册 Hex、Oct：LongLong 保留 64 位，其他输入按 VBA 规则先转 Long；负数按 16/32/64 位范围生成补码，正数不补前导零。
- [x] 实现 Str，覆盖非负前导空格、负数及非有限数拒绝。
- [x] 实现 Val 十进制/指数、&H、&O 前缀和首个非法字符停止规则。
- [x] 增加内置函数表达式级回归测试与参数个数检查。
- [x] 按 MS-VBAL 校正 Hex/Oct 的 LongLong、Long、负数位宽、Null/Empty 行为，并补充边界测试。
- [x] Val 移除空格、Tab、CR、LF 后再解析数字前缀。
- [ ] 执行 gofmt、go test ./...、go vet ./...，并用 Windows Office VBA 验证数值边界、类型转换和格式细节。
- **边界：** 这是首批数值文本行为；Hex/Oct 的 MS-VBAL 基本位宽和负数补码规则已接入，但仍需 CI/Office 差分验收；Str 的浮点格式细节、Val 的类型后缀和错误行为仍待实现与差分验证。


### P6-27 — DateValue / TimeValue 区域化字符串解析
- [ ] 增加可选 DateParseLocaleProvider，保持既有 FormatLocaleProvider 的源码兼容。
- [ ] DateValue 支持宿主日期布局及日期时间布局，返回日期部分；TimeValue 支持宿主时间布局及日期时间布局，归一到 VBA 日期基准日。
- [ ] 提供 deterministic invariant fallback，覆盖 ISO、月/日/年、24 小时与 12 小时格式；不根据操作系统环境猜测区域设置。
- [ ] 覆盖旧 Provider 回退、自定义日/月/年格式、空白处理、无效输入与参数错误。
- [ ] Go 1.23 CI 实际执行 gofmt、`go test ./...`、`go vet ./...`；以 Windows Office VBA 差分结果确认解析优先级和错误行为。
- **当前边界：** 已提交首版实现和测试，但 CI/Office 差分验收未完成；Invariant 月/日/年布局存在歧义时按固定顺序解析，不代表系统区域规则。


### P6-28 — Val 基数前缀有符号解释
- [x] 根据 VBA 文档补充 Hex / Oct 前缀的 16/32/64 位有符号补码解释。
- [x] 覆盖 `Val("&HFFFF") = -1`、`Val("&HFFFFFFFF") = -1`、`Val("&O177777") = -1`。
- [ ] 完成 Val 的类型声明后缀兼容（已增加 %、&、^、!、@、#、$ 紧邻识别和目标类型范围校验；无有效数字时不识别孤立后缀；仍需验证 $、进制前缀组合、符号组合、LongLong host 位宽与完整错误映射）。
- [ ] 将 LongLong `^` 后缀的宿主位宽判断抽取为可测试策略，并在同一宿主测试 32-bit/64-bit 分支；生产逻辑仍使用 `strconv.IntSize`（提交 `c66aefe1` / `9d052b6b`）；待 Go 1.23 CI 通过后验收。
- [ ] 完成 gofmt、go test ./...、go vet ./... 与 Windows Office VBA 差分。
- **边界：** 当前基数前缀按有符号整数区间解释；超出 64-bit、前导符号与后缀组合等边界仍需差分确认。


### 2026-12-02 — Str 有效数字与科学计数法边界

- `Str` 的数值输出改为按 Double 的 15 位有效数字规则格式化；整数部分不超过 15 位时使用普通记数法，超过 15 位时使用大写 `E` 科学计数法。
- 小数绝对值较小时仍使用普通记数法，不再直接沿用 Go `FormatFloat('f', -1)` 的无限位小数输出；正数仍保留 Str 规定的前导空格，负零归一为正零。
- 新增 15 位整数边界、16 位整数科学计数法和小数小量精度回归用例。
- 依据 MS-VBAL 5.5.1.2.4 的 numeric-to-String 规则（Double 最多 15 位有效数字，整数部分超过上限时科学计数法）以及 Str 的正数前导空格规则。
- 提交：实现 `a4f900578d472bb4f24c51bbbeddfb3b6bffdfb3`；测试 `64d667d6ebb89db52bbcd2fd895c5838488aeff4`。
- 尚未运行 `gofmt`、`go test ./...`、`go test -race ./...` 或 `go vet ./...`，也未取得有效 CI Runner 结果；本批不计入已验收任务数。需继续用 Windows Office VBA 对边界值进行差分验证。


### 2026-12-02 — Val 数值前缀扫描器统一

- 将十进制/指数、八进制和十六进制数值前缀的词法边界集中到 `scanVBANumericPrefix`，返回统一的结束偏移与基数。
- `parseVBANumericPrefix` 直接使用扫描结果完成数值转换；后缀检查通过同一扫描器取得结束位置，避免转换解析与类型后缀识别出现边界漂移。
- 保留不完整指数回退规则（例如 `12E+tail` 只消费 `12`）、基数前缀只消费合法数字、无有效数字时不识别孤立类型后缀等行为。
- Val 在去除 VBA 文档明确列出的空格、Tab、CR、LF 后，统一处理剩余前导 Unicode 空白，保证数值转换与后缀扫描看到同一输入。
- 新增共享扫描器回归：小数指数、指数不完整、负十六进制、八进制遇非法数字停止、空基数前缀和非数字输入。
- 规范依据：Microsoft Learn Val 文档明确说明 Val 会在数字后识别废弃类型后缀，并列出 %、&、^、!、@、#、$；整数百分比示例及小数百分比 Type mismatch 规则。
- 实现提交：`21b915af3a3751fd320c9ee550db519e4935c627`、`ff7949a092f93f4493729f76076001e38094c2ea`；测试提交：`9cb613cd8b7016cffed2474166bf988d073cd7f8`、`99df1be83953475328ce5fa37b8ed624aa8bc432`。
- 尚未执行 gofmt / go test ./... / go vet ./...，也未取得有效 CI Runner 结果；不计入已验收任务数，进度保持 342/522（65.5%）。


### 2026-12-02 — Val 基数宽度与溢出回归

- 扩展 Val 的基数边界测试，覆盖 16-bit / 32-bit / 64-bit 有符号补码边界，以及 64-bit 最大无符号位型的负数解释。
- 增加八进制 64-bit 全 1 位型用例，确认 22 位八进制数可落在 uint64 最大值并按 64-bit 补码解释。
- 增加超过 uint64 的十六进制/八进制输入溢出测试；增加 %、& 对基数值的目标类型范围检查，以及 64-bit host 的 ^ 后缀组合测试。
- 规范依据：Microsoft Learn Val 文档确认 &HFFFF 返回 -1，并明确类型后缀及 64-bit host 的 LongLong 后缀规则；MS-VBAL Hex/Oct 规范提供 16/32/64 位补码宽度规则。Val 的 radix 输入超出 64-bit 的行为仍需 Windows Office 差分确认，当前测试按实现的 overflow contract 固化，不能视为已完成官方兼容性证明。
- 测试提交：5382957262b9ed8b21ca7d3366c675309958a8ca、54ec44ef84706320e5e6f67ea6701363ed466bc4。
- 尚未执行 gofmt / go test ./... / go vet ./...；未取得有效 CI Runner 结果。本轮不计入已验收任务数，进度保持 342/522（65.5%）。


### 2026-12-02 — Str Single 有效数字精度

- `Str` 现在按输入 Variant 子类型选择精度：Single 使用最多 7 位有效数字，Double 使用最多 15 位有效数字；原有正数前导空格、普通记数法/科学计数法边界和负零归一逻辑保留。
- 科学计数法切换阈值与定点格式的小数精度计算改为由有效数字位数驱动，不再将 Single 先转 Double 后错误地按 15 位输出。
- 新增 Single 7 位整数边界、8 位整数科学计数法、普通小数舍入和小量普通记数法测试。
- 实现提交：ee1f5288dcecfc5f9048dac817676c4ca2448fdd；测试提交：c552be9d744e2bc9f694cd075c7b204cd99eb404。
- 尚未执行 gofmt / go test ./... / go vet ./...；无有效 CI Runner 结果。未计入完成数，进度保持 342/522（65.5%）。


### 2026-12-02 — Val 单次前缀扫描

- `builtinVal` 现在只调用一次 `scanVBANumericPrefix`，随后把已确认的 token 边界传给 `parseVBANumericPrefixAt` 完成转换，并复用同一边界识别紧邻的废弃类型后缀。
- `parseVBANumericPrefix` 保留为兼容包装，独立调用时仍自行扫描；新增测试验证预扫描转换与包装函数结果一致。
- 实现提交：696267fc9c28e8a19a1c6dfd4e847e69b2e068b1；测试提交：d3ac3dd736090ce0b0587c45608ca9e60202a6ef。
- 尚未执行 gofmt、go test ./...、go vet ./...；无有效 CI Runner 结果。未计入完成数，进度保持 342/522（65.5%）。


### 2026-12-02 — Str 特殊 Variant 与固定点数值规则

- `Str` 增加 MS-VBAL 特殊值分支：Null 原样返回 Null；Error 值返回 `Error ` 加错误码字符串；Date 直接执行 Variant 到 String 的 Let-coercion，不再错误地先转换为 Double/OA 日期序列。
- 补充 Currency 与 Decimal 的回归输入，明确它们仍按数值而非货币格式处理，遵循 numeric-to-String 的 15 位有效数字规则；不能为了保留固定点 scale 而输出完整 28/29 位。
- 依据 MS-VBAL Str 语义与 Let-coercion 规则。实现提交：b5d6d5b6a83b0f448d11bcff3ca22f93029b9ab8；测试提交：1e2eb9bc6c3e7b3a58209196a9a6280254fcde54；固定点规则校正提交：cb8e663509a2bf3ca039712b3708b00d58cd7a08、92cee6f9be12a6b73a017381cf6d50f02b1f53c5。
- 尚未执行 gofmt、go test ./...、go vet ./...；无有效 CI Runner 结果。未计入完成数，进度保持 342/522（65.5%）。

### P4-05 — Err 编号与描述映射一致性补充（2026-12-02）

- [x] 修复解释器已知错误编号与 Description 不一致的问题：已识别的 VBA 错误在 Host 未提供自定义描述时采用 ErrorDefinition 规范文本。
- [x] 保留 Host 显式提供的 Description、Source、HelpFile、HelpContext 和 Cause。
- [ ] 在有效 Go 1.23 CI Runner 上执行 gofmt、go test ./...、go vet ./...；当前最近 Run 46887141489 未分配 Runner，不能作为验收结果。
- 提交：实现 11870bad0d02615e09084e022bcdc083cb10e2a9；测试 bdb123a426f6ab71b34480d1d350ae9da181e35a。
- 边界：本项只修正已识别错误的 Description 一致性，不代表完整 VBA 错误号目录或所有 Go/Host 错误已完成分类。

### P4-05 — Err.Raise 可选参数继承（2026-12-02）

- [x] 遗漏的 Source、Description、HelpFile、HelpContext 继承当前 Err 状态。
- [x] Missing 视为省略；Empty 视为显式参数，按 VBA 转换规则覆盖已有值。
- [x] 新增遗漏参数继承与显式 Empty/0 覆盖测试。
- [ ] 等待有效 Go 1.23 Runner 对 gofmt、go test ./...、go vet ./... 验收。Run 46887773061 的 Attempt 2 仍未分配 Runner（runner_id=0、steps 为空）。
- 提交：实现 0e1959bfbe5a59cd685607ad261c25bd2e16ef9e；测试 00493e8ddfcafd06cf158babd8c525c6ffde1708。
- 规范：MS-VBAL Raise 规定省略参数继承 Err 对象中未清除的属性。


## 2026-12-03 — 显式布局 UDT 文件 codec（实现层，待 Office 差分验收）

- 新增 internal/interpreter/vba_udt_file_codec.go：使用 Host/VBA 布局解析器提供的字段偏移、字段 Kind 和记录总长编码/解码 UDT；不使用 Go struct 内存布局，也不自行猜测 Office 对齐规则。
- 当前 codec 支持固定宽度标量字段，保留 UDT 类型名与 destination identity；支持显式 padding；校验字段重名、字段区间越界、字段重叠、值/布局类型不一致及截断记录。
- 新增 vba_binary_codec_test.go 测试：显式偏移与 padding 往返、UDT identity 保留、重叠/越界/重复字段拒绝、类型不匹配及截断记录拒绝。
- 代码提交：e5eec44（codec）、7af18c7（测试）。尚未接入 VBA Put/Get 语句执行链；尚未使用 Microsoft Office 实测确认具体 UDT 字段偏移/对齐，也不覆盖固定长度 String、数组字段、嵌套 UDT、指针/对象字段。
- 该工作属于 codec 基础能力，不登记为完整 UDT 文件 I/O 兼容项；总体验收进度保持 342/524（约 65.3%）。
- [ ] P6-09-UDT-FILE-CODEC 将显式布局 UDT codec 接入 Binary/Random Get/Put；实现 VBA 声明字段布局解析与 Office 差分验证（当前仅固定宽度标量字段 codec 基础层）


## 2026-12-03 — UDT Random 记录读写接入

- 清理上一轮重复新增的 `vba_udt_file_codec.go` 及其重复测试，统一使用既有 `VBAUDTLayout`（支持固定宽度标量、明确声明的 ASCII 固定长度 String、定界固定数组、嵌套 UDT）。
- 新增 `EvaluationContext.PutFileUDTRecord` / `GetFileUDTRecord`，通过 Random 记录 API 读写 UDT；要求布局长度与 Random 记录长度严格一致，避免隐式 ABI 对齐或补齐。
- Get 更新目标 UDT 的现有字段，不整体替换 destination，因此顶层和嵌套 UDT 的 declaration identity 得以保留。
- 新增 Random UDT 读写往返、嵌套 identity、记录长度不匹配、类型不匹配测试。
- `NewVBAUDTLayout` 增加 16 MiB 记录上限，避免恶意/错误大 offset 导致超大内存分配，并添加边界测试。
- 尚未接入 VBA 源码 `Get #` / `Put #` 语句 AST 执行链，也未通过 Office 实测确认 ABI 布局；本次是可供执行层调用的 typed Random I/O API。

- [ ] 将 UDT Layout Resolver 绑定到 UserTypeDeclaration 与项目语义解析，并接入 VBA `Get #` / `Put #` 语句执行链；完成 Office 32/64 位差分样例。


## 2026-12-03 — VBA 源码 Get/Put 的 UDT identity 修复

- 检查发现 UDT 的显式布局已能在 `executeGetFile` / `executePutFile` 使用，但 Get 分支调用 `DecodeVBAUDTValue` 创建匿名新 UDT，随后赋值会丢失原目标声明 identity（嵌套 UDT identity 也可能丢失）。
- 修复 `executeGetFile`：改为 `decodeVBAUDTInto(layout, current, data)`，在既有目标 UDT 副本上逐字段更新，并递归复用嵌套目标字段，从而保留顶层及嵌套 identity。
- 新增源代码级 Random `Put #` / `Get #` 集成测试，覆盖嵌套 UDT、记录长度大于布局长度的 padding、读回字段值和两层 declaration identity。
- 当前 UDT Get/Put 仍依赖显式 `RegisterVBAUDTLayout`；尚未从 `UserTypeDeclaration` 自动解析字段偏移。布局 ABI、String 编码与 Office 32/64 位差分仍待验证。
- 本轮只修复已存在的 UDT Get 路径，不增加兼容任务完成计数；登记进度沿用 342/524（65.3%），仅为历史登记任务交付率。

- [ ] 从 UserTypeDeclaration 和字段 TypeReference 自动构建 UDT layout；为字段 offset 引入明确的 VBA ABI profile，接入源码级 Get/Put 并完成 Office 差分测试。


## 2026-12-03 — UDT Layout 与声明字段类型一致性校验

- `RegisterVBAUDTLayout` 不再只核对字段名称；现在同时校验字段声明类型、数组/标量形状，以及嵌套 UDT 声明名称。
- 新增 intrinsic 类型名到 runtime Kind 的明确映射（Boolean、Byte、Integer、Long、LongLong、Single、Double、Currency、Date、String，含已支持的类型后缀）。未知别名、Variant/Object 字段和无法确认的类型不会被猜测成某种二进制布局。
- 新增测试覆盖同字节宽度但语义不同的 Long/Double 字段布局误配，以及数组声明被错误注册为标量布局。
- 这项校验仅验证声明类型契约，不推断字段 offset、alignment、固定字符串长度或 Office ABI；这些仍需显式布局或后续 ABI profile。未增加登记完成任务数。


## 2026-12-03 — 基于显式 ABI Profile 的 UDT Layout Resolver

- 新增 `VBAUDTLayoutProfile` 与 `BuildVBAUDTLayout(moduleName, typeName, profile)`，可从模块已注册的 UDT 声明递归构建标量字段和嵌套 UDT 的显式布局。
- 字段偏移按调用方提供的 FieldAlignment 计算，聚合对齐由 StructAlignment 与字段最大对齐共同确定；profile 必须显式提供，且对齐值限制为 1/2/4/8/16。没有默认 Office ABI，避免把未经验证的假设写入兼容层。
- 当前仅自动布局固定宽度标量和嵌套 UDT。数组、String（AST 尚无固定长度元数据）、Variant、Object、未知类型均明确拒绝；LongPtr 也不自动编码，因为现有文件 codec 尚无明确目标位数表示。
- 新增测试覆盖递归嵌套布局、字段 offset、结构尾部 padding、缺失 ABI 对齐配置，以及不支持字段元数据的拒绝行为。
- 该 API 目前构建并返回布局，不自动注册到全局 UDT layout registry；调用方应确认 ABI profile 后再显式注册。没有计入 VBA/Office 兼容完成任务。


## 2026-12-03 — ABI 尾部 padding 注册一致性修复

- 修复 `RegisterVBAUDTLayout` 重新校验布局时丢失 ABI profile 聚合尾部 padding 的问题。现在重新校验字段跨度后，会保留调用方显式给出的合法 aggregate size，并拒绝小于字段末端或超过 16 MiB 的尺寸。
- 增加测试确保 Byte 字段在 8 字节结构对齐 profile 下，构建得到的 8 字节布局注册后仍为 8 字节，而不是缩回 1 字节。
- 自动布局计算也增加对齐后记录尺寸上限检查。


## 2026-12-03 — UDT 固定数组与固定长度字符串元数据

- AST `TypeReference` 新增 `FixedLength` 表达式，解析器支持 `As String * N`，保留长度表达式与源码跨度。
- UDT 字段解析现在正确标记数组字段 `IsArray`。
- UDT Layout Resolver 支持纯整数/一元负号/括号包裹的整数数字面量数组边界，并生成多维数组布局；不执行任意表达式，也不擅自读取模块常量。
- 支持 `String * N` 的受限布局路径，但必须由 ABI profile 显式选择当前 codec 支持的 ASCII 编码，并提供 String 字段对齐；长度作为固定字节宽度。此限制不代表已验证 Microsoft Office 的所有字符串 ABI。
- `RegisterVBAUDTLayout` 校验数组维度数量、上下界与声明一致；固定 String 长度与布局字节宽度一致且编码为 ASCII。
- 新增解析、数组/字符串布局及注册测试。需要 Go 1.23 CI 正常执行后才能确认编译/测试通过。


### P6-CLASS-LIFECYCLE-CLEANUP-UNIFIED — 类实例释放路径统一收敛（2026-12-03）
- [ ] 在 Go 1.23 环境完成 gofmt、针对性生命周期测试、go test ./... 与 go vet ./...；确认无 Runner 的 Actions failure 不再阻塞验收。
- [ ] 在未初始化实例与无 Class_Terminate 两条释放路径统一调用 finishDispose，并通过重复释放及 WithEvents 解绑回归。
- **实现状态：** 代码与测试已提交到 main；尚未取得真实 Go 执行结果，按验收规则保持未完成。

### P6-ASNEW-CLASS-FIELD-ALIAS-LIFETIME — As New 类字段重置与别名生命周期（2026-12-03）
- [ ] 验证类字段重复读取、拒绝不兼容对象赋值后的状态保持、Set Nothing 后重新实例化。
- [ ] 验证父实例释放不隐式释放仍被外部别名引用的子对象；在无引用计数模型前不引入自动析构。
- **实现状态：** 已扩展源码级回归测试，等待 Go 1.23 实际执行；不代表自动析构/引用计数已经实现。

### P6-EVENT-DISPATCH-SNAPSHOT — RaiseEvent 分发快照语义（2026-12-03）
- [ ] 分发开始时固定本轮 handler 列表及注册顺序；回调期间新增/取消订阅只影响后续 RaiseEvent。
- [ ] 验证回调中取消后续 handler、动态新增 handler 时，本轮与下一轮分发结果稳定。
- **实现状态：** 已实现 handler 快照和顺序分发，并新增回归测试；等待 Go 1.23 执行验收。

### P6-EVENT-DISPATCH-REENTRANT-RELEASE — 回调重入释放事件源（2026-12-03）
- [ ] 事件回调可以显式释放事件源；释放完成后，当前快照中尚未执行的 handler 不再调用。
- [ ] 验证重入释放不会导致监听器清理、取消订阅闭包或事件调用栈崩溃。
- **实现状态：** 分发循环增加 disposed 检查，并新增重入释放回归测试；等待 Go 1.23 执行验收。

### P6-WITHEVENTS-ATOMIC-REPLACEMENT — WithEvents 绑定替换回滚（2026-12-03）
- [ ] 替换绑定时先完整建立新订阅；任一事件订阅失败时回滚新订阅并保留旧字段值、旧订阅和 generation。
- [ ] 成功替换后再移除旧订阅，且旧事件不得继续触发 sink。
- **实现状态：** 现有实现采用先建立新订阅、写入字段成功后再取消旧订阅；新增缺失事件导致替换失败的回归测试，验证旧绑定保留、新订阅回滚。等待 Go 1.23 执行验收。

### P6-WITHEVENTS-SUCCESSFUL-REPLACEMENT — 成功替换后的旧源隔离（2026-12-03）
- [ ] 成功替换后旧源所有事件订阅均移除，新源订阅全部生效。
- [ ] 验证旧源后续事件不再改变 sink，新源事件正常更新 sink。
- **实现状态：** 增加成功替换端到端回归覆盖；现有 generation guard 保留，待 Go 1.23 执行验收。

### P6-CLASS-INVOKE-CONTEXT-RESTORE — 类过程调用上下文恢复（2026-12-03）
- [ ] 类过程返回运行时错误后，调用方 Variables、procedures、Options、currentModule、currentObject 全部恢复。
- [ ] 使用 defer 确保非正常退出时也恢复共享 EvaluationContext 调用帧。
- **实现状态：** invokeBound 改用 defer 恢复调用方上下文；新增过程执行失败后的状态回归测试，待 Go 1.23 执行验收。

### P6-EVENT-HANDLER-ERROR-RECOVERY — 事件回调错误传播与恢复（2026-12-03）
- [ ] RaiseEvent 将 handler 错误包装返回，调用方可用 errors.Is/errors.As 检查根因。
- [ ] 当前分发遇到 handler 错误后停止后续 handler；移除故障订阅后，后续 RaiseEvent 可正常继续。
- **实现状态：** 新增错误传播、短路与下一次分发恢复测试，待 Go 1.23 执行验收。

### P6-ASNEW-RETRY-FAILED-CONSTRUCTION — As New 子对象构造失败重试（2026-12-03）
- [ ] As New 类字段首次惰性构造失败时，不缓存 Nothing 或半初始化对象。
- [ ] 修复构造依赖后再次读取应重试，并在成功后稳定返回同一实例。
- **实现状态：** 新增字段数组边界依赖缺失/补齐的端到端回归测试；现有闭包仅在 newClassInstance 成功后写入 stored，待 Go 1.23 验收。

### P6-WITHEVENTS-NESTED-CALLBACK-FRAME — WithEvents 嵌套回调执行帧隔离（2026-12-03）
- [ ] 外层 WithEvents handler 触发另一对象事件时，内层 handler 在自己的类实例上下文执行。
- [ ] 内层事件返回后，外层 handler 恢复自己的 currentObject、Variables 和过程注册表，继续执行后续语句。
- **实现状态：** 新增双 WithEvents 源嵌套触发回归测试，验证内层执行后外层仍可更新字段；依赖 invokeBound defer 恢复机制，待 Go 1.23 验收。

### P6-WITHEVENTS-CALLER-RESUME-NEXT — 事件回调错误与调用方错误处理（2026-12-03）
- [ ] WithEvents handler 未处理的 VBA RuntimeError 应沿 RaiseEvent/调用链返回，并由触发事件语句所在过程的 On Error Resume Next 接管；Err 元数据与调用方执行帧必须保留。
- **实现状态：** 新增显式 Err.Raise 777 的集成回归测试，覆盖调用方继续执行、Err.Number 保留及调用帧恢复，待 Go 1.23 CI 验收。

### P6-WITHEVENTS-HANDLER-LOCAL-RESUME-NEXT — 事件处理器局部错误处理（2026-12-03）
- [ ] WithEvents handler 自身的 On Error Resume Next 应只处理当前 handler 过程中的 VBA 错误，不得泄漏到触发事件的调用方。
- [ ] handler 在错误后继续执行，事件分发正常返回，调用方执行帧与错误处理状态正确恢复。
- **实现状态：** 新增显式 Err.Raise 777 的 handler-local 集成测试，验证错误后继续赋值、调用方 resumeNext 不被污染，待 Go 1.23 CI 验收。

### P6-WITHEVENTS-NESTED-HANDLER-RESUME-NEXT — 嵌套事件错误由外层 handler 接管（2026-12-03）
- [ ] 外层 WithEvents handler 的 Resume Next 能接管其触发的内层事件 handler 未处理错误，并从触发内层事件的下一条语句继续执行。
- [ ] Err.Number/Source/Description 保留内层错误元数据；Resume Next 状态不泄漏到根调用方，所有执行帧字段正确恢复。
- **实现状态：** 已新增源码级集成测试，覆盖 Err.Raise 778、外层 handler 后续赋值、Err.Number/Source/Description 保留与根调用帧恢复；测试已升级为 `On Error GoTo Failed` + 标签读取错误元数据 + `Resume Next`（提交 f81a14e、58a3b03、e52cfb9）。另增加处理器自身 `On Error GoTo Failed` / `Resume Next` 局部处理测试（`TestWithEventsHandlerGoToResumeNextHandlesItsOwnError`，提交 cd8d77c），并验证局部恢复后 `Err.Number=0`、`Error()` 保留最近错误描述（提交 d090fdd）。待可诊断 Go 1.23 CI 验收，暂不勾选。


### P6-WITHEVENTS-UNICODE-FOLD — Unicode 标识符大小写折叠与事件处理器匹配（2026-12-03）
- [ ] WithEvents 字段名与事件处理器名前缀完成 VBA 大小写不敏感匹配后，事件名后缀必须从同一规范化标识符中提取，不得使用原始 UTF-8 字节长度切片。
- [ ] 增加 Kelvin sign（K）大小写折叠回归测试，验证 `Key` 字段能正确绑定 `key_Changed` 处理器并接收事件。
- **实现状态：** `internal/interpreter/events.go` 已改为从规范化的 `procedureName` 提取事件后缀；`internal/interpreter/with_events_test.go` 新增集成回归测试。代码提交 1833ec89、测试提交 0612f1c9；待 Go 1.23 CI 验收。


### P6-COLLECTION-UNICODE-KEYS — Collection 键的 Unicode 大小写不敏感语义（2026-12-03）
- [ ] Collection 的键查找、重复键检测、Before/After 锚点查找与 Remove 使用一致的 VBA 大小写不敏感比较。
- [ ] Kelvin sign（K）与 ASCII k/K 的 Unicode 折叠回归测试覆盖完整键操作路径。
- **实现状态：** 现有 `strings.EqualFold` 路径已增加 `TestCollectionKeysUseUnicodeCaseInsensitiveComparison`，覆盖查找、重复检测、Before 插入与 Remove。提交 `6978d96f`，待 Go 1.23 CI 验收。



### P6-COLLECTION-FOREACH-SNAPSHOT — Collection 修改期间的 For Each 快照行为（2026-12-03）
- [ ] 通过解释器端到端测试验证 Collection 枚举开始后发生 Add，不改变当前枚举快照。
- [ ] 验证新增元素不会在当前 For Each 中被再次访问，集合本身仍保留新增元素。
- **实现状态：** 新增 `TestBuiltInCollectionForEachUsesStableEnumerationSnapshot`，覆盖循环内 Add、访问次数、累计值及最终 Count。提交 `f005cf88`，待 Go 1.23 CI 验收。



### P6-DICTIONARY-ITEM-IMPLICIT-ADD — Dictionary.Item 读取缺失键的隐式添加语义（2026-12-03）
- [ ] Dictionary.Item 读取不存在的键时创建键值对，值为 Empty。
- [ ] 验证 Count、Exists、Keys、Items 均观察到新建条目。
- **实现状态：** `Dictionary.Item` 改用写锁，缺失键时保留原始 key Variant 并插入 Empty；新增 `TestDictionaryItemCreatesMissingKeyWithEmptyValue`。依据 Microsoft Learn 对 Item 属性的明确说明。提交 `ddd89e7d`、`f4ebff27`，待 Go 1.23 CI 验收。



### P6-DICTIONARY-KEY-RENAME — Dictionary.Key 索引键重命名（2026-12-03）
- [ ] Dictionary.Key(oldKey) = newKey 支持重命名已有键。
- [ ] 重命名保留关联 item 与原插入顺序。
- [ ] 不存在旧键时报错；新键冲突时拒绝且保持数据原子性。
- **实现状态：** 新增 `Dictionary.SetKey` 与解释器属性赋值入口；覆盖 Binary/Text Compare 下的重命名、大小写更新、冲突和缺失键。依据 Microsoft Learn Key 属性文档。提交 `0ee4eef8`、`99678e1e`、`a000d00a`，待 CI 验收。


### P6-DICTIONARY-COMPAREMODE-BOUNDARIES — CompareMode 宿主相关模式边界（2026-12-03）
- [ ] 统一 CompareMode 赋值入口的模式验证。
- [ ] 对 vbUseCompareOption、vbDatabaseCompare 和 LCID 比较模式提供明确的宿主能力边界，不静默降级为 Binary/Text。
- [ ] 保证拒绝不支持模式时 Dictionary 状态不变。
- **实现状态：** 新增比较模式常量与 `ErrDictionaryCompareModeUnsupported`；SetCompareMode 成为唯一验证入口，LetMember 不再使用另一套范围判断。测试 -1、2、1033 及支持模式。Microsoft 文档说明 -1/2/LCID 的宿主依赖。提交 `0c3f0b3c`、`03898b99`，待 CI 验收。


### P6-DICTIONARY-UNICODE-TEXT-COMPARE — Unicode simple case folding（2026-12-03）
- [ ] TextCompare 键比较覆盖 Unicode simple case-fold 等价类。
- [ ] 验证 Kelvin sign、长 s、希腊 sigma 等特殊大小写字符。
- [ ] 明确多字符扩展及 locale-specific 比较仍需宿主比较器。
- **实现状态：** 使用 `unicode.SimpleFold` 构造规范化键，替代 `strings.ToLower`；新增特殊 Unicode 字符及 ß/ss 不扩展测试。提交 `e801098f`、`25a274b3`，待 CI 验收。


### P6-DICTIONARY-HOST-COMPARER — 宿主键比较器注入（2026-12-03）
- [ ] 为 Dictionary 增加可注入的键比较器接口。
- [ ] 允许宿主比较器处理 Option Compare、Access DatabaseCompare 和 LCID 模式。
- [ ] 确保比较器只能在字典为空时替换，避免索引失效。
- **实现状态：** 新增 `DictionaryKeyComparer`、`NewDictionaryWithKeyComparer`、`SetKeyComparer`；默认实现继续仅支持 Binary/Text，宿主实现可处理 -1、2、LCID。新增宿主比较器和锁定行为测试。提交 `e3ca5f07`、`7ae475e2`，待 CI 验收。


### P6-DICTIONARY-HOST-COMPARER-WIRING — 比较器接入解释器对象工厂（2026-12-03）
- [ ] EvaluationContext 支持配置 Dictionary host comparer。
- [ ] 内置 Dictionary / Scripting.Dictionary 工厂使用配置的 comparer。
- [ ] 验证宿主 CompareMode 与默认 portable 模式隔离。
- [ ] 验证 Dictionary Object Item/Items/SetItem 保留宿主对象身份。
- **实现状态：** 新增 EvaluationContext.SetDictionaryKeyComparer，并使内置工厂在实例化时读取配置；新增解释器集成测试及对象身份测试。提交 `072f6663`、`ec83362a`、`0701039e`、`ea2fb0e1`，待 CI 验收。

- **补充修正：** 复核发现 `Scripting.Dictionary` 工厂仍使用默认构造，已修复为与 `Dictionary` 别名工厂一致地读取上下文 comparer，提交 `2612c341`。

### P6-DICTIONARY-COMPARER-ERROR-PROPAGATION — 宿主比较器错误链与工厂别名回归（2026-12-03）
- [ ] 验证宿主 comparer 的错误通过 Add、Exists、Item、SetItem、SetKey、Remove 完整保留，且失败操作不改变 Dictionary 状态。
- [ ] 验证 Dictionary 与 Scripting.Dictionary 两个内置激活名称均使用 EvaluationContext 配置的 comparer。
- **实现状态：** Dictionary.key 为 comparer 错误增加上下文包装并保留 errors.Is 错误链；新增 Runtime 操作矩阵测试和 Interpreter 双别名端到端测试。提交 89bd10d3、74127fc8、e00e340e；待 Go 1.23 CI 实际执行验收。

### P6-DICTIONARY-INDEX-SCAN-ATOMICITY — 比较器扫描失败的变更原子性（2026-12-03）
- [ ] SetKey 在扫描有序键索引时，宿主 comparer 报错必须原样保留错误链，且不得修改 map 或 keys。
- [ ] Remove 在扫描有序键索引时，宿主 comparer 报错必须原样保留错误链，且不得删除 map 条目或有序键。
- **实现状态：** SetKey/Remove 已改为先完成索引定位和全部 comparer 检查，再执行数据变更；扫描错误通过 %w 包装返回。新增两项可注入第 N 次调用失败的回归测试。提交 c57e6290、8506d06d；待 Go 1.23 CI 实际执行验收。

### P6-DICTIONARY-ITEMS-CHECKED — Items 视图错误传播（2026-12-03）
- [x] 新增 ItemsChecked()，在遍历有序键时传播宿主 comparer 错误，不再静默跳过失败键。
- [x] Dictionary.InvokeMember("Items") 改用 ItemsChecked()，保证 VBA 调用不会返回被截断的数组。
- [ ] Go 1.23 CI 执行并通过 Runtime 与 Interpreter 全量测试。
- **实现提交：** d1805727（Checked API 与调用链）；12231665、2c5b4b20（错误传播及完整快照测试）。旧 Items() 保留为兼容便利 API；新增运行时集成应使用 ItemsChecked()。

### P6-COLLECTION-OBJECT-REFERENCE — Collection 对象引用与 Nothing 回归（2026-12-03）
- [x] 验证 Collection.Add / Item / For Each 对象引用保持同一宿主对象身份。
- [x] 验证 Collection 可保存、读取和枚举 Nothing。
- [x] 验证 SetDefaultWithArguments 写入对象引用及 Nothing 后，默认 Item 读取结果保持一致。
- [ ] Go 1.23 CI 执行并通过 Runtime 与 Interpreter 全量测试。
- **实现提交：** c8302f09（测试覆盖；本轮未改变生产语义）。

### P6-COLLECTION-LET-SET-VALIDATION — 默认 Item 赋值参数约束（2026-12-03）
- [x] LetDefaultWithArguments 标量赋值路径增加回归测试。
- [x] SetDefaultWithArguments 拒绝非 Object/Nothing 值，并验证失败不修改原条目。
- [ ] Interpreter 级 Let/Set 语法执行与 VBA 行为差异测试（需确认 Collection.Item 的真实 Office 行为后验收）。
- **测试提交：** 6db314bd；本轮未改变生产实现。

### P6-COLLECTION-NIL-ASSIGNMENT — nil 接收者赋值安全（2026-12-03）
- [x] LetMemberWithArguments 对 nil Collection 接收者返回 ErrCollectionIndex，不再 panic。
- [x] SetDefaultWithArguments 经共享赋值路径验证 nil 接收者错误。
- [ ] Go 1.23 CI 执行并通过 Runtime 与 Interpreter 全量测试。
- **提交：** adae6336（生产修复）；1da6ebff（回归测试）。

### P6-RUNTIME-NIL-RECEIVER — Dictionary / Collection nil 接收者一致性（2026-12-03）
- [x] 覆盖 Dictionary 公开操作在 nil receiver 下的错误返回及无害只读行为。
- [x] 覆盖 Collection 公开操作在 nil receiver 下的错误返回及无害只读行为。
- [ ] Go 1.23 CI 实际执行并通过。
- **提交：** 5b56a6c8（Dictionary 测试）；4e21ff03（Collection 测试）。

### P6-NIL-SET-ERROR-PRECEDENCE — nil 接收者 Set 赋值错误优先级（2026-12-03）
- [x] Collection.SetMemberWithArguments 在 nil receiver 下优先返回 ErrCollectionIndex，不受传入值类型影响。
- [x] Dictionary.SetDefaultWithArguments / SetMemberWithArguments 在 nil receiver 下优先返回 ErrDictionaryKeyMissing。
- [x] 增加 nil receiver + 标量 Set 的错误优先级回归测试。
- [ ] Go 1.23 Runner 实际执行 gofmt、go test ./...、go vet ./... 并通过。
- **提交：** 00667957、c2de0e3b（实现）；7d87b42f、e482e5a2（测试）。

### P6-DICTIONARY-DEFAULT-ASSIGNMENT-E2E — Dictionary 默认成员赋值端到端回归（2026-12-04）
- [x] 通过真实 VBA 语句 `dict("answer") = 42` 验证默认 Item 的 Let 分派与缺失键创建。
- [x] 通过 `Set dict("child") = child` 验证对象引用身份保持。
- [x] 通过 `Set dict("nothing") = Nothing` 验证 Nothing 子类型保持。
- [ ] Go 1.23 CI 实际执行 gofmt、go test ./...、go vet ./... 并通过。
- **提交：** fb60213164b0813c977571b6a700a1dab9b0463f。

### P6-INDEXED-PROPERTY-SET-IDENTITY-E2E — 索引属性 Property Set 端到端回归（2026-12-04）
- [x] 通过 `Set box.Item(1) = child` 验证索引属性调用 Property Set。
- [x] 通过 `box.Item(1)` 验证 Property Get 返回原对象引用，保持对象身份。
- [ ] Go 1.23 CI 实际执行 gofmt、go test ./...、go vet ./... 并通过。
- **提交：** 2494d67df2df190d4434b3dbde5971570267989b。


### P6-INDEXED-PROPERTY-READONLY-OBJECT — 只读索引对象属性错误映射（2026-12-04）
- [ ] Property Get 缺少匹配的 Property Let/Set 时，对标量、Variant、Object/类引用返回一致的只读属性错误，不落入数组字段写入路径。
- [ ] 通过解释器源码级测试覆盖索引对象属性的 Let 与 Set 两种赋值，均映射 VBA 错误 451。
- [ ] Go 1.23 CI 实际执行 gofmt、go test ./...、go vet ./... 并通过。
- **实现提交：** e44f0b79187dd896066b3818dd8fa2a4713617c6；**测试提交：** 3ed282aec02045cbde351ac5d99abfaeb46f2ff0。


### P6-WRITEONLY-PROPERTY-SET-TYPE — Write-only Property Set 类型契约（2026-12-04）
- [x] Property Set 最后一个参数即使没有 Property Get，也必须验证为 Object、Variant 或已注册类引用。
- [x] Property Let 的 write-only 标量属性不受 Property Set 引用类型规则影响。
- [x] 增加注册期正反向回归测试：Object/Variant Property Set 接受，Long Property Set 拒绝。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **实现提交：** 6ed7f41df1ab0311d889d6c7126caa0f502b6a56；**测试提交：** 0f5ab2724ac19fcd777c51e2871f7b78ad963bff。


### P6-PRIVATE-PROPERTY-SET-TYPE — Private Property Set 值类型验证（2026-12-04）
- [x] Property Set 值类型验证覆盖 Public/Default/Global 与 Private 访问器。
- [x] Private Property Set 的 Object、Variant 合法，Long 等标量拒绝。
- [x] Private Property Let 标量不受对象引用约束。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **实现提交：** 843496b42930b521dac31738521c0109d4adac4e；**测试提交：** 776f391f1fbc1e73c4f748023316964c5ae9ca2f。


### P6-PROPERTY-ARGUMENT-RESTRICTIONS — Property 参数限制（2026-12-04）
- [x] Property Get 的全部参数拒绝 Optional 与 ParamArray。
- [x] Property Let/Set 的索引参数和值参数统一拒绝 Optional 与 ParamArray。
- [x] 增加 Get/Let/Set 非法参数组合的注册期回归测试，以及普通必需参数的正向测试。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **依据：** Microsoft VBA 文档 “Definitions of property procedures for the same property are inconsistent” 与 “Writing a property procedure”。
- **实现提交：** 2a61b6c36131748a8988e3d7f3e7242bf78b9883；**测试提交：** 2ba884b902b2dd96834cb2fce5258b5bb531938e。


### P6-MIXED-VISIBILITY-PROPERTY-SIGNATURES — 混合可见性属性签名一致性（2026-12-04）
- [x] Property Get/Let/Set 同名声明的索引参数契约不再仅对公开访问器验证。
- [x] Private Getter 与 Public Setter、Public Getter 与 Private Setter 均执行相同参数数量、名称、类型和传递方式检查。
- [x] 新增混合可见性下返回值类型、索引参数名称/类型/ByVal-ByRef 的正反向测试。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **依据：** Microsoft [MS-VBAL] Property Declarations 规范及 Microsoft Learn Property procedure 文档。
- **实现提交：** c4b55a71eba6d77cc28dead339cfca8a8f894d6e；**测试提交：** 6052e5ea9861f1b0b90f176090a933c0a2d05ac2。


### P6-PROPERTY-OPTIONAL-INDEX-ARGUMENTS — Property Optional/ParamArray 参数规则修正（2026-12-04）
- [x] 允许 Property Get 与 Property Let/Set 的索引参数使用 Optional。
- [x] Property Let/Set 的最终赋值参数必须为必需参数，不能 Optional。
- [x] Setter 不允许 ParamArray：它既不能占据索引参数位置（后面还有值参数），也不能作为赋值值参数。
- [x] Property Get 独立 ParamArray 参数不再被过度拒绝；同名 Getter/Setter 仍按对应索引参数签名规则核对。
- [x] 新增 Optional/ParamArray 合法和非法组合测试，包括 Optional 默认值一致性。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **依据：** Microsoft Learn Property Get/Let/Set 语法与 Writing a property procedure。
- **实现提交：** 25d57245468d82d804adf8a3785d15a8d162f04e；**测试提交：** 26bfa9452e2b5eb7c370ae98af51081e5169f8ab、c061716c7b2e282e78da6ad8bdd0ba2ebb8bf28c、93b078651313af2f4b6e8879e73b270eb6460389。


### P6-PROPERTY-ARGUMENT-RULE-CORRECTION — Property Optional/ParamArray 规则回正（2026-12-04）
- [x] 撤销上一条 P6-PROPERTY-OPTIONAL-INDEX-ARGUMENTS 中“属性索引参数允许 Optional/ParamArray”的错误结论。
- [x] 按 Microsoft Learn 的属性定义不一致编译错误说明，Property Get/Let/Set 的参数列表均拒绝 Optional 与 ParamArray。
- [x] 增加 Get Optional、Get ParamArray、Let 索引 Optional/ParamArray、Set Optional/ParamArray 的注册期拒绝测试；保留普通必需参数正向测试。
- [ ] Go 1.23 CI 在可观测 Runner 上执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **规范说明：** Property Get/Let 语法页展示通用 arglist 语法，但属性专属编译错误页明确说明属性过程不允许 Optional/ParamArray；实现按属性专属错误规则收敛，后续可用 MS-VBAL 规范和 Office 编译器样例继续交叉验证。
- **实现提交：** 81c515562143031eea58e06c22662ed87580e5ae；**测试提交：** b37fd3458175bf62c484a15f62790130680fc85f。


### P6-DEFAULT-MEMBER-ATTRIBUTE-VALIDATION — 默认成员元数据注册校验（2026-12-04）
- [x] 将 VB_UserMemId 解析从静默忽略改为显式校验，属性值必须是数值字面量（支持一元正负号）。
- [x] VB_UserMemId = 0 必须指向类中真实存在的过程成员。
- [x] 默认成员必须存在可公开调用的 Sub/Function/Property Get；不能仅靠 Public Property Let/Set 暴露 Private Getter。
- [x] 拒绝同一类中重复/多个默认成员属性。
- [x] 非零 DISPID（包括负数 -4）不误判为默认成员。
- [x] 增加解析单测及 RegisterClassModule 集成拒绝测试。
- [ ] Go 1.23 Runner 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- 实现提交：03bcb12809b6475da92857c4ff3d8234790278c2、65eada83a2bff521093ca5f05b5e8f1b57857fbe、58d1b8226ae59b96a7131a8763e09128901b4436；测试提交：a7f6542817b3d8309e695346e6dc4b4dbc9a6700、28d558eeff357a978b12ad8e35e3378bc2998362。


### P6-DEFAULT-MEMBER-DISPATCH-INTEGRATION — 默认成员真实调用链
- [x] 增加索引默认 Property Get/Let 集成测试，覆盖 item(index) 读取及 item(index)=value 写入。
- [x] 增加对象值 Property Get Child 的默认成员委派读写集成测试，覆盖 parent.Child(index) 与 parent.Child(index)=value。
- [x] 补充 Property Set 对象引用默认成员测试，验证 Set item(index)=reference 保留对象身份。
- [x] 增加命名参数 + ByRef 默认索引参数回写测试（item(index:=indexValue)）。
- [ ] 补充默认成员 setter 的命名索引参数覆盖。
- [ ] 补充对象值 Property Get 的默认成员递归分派读写测试。
- [ ] 递归链路深度保护及错误语义。
- [ ] Go 1.23 CI 有可观测执行结果并通过。

### P5-05 — Host Property Let/Set 命名参数调用（2026-12-04）
- [x] 类实例提供 `AssignPropertyWithNamedArguments`，支持将完整 Property Let/Set 参数列表（含最终赋值参数）按名称绑定。
- [x] typed interface view 按接口契约名称解析参数，并映射到 Private 实现过程参数名称后执行。
- [x] 复用统一 HostCallArgument 绑定路径，拒绝错误赋值种类、参数数量和未知命名参数；返回 ByRef 索引参数写回副本。
- [x] 新增类实例与接口视图的命名 Property Let 回归测试，覆盖 ByRef 索引参数写回。
- **实现状态：** 实现提交 `87c0e7df`、`9622fc88`、`51165405`；测试提交 `ff3c7f12`、`ca025115`。CI Runner 尚未启动，待 Go 1.23 实际验收。

### P5-06 — 统一 HostObject 调用契约与默认成员入口（2026-12-04）
- [x] 定义统一 HostObject 接口，类实例与 typed interface view 使用同一成员访问/调用/属性赋值协议。
- [x] 从 Object Variant 获取 HostObject，不向宿主暴露 classInstance/classInterfaceView 私有实现类型。
- [x] 提供默认成员名称查询、命名默认成员调用及默认 Property Let/Set 入口。
- [x] 接口视图的默认成员解析必须遵循静态接口契约，并将契约参数名映射至实现参数名。
- [x] 覆盖 Optional 索引省略、ByRef 写回、默认成员属性读写与非对象拒绝。
- [x] 在根包 `govba` 建立外部模块可导入的公共 façade；避免将 `internal/ast`、`internal/runtime` 类型泄漏到公共签名。
- **实现状态：** 内部 HostObject 契约与默认成员调用已提交，根包 façade 已在 P5-07 暴露，宿主对象桥接在 P5-08 完成。CI 尚无有效 Runner 日志，待 Go 1.23 验收。


### P5-07 — 根包公开嵌入 API
- [x] 提供不泄漏 internal 类型的公开 Value、CallArgument、AssignmentKind 与 HostObject。
- [x] 提供 Session、Class Module 源码注册、类实例创建和公开成员调用转发。
- [x] 提供基础标量/Decimal/Date/Object/Array/UDT Value 构造和读取，以及跨 API 边界的深拷贝。
- [x] 暴露数组 bounds/元素/ReDim/Erase、UDT 字段与类型元数据、枚举元数据和对象解包接口。
- [x] 增加根包端到端测试及 Host Adapter 使用指南。
- [ ] 补齐带声明身份的 UDT/枚举构造器，以及面向所有运行时对象的完整 Variant 转换协议。
- [ ] 定义 Session 并发策略、关闭/释放语义和执行资源限制。
- **实现状态：** 首版 Class Module/HostObject façade 已提交；公开宿主互操作和多项目 API 由 P5-08 跟进。CI 尚未取得有效 Go Runner 日志，待编译与行为验收。

### P5-08 — 公开宿主互操作与多项目 Session API
- [x] 将公开 HostObject 工厂对象适配到解释器的成员读取、方法调用、Let/Set、索引和默认成员协议。
- [x] 覆盖 VBA 源码通过 `New FactoryName` 创建宿主对象并读写属性、调用方法和默认成员。
- [x] 公开 Object Variant 保留宿主引用身份，并提供 VBA `Is` 对象身份比较。
- [x] 在根包公开标准模块注册、项目身份、公开过程调用和稳定 ByRef 变量引用。
- [x] 在根包公开跨 Session 项目引用注册、直接引用调用及源代码级 `Alias.Module.Procedure` 调用。
- [ ] 补齐跨项目调用的完整错误上下文、ByRef 类型转换及 Optional/ParamArray 边界用例。
- [ ] 建立完整 VBA Project 文件装载器，统一模块发现、引用解析、初始化顺序和生命周期。
- [ ] 为公开 HostObject 补充事件订阅/取消订阅与 WithEvents 桥接。
- **实现状态：** 根包桥接和 Session 多项目过程调用已提交；GitHub Actions Runner 仍未启动，尚无有效 Go 测试结果。


### P2-02-TLIB-03 — Automation 元数据与命名参数宿主调用（2026-12-04）
- [x] 为 TypeLibrary Member 增加强类型 InvokeKind、DISPID/HasDISPID、HelpString、Hidden、Restricted。
- [x] 为 Parameter 增加 COM Direction（In/Out/InOut）、Retval、LCID、ParamArray 标志；保留 VBA ByReference、Optional、Default 元数据。
- [x] 为 Type 增加 DefaultInterface、SourceInterface、Hidden、Restricted 元数据。
- [x] 扩展 Library.Validate：校验 TypeKind/MemberKind/InvokeKind/ParameterDirection、retval 与 LCID 冲突、库级常量类别及重名。
- [x] runtime 增加 NamedArgument / NamedMemberInvoker 中立调用接口；interpreter 在调用宿主对象时保留位置参数与命名参数名称，交给 Adapter 绑定。
- [x] 增加命名参数宿主调用测试，并保留不支持命名参数的旧宿主对象拒绝行为。
- [x] 将语义绑定结果（Type/Member/DISPID/InvokeKind）传递给运行时调用层，注册绑定已接入 DispatchRequest。
- [x] 为 ByRef 命名参数建立引用/l-value 传递协议及回写机制，保留命名参数与真实存储引用。
- [x] 实现 Property Get/Let/Set 与 DISPID 调度；COM VARIANT 全类型转换和真实 TypeLib Provider 仍由后续任务覆盖。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- 实现/测试提交：`092ba4aa`、`ab7eeb32`、`c327ec50`、`765472c0`、`9f90fdd2`、`ba2cf531`、`e9197be9`、`9d4ba126`、`a4dfd62e`。


### P2-02-TLIB-04 — Type Library 元数据快照所有权（2026-12-04）
- [x] 增加 Library.Clone，复制 Type/Member/Parameter/Constants 结构切片。
- [x] Registry.Register 保存独立结构快照，避免调用方修改注册输入污染注册表。
- [x] Registry.LoadTypeLibrary 每次返回独立快照，隔离不同读取方的结构修改。
- [x] Project.ResolveTypeLibraries 对既有库及 Provider 结果建立 Project 自有结构快照。
- [ ] 为 Member.Value / Parameter.Default 的不透明 payload 定义可选复制策略或不可变约束。
- [ ] Go 1.23 CI 实际执行定向测试、go test ./...、go vet ./... 并通过。
- **实现/测试提交：** `c231d687`、`cb5f1c65`、`851e4872`、`d49f01d6`、`7db3049d`。结构快照隔离测试已提交；CI 验收待有效 Runner。


### P2-02-TLIB-05 — Automation 外部成员签名绑定（2026-12-04）
- [x] 新增 BoundExternalMember，复制并保留 Type/Library identity、DISPID、InvokeKind、ReturnType 与参数签名。
- [x] 验证外部成员可调用性、参数名称唯一性、Optional 顺序、ParamArray 约束及 retval/LCID 互斥。
- [x] 实现位置参数和命名参数到签名槽的绑定，命名参数不区分大小写。
- [x] 区分 Optional 缺省 Missing 与显式 nil；保留 LCID/retval 隐藏槽。
- [x] 实现 ParamArray 收集及未知参数、重复参数、过量位置参数、缺少必需参数诊断。
- [x] 建立 BoundExternalMember 参数槽到 runtime.DispatchRequest 的严格转换边界（仍未连接 EvaluationContext 的自动 receiver 解析）。
- [ ] 将 opaque 参数值转换为 runtime.Variant，并落实 Optional Default/LCID/retval 的 Adapter 策略。
- [x] 建立 ByRef l-value 引用槽和调用后回写协议。
- [ ] Go 1.23 CI 实际执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **实现/测试提交：** `1cde2211`、`5b4d6823`、`c02a8ce1`。测试已提交，CI 验收待有效 Runner。

### P2-02-TLIB-06 — Automation 参数顺序边界（2026-12-04）
- [x] 拒绝命名参数之后继续传入位置参数。
- [x] 拒绝以名称传入 ParamArray，保留尾部位置参数收集语义。
- [ ] Go 1.23 定向测试与全量测试实际通过。
- **实现/测试提交：** `49171a0f`、`78394bf7`。

### P2-02-HOST-07 — 外部 Host 调用参数预检（2026-12-04）
- [x] 在参数表达式求值前验证 Host 调用参数结构。
- [x] 拒绝重复命名参数（大小写不敏感）。
- [x] 拒绝命名参数之后的位置参数。
- [x] 增加解释器层回归测试。
- [ ] Go 定向测试和全量测试实际通过。
- **实现/测试提交：** `f1f27fdf`、`fcfbd1bc`、`ac786faa`。

### P2-02-HOST-08 — Host 调用预检执行顺序集成测试（2026-12-04）
- [x] 覆盖重复命名参数与不可求值表达式同时出现时的错误优先级。
- [x] 验证非法参数结构不会调用 Host Adapter。
- [ ] Go 定向测试与全量测试实际通过。
- **测试提交：** `f1af5ce7`。

### P2-02-AUTOMATION-09 — Runtime DispatchRequest 与可选适配器接口（2026-12-04）
- [x] 定义不依赖 typelib 包的 DispatchInvokeKind。
- [x] 定义携带库/类型/DISPID/InvokeKind/参数槽的 DispatchRequest。
- [x] 参数槽保留 Missing、ByRef、Direction、Optional、Default、Variadic 元数据。
- [x] 解释器优先调用可选 DispatchMemberInvoker，并保留旧接口 fallback。
- [x] 增加解释器端到端测试验证 Dispatch 优先级及参数顺序。
- [x] 提供 BuildExternalDispatchRequest，将 BoundExternalMember/BoundExternalArgument 映射到 DispatchRequest，传递 DISPID/InvokeKind/参数标志/默认值/ParamArray。
- [x] 实现 Property Get / Put / PutRef 分派路径及 ByRef 写回。
- [ ] Go 定向测试与全量测试实际通过。
- **提交：** `6270af36`、`7a8b0d7a`、`4f6bc726`。


### P2-02-AUTOMATION-10 — 显式类型绑定与真实 Host 方法调用（2026-12-04）
- [x] 增加 EvaluationContext.RegisterExternalMemberBinding，基于 semantic.BindExternalMember 注册经过签名校验的外部成员。
- [x] 仅通过宿主对象的 runtime.ObjectTypeProvider.VBATypeName 与 Type Library Type.Name 精确匹配，不按全局成员名猜测。
- [x] 将注册成员的 VBA 方法调用接入 DispatchMemberInvoker，按 Type Library 参数顺序绑定命名/位置参数，并传递 DISPID、库/类型身份、InvokeKind。
- [x] 将常见 Type Library 默认值（Variant、nil、bool、string、整数、浮点、time.Time）安全转换为 runtime.Variant；不支持的 opaque payload 明确报错。
- [x] 将 Property Get 成员读取接入 DispatchInvokePropertyGet。
- [x] 将 Property Let/Set 赋值接入 DispatchInvokePropertyPut/PropertyPutRef，并覆盖索引属性。
- [x] 建立外部调用 ByRef LValue 引用槽与调用后写回。
- [ ] Go 1.23 Runner 执行 gofmt、定向测试、go test ./...、go vet ./... 并通过。
- **当前边界：** 调用方需先从 ProjectScopes.ResolveExternalMember 得到 semantic.Symbol，再注册到 EvaluationContext；尚未自动将 ProjectScopes 注入执行上下文，也未自动解析 receiver 静态类型。


### P2-02-AUTOMATION-11 — 外部 Automation 属性分派（2026-12-04）
- [x] 无参数 Property Get 读取通过 DispatchInvokePropertyGet。
- [x] 带索引参数的 Property Let 赋值通过 DispatchInvokePropertyPut，按 Type Library 参数签名绑定索引和值。
- [x] 对象引用 Property Set 赋值通过 DispatchInvokePropertyPutRef。
- [x] 支持同一 Property 的 Get/Let/Set 多个 InvokeKind 元数据项，并按访问操作选择对应绑定。
- [ ] 为 Property Put/PutRef 增加默认成员及完整索引参数回归覆盖（setter value 参数已按 Type Library 名称传递）。
- [ ] 建立外部调用 ByRef LValue 引用槽与调用后写回。


### P2-02-AUTOMATION-12 — 外部 Automation ByRef 引用与回写（2026-12-04）
- [x] runtime 定义 typelib-neutral DispatchReference 读写接口，DispatchArgument 携带真实引用句柄。
- [x] semantic ExternalArgument/BoundExternalArgument 在命名/位置参数绑定过程中保留引用对象。
- [x] interpreter 根据 Type Library ByReference 元数据通过 resolveLValue 解析调用方存储，并在 Dispatch 后由 Adapter 写回原变量/属性/数组元素。
- [x] 将注册的 Type Library Property Get/Put/PutRef 属性封装为可读写 LValue，支持属性本身作为外部 ByRef 参数。
- [x] 遵循 VBA 括号强制 ByVal 语义：给 ByRef 参数传入括号表达式时创建隔离临时存储，不污染调用方变量。
- [x] 对 ByRef 缺少引用句柄、非可赋值表达式及常量参数进行拒绝；写回复用变量的类型转换、对象引用与属性存储校验。
- [ ] Go 1.23 定向测试、gofmt、go test ./... 与 go vet ./... 在可读 CI Runner 中实际通过。
- **边界：** Adapter 必须通过 DispatchArgument.Reference.Read/Write 操作真实引用；只读 Value 或 ByReference 标志不能完成回写。写回发生在 Adapter 调用期间，若 Adapter 返回后才异步写入，则不属于当前同步引用协议。

### P2-02-AUTOMATION-13 — Type Library 属性 accessor 确定性解析
- [x] 提供 ResolveExternalMembers，保留同名不同 InvokeKind 的完整声明集合。
- [x] 提供 ResolveExternalMemberForInvokeKind，明确选择 Method/Property Get/Put/PutRef。
- [x] 旧 ResolveExternalMember 在同名多 accessor 时报告歧义，禁止按 provider 顺序静默选择。
- [x] 测试 Get/Put/PutRef 同名属性、大小写不敏感解析及错误路径。
- [ ] Go 1.23 Runner 实际执行定向测试、全量测试和 go vet 并通过。
### P2-02-AUTOMATION-14 — Default Member 元数据与显式语义解析
- [x] Type Library Member 保存 Provider 确认的 DefaultMember 标记。
- [x] 校验每个 Type 仅有一个逻辑默认成员，允许属性 accessor 家族共享标记。
- [x] 按 InvokeKind 查找默认 accessor。
- [x] CoClass 默认成员从 DefaultInterface 解析。
- [x] 测试 accessor 家族、非法标记及 CoClass default interface。
- [ ] 将默认成员解析接入 Interpreter 隐式取值/调用/赋值 AST 路径。
- [ ] Provider 从真实 typelib 元数据填充 DefaultMember，并添加 DISPID_VALUE fixture。
- [ ] Go 1.23 Runner 实际执行定向测试、全量测试和 go vet 并通过。
### P2-02-AUTOMATION-15 — Interpreter 默认成员调用与索引赋值
- [x] object(args) 通过 Type Library DefaultMember 元数据解析 Property Get / Method。
- [x] CoClass 默认接口及外部 base-type 链参与默认成员查找。
- [x] object(args) = value 接入 Property Put lvalue，并按 setter 签名绑定索引和值参数。
- [x] 新增 fake Automation Host 集成测试覆盖默认 Get 和 Let。
- [ ] Set object(args) = objectRef 接入 Property PutRef，并验证对象身份与 Variant 类型约束。
- [ ] 不带括号的隐式默认属性值转换及链式默认成员表达式。
- [ ] 多接口继承中的默认成员冲突检测和确定性解析。
- [ ] Go 1.23 CI 实际执行 gofmt、go test ./...、go vet ./... 并通过。
### P2-02-AUTOMATION-16 — Default Property Set 对象引用写回
- [x] `Set object(args) = objectRef` 选择 Property PutRef。
- [x] 验证索引参数与最终 rhs 参数正确 dispatch。
- [x] 验证对象身份在 Automation Dispatch 边界保持不变。
- [ ] 覆盖 Nothing、命名索引参数、Optional 索引参数及 ByRef 参数。
- [ ] 补齐 Provider 对真实 Type Library DISPID_VALUE/default metadata 的映射测试。
### P2-02-AUTOMATION-17 — Setter-only 默认成员属性
- [x] 允许仅声明 Property Put 或 Property PutRef 的默认属性建立赋值 LValue。
- [x] Setter-only 属性读取时返回明确的不支持错误，而不是 panic。
- [x] 覆盖默认 Property PutRef 的赋值、索引参数和对象身份。
- [ ] 覆盖仅 Property Put 的 Let 赋值及命名/Optional 索引参数。

### P2-02-AUTOMATION-18 — Setter-only 默认 Property Put / Let
- [x] 仅有 Property Put 时允许 `items(index) = value`。
- [x] 验证普通赋值选择 Property Put，而非 Property PutRef。
- [x] 验证索引参数与 rhs 参数的顺序和数值。
- [ ] 补充命名索引参数、Optional 参数和 ByRef 场景。

### P2-02-AUTOMATION-19 — 默认属性命名索引与 Optional 参数
- [x] 使用真实 VBA 语法验证命名索引参数赋值。
- [x] 验证中间 Optional Variant 未提供时保留 Missing。
- [x] 验证 RHS 仍绑定到 Type Library 最终值参数。
- [ ] 验证显式 Missing 占位符、ByRef 索引及 ParamArray 边界。

### P2-02-AUTOMATION-20 — 默认属性 ByRef 索引写回
- [x] Type Library 声明 ByRef 索引参数时传递调用方存储引用。
- [x] Automation 宿主写回后更新 VBA 变量。
- [ ] 补充显式 Missing 占位符和 ParamArray 赋值边界。

### P2-02-AUTOMATION-21 — 默认属性显式 Missing 占位符
- [x] 解析并执行 `items(9, ) = value` 的显式 Optional Missing。
- [x] 验证 Missing 在 DispatchArgument 中保持 Missing 标记。
- [x] 验证最终 RHS 不受 Missing 占位符影响。
- [ ] 明确 Property Put + ParamArray 最终参数的兼容性与错误策略。

### P2-02-AUTOMATION-22 — Property Put 与 ParamArray 冲突策略
- [x] 拒绝将 Property Put/PutRef 的最终 ParamArray 当作 RHS 值参数。
- [x] 在调用宿主前返回明确 ErrUnsupportedArgument。
- [x] 回归测试确认非法 setter 不发生 Dispatch。


### P3-06-CLASS-ARRAY-IDENTITY — Class Module 数组字段的声明元数据与 ByRef 身份一致性
- [ ] Class Module 对象数组字段初始化时保存 arrayDeclared、元素默认值、元素类型名及 Project Type Identity；标量对象字段继续使用标量声明元数据。
- [ ] 通过真实 Class 实例字段取得数组，验证同项目 ByRef 数组参数接受、跨项目同名 Class 数组拒绝。
- [ ] 补齐 Enum/UDT 数组字段的元素默认值与现有 ByRef 校验路径，确认不破坏已有数组字段行为。
- **当前进展：** 前两项代码与回归测试已提交；第三项由统一写入 arrayElementDefault 支持基础路径，但仍需专项组合测试。Go Actions 尚未提供可执行步骤日志，因此保持未完成。
- **验收：** gofmt、`go test ./...`、`go vet ./...` 实际通过；同项目/跨项目对象数组和既有 Enum/UDT 数组回归全部通过。


### P3-07-CLASS-TYPED-ARRAY-DEFAULTS — Class 字段数组统一类型默认值与元数据
- [ ] Class 字段数组使用与局部变量一致的递归类型默认值解析；Enum 元素保留 Enum 注解，UDT 元素默认值保留声明身份。
- [ ] 数组 cell 不得误用标量 UDT 元数据；标量 UDT 字段保留 UDT Declaration Identity。
- [ ] 固定长度 String 数组记录元素长度；补齐固定数组、ReDim/Preserve/Erase 对元素声明元数据的回归。
- **当前进展：** 实现与 Enum/UDT ByRef 集成测试已提交；CI Job 未分配可用 Runner，日志缺失，尚未验收。
- **验收：** Go 1.23 下 gofmt、`go test ./...`、`go vet ./...` 通过；Class/局部数组在 Enum、UDT、Object、固定长度 String 类型上的声明行为一致。


### P3-08-CLASS-ARRAY-LIFECYCLE — Class 字段 Enum/UDT 数组的 ReDim 生命周期
- [ ] Enum 数组字段 ReDim 后，新元素保留 Enum Name/Identity；ReDim Preserve 扩展后新元素继续保留；Erase 后重新 ReDim 恢复声明默认值。
- [ ] UDT 数组字段 ReDim、ReDim Preserve、Erase、再次 ReDim 全流程保留 UDT Name/Declaration Identity。
- [ ] 通过源代码执行路径覆盖 Class 数组字段的 ReDim/Erase，并与模块级数组行为对照；固定数组 Erase 重置为声明默认值。
- **当前进展：** 新增 Class 字段 Enum/UDT 数组生命周期回归，覆盖 runtime Variant 的 ReDim/Preserve/Erase/重分配；源级语句路径和固定数组对照仍待补齐。CI 未提供 steps/logs，尚未验收。
- **验收：** Go 1.23 下相关单测与全量 `go test ./...`、`go vet ./...` 通过；声明身份在整个数组生命周期中保持。


### P3-08A-CLASS-TYPED-ARRAY-SOURCE-LIFECYCLE — Class 数组字段的 VBA 语句级生命周期
- [ ] 通过 Class Module 的公开过程，从 VBA 源语句执行 Enum/UDT 数组 ReDim、ReDim Preserve、Erase、再次 ReDim。
- [ ] 验证动态 Enum/UDT 数组在语句执行路径上的新元素默认值和声明身份。
- [ ] 验证固定 Enum 数组 Erase 保留原边界并恢复带 Enum Identity 的默认元素。
- [ ] 与模块级数组生命周期回归保持一致，并补充失败路径的原子性检查。
- **当前进展：** 新增 `TestClassTypedArrayLifecycleThroughVBAStatements`，执行 Class 实例方法内的真实 ReDim/Preserve/Erase 语句，检查 Enum/UDT 元素身份及固定 Enum 数组 Erase 后的边界/默认值。CI 仍未提供执行步骤和日志，尚待 Go 1.23 验收。
- **验收：** 相关测试、全量 `go test ./...` 与 `go vet ./...` 在 Go 1.23 下通过。


### P3-08B-REDIM-MULTI-TARGET-PREFLIGHT — 多目标 ReDim 预检与失败回滚
- [ ] 多目标 ReDim 在提交前解析全部目标、求值全部上下界并完成数组分配校验，避免后续目标失败时前序目标已被修改。
- [ ] 验证固定数组目标、非法上下界等后续目标失败时，前序动态数组保持原状态。
- [ ] 验证合法多目标 ReDim 在同一语句中均成功分配；覆盖 ReDim Preserve。
- [ ] 对写入回调失败的内部变量/对象字段执行回滚；外部宿主 setter 的不可逆副作用需明确边界。
- **当前进展：** `executeReDim` 已调整为先预检所有目标并在隔离 cell 副本上完成类型规范化，再统一提交；提交阶段失败会逆序恢复已提交的内部 cell。新增固定数组目标失败、后续维度非法、合法多目标提交三组回归。CI 正在排队，尚未验收。
- **验收：** Go 1.23 下相关测试、全量 `go test ./...` 和 `go vet ./...` 通过。


### P3-08C-MULTI-TARGET-ARRAY-TRANSACTIONS — 多目标数组操作一致性
- [ ] ReDim 多目标必须先完成全部目标预检，再统一提交；拒绝同一变量在目标列表中重复出现。
- [ ] 覆盖多目标 ReDim Preserve：任一目标 Preserve 约束失败时，其他目标的边界和元素均保持原状。
- [ ] Erase 多目标采用预检、暂存、提交流程；后续目标无效时前序数组不得被清空。
- [ ] 验证动态数组 Erase 后解除分配、固定数组 Erase 后保留边界并重置元素。
- [ ] 对提交阶段失败执行逆序恢复；记录外部宿主 setter 不可逆副作用的事务边界。
- **当前进展：** ReDim 与 Erase 均采用两阶段预检/提交；两类操作均拒绝重复 cell 目标。已增加 Preserve 多目标、Erase 后续非数组目标失败、动态/固定数组联合 Erase、重复目标等回归用例。CI 尚未提供有效步骤或日志，仍待验收。
- **验收：** 相关回归、全量 `go test ./...` 与 `go vet ./...` 在 Go 1.23 环境通过。


### P3-08D-ARRAY-COMMIT-ROLLBACK-AND-REFERENCED-ENUM — 数组提交回滚与引用项目 Enum 身份
- [ ] ReDim 多目标提交阶段后续 cell writer 失败时，恢复此前已提交数组的边界和元素。
- [ ] Erase 多目标提交阶段后续 cell writer 失败时，恢复此前已清除数组的分配状态、边界和元素。
- [ ] 引用项目导入的 Enum 数组，其默认元素和显式赋值元素均保留引用声明身份。
- [ ] 扩展到同名 Enum/UDT 分属不同 Project 时的数组赋值与 ByRef 拒绝路径。
- **当前进展：** 新增模拟后续 host writer 失败的 ReDim/Erase 回滚测试；引用项目 Enum 测试现已同时声明动态数组、执行 ReDim 和赋值，并检查默认值与元素身份。CI Run `47312406789` 当前 queued，尚未验收。
- **验收：** Go 1.23 下相关回归、全量 `go test ./...` 与 `go vet ./...` 通过。


### P3-08E-CLASS-ARRAY-AND-CROSS-PROJECT-ARRAY-IDENTITY — Class 数组事务与跨项目数组元素身份
- [ ] Class 实例数组字段通过成员访问执行多目标 ReDim/Erase 时，后续字段 writer 失败必须恢复先前字段。
- [ ] 不同 Project 中同名 Enum 的数组元素写入后，元素元数据必须归属于目标数组声明，而非来源 Enum 值。
- [ ] 不同 Project 中同名 UDT 的数组元素必须拒绝跨声明身份赋值。
- [ ] 为引用项目导入的 Enum/UDT 数组增加同等回归覆盖，并验证 ByRef 绑定。
- **当前进展：** 新增 Class 字段多目标 ReDim/Erase writer 失败回滚测试；修复数组元素 l-value 未携带声明 Enum Identity 的问题；新增跨 Project 同名 Enum/UDT 数组身份测试。CI Run `47313373080` 失败，但 Job Steps/日志接口仍无诊断内容，尚未验收。
- **验收：** Go 1.23 下新增回归、全量 `go test ./...`、`go vet ./...` 通过。


### P6-HOST-BYREF-ALIAS-IDENTITY — Host ByRef 引用别名一致性
- [x] 为 Host ArgumentReference 定义可选且稳定的引用身份契约；未提供身份的旧引用保持独立绑定，不使用反射或值推断别名。
- [x] 同一调用中多个 ByRef 形参绑定到同一显式引用身份时，共享暂存值；同一位置只读取一次、只提交一次，各参数仍保留独立类型约束 cell。
- [ ] 不同 Host wrapper 共用 identity、但数组 metadata（bounds/rank/fixed/element declaration）冲突时，必须在任何 Host storage Read/Write 前拒绝；identity 每个 ByRef wrapper 每次调用只采样一次（测试已提交，待 Go 1.23 CI 验收）。 已覆盖 Bounds；新增 Fixed 冲突测试待验收。 新增 Variant 数组 ElementTypeIdentity 冲突入口测试待验收。
- [x] 不同引用保持隔离；混合 ByRef/ByVal 与命名参数重排已有回归；写回失败、已提交引用回滚、回滚错误上报及过程执行错误不提交均有回归覆盖。
- [ ] ByVal Host wrapper 即使与 ByRef wrapper 声明相同 identity，也只读取值快照、不采样 identity、不加入 ByRef stage 且不写回；ByRef identity 每次调用只采样一次（回归已提交，待 CI 验收）。
- [x] Optional 参数省略和 ParamArray extras 与 ByRef 引用混用；验证未绑定 Optional 不创建引用组、ParamArray 不捕获 ByRef 引用。
- [x] 显式 Missing 与 Optional ByRef 组合：Missing sentinel 不读取、不写回附带的 Host 引用，后续 ByRef 参数位置与写回保持正确。
- [x] Optional 默认常量表达式与 ByRef 形参的缺省绑定：默认值在被调过程局部生效，不要求 Host 引用，后续显式 ByRef 参数仍正常写回。
- [x] ParamArray 零个 extras、多个 extras 与拒绝按名称绑定 ParamArray；非法命名参数在读取任何 ByRef Host 引用前拒绝。
- [ ] ParamArray 命名参数约束之外的语法级/真实 VBA 源码端到端覆盖仍需补齐。
- [ ] Host ByRef alias 声明类型预检需经 Go 1.23 CI 验收；跨 Project 同名 UDT/Enum 的真实 Host 调用集成、数组 bounds、固定长度 String 长度表达式仍需补齐。现已接入 UDT/Enum/Class 声明身份解析，并为类过程预检恢复所属模块词法作用域（13f0261、c2079e7、5efd71f、d38381b、e574df9）。
- [ ] 通过真实 VBA 源码驱动的 Host 成员调用/索引属性调用测试验证别名、返回参数快照和失败恢复边界；VBA 源码链路已覆盖 Host 方法调用（bddb933）、索引属性 Get/Let（162d666）、Property Set 与 ByRef 写回（9a65794）、同一 VBA ByRef 变量双 Host 实参 alias 共享（5810c96）、ByVal/ByRef 混合隔离（bffa14a），均待 Go 1.23 CI 验收；另在 InvokePublicProcedureWithHostArguments 事务入口增加独立位置成功快照、跨位置回滚和回滚错误聚合测试（caf05cd、4f18b31），同样待 CI 验收；VBA Dispatch 端到端事务失败路径仍待补。
- **当前进展：** Runtime 契约 ArgumentReferenceIdentity、Interpreter 共享暂存实现已提交（1f3396e、6f0083f）；清理重复旧 staging 路径（412ac2f）；Property Get/Let/Set 同引用索引参数测试（47ba8d8、f606e2d）；写回失败、回滚失败上报和过程错误不提交测试（a73fc15、ac0aa5e）；Optional 省略与 ParamArray extras 组合测试（aba65d3）；显式 Missing 不触碰 Host 引用的修复/测试（693dab3、630d913）。Optional 默认表达式、ParamArray 空 extras/命名绑定边界测试提交（32309f9、98baf33）；Host ByRef alias 类型预检与冲突矩阵（5b18ac8、d123d60、6f78843、e481202、947e072、d066de5）。CI Run 47356968625 failure，Job 无 steps/logs；不能判定 Go 测试执行情况。
- **验收：** 定向测试、全量 `go test ./...`、`go vet ./...` 通过；对 Host 无法表达引用身份的情况记录明确限制。




<!-- 2026-12-05 Host ByRef alias coverage: checklist 533/906 (58.8%); pending CI runner recovery. -->


### P6-AUTOMATION-EVENT-BYREF-WRAPPER-IDENTITY — Automation Event ByRef 跨包装器别名事务

- [x] 定义可选的 Runtime AutomationEventReferenceIdentity 契约，约束 identity 在单次分发内稳定、非 nil、可比较且在事件源范围内唯一；旧 DispatchReference 保持兼容。
- [x] 事件 ByRef 写回按稳定 identity 合并不同 wrapper 的快照，确保同一物理存储只读取一次。
- [x] 成功写回保持参数顺序；失败回滚按 identity 去重，避免重复恢复同一底层存储。
- [x] 增加不同 wrapper 共享 identity 的成功写回、单次快照和失败回滚集成单测。
- [ ] Go 1.23 下执行 gofmt、定向测试、`go test ./...` 与 `go vet ./...` 并取得可诊断且通过的 CI 结果。
- **提交：** `d8ef27c`、`da64f0e`、`89bd575`。
- **限制：** identity 是 Host Adapter 的显式契约；不可比较或不稳定的 identity 不用于跨 wrapper 合并。不得通过反射或当前值推断两个 wrapper 是否指向同一存储。



### P6-AUTOMATION-EVENT-IDENTITY-INVALID-VALUES — Automation Event identity 异常值隔离

- [x] 覆盖 nil identity 与不可比较 identity：不 panic，并回退为精确 DispatchReference 身份。
- [x] 覆盖动态类型不同但文本表示相似的 identity：不得错误合并不同引用。
- [ ] Go 1.23 CI 验收定向测试、全量 `go test ./...`、`gofmt` 与 `go vet ./...`。
- **提交：** `ddf00c4`。
- **当前边界：** 测试只证明 identity 无效/类型不同情况下引用不会被误合并；不推断 wrapper 指向的真实底层存储。



### P6-HOST-ARRAY-ELEMENT-DECLARATION-CONSISTENCY — Host 数组元素声明身份一致性

- [x] Runtime 元数据验证交叉检查 Enum/UDT ElementDefault 内部身份与 ElementTypeIdentity；身份不一致或遗漏时拒绝。
- [x] 增加 Enum/UDT 一致与冲突回归测试，保留 identity-less legacy 值和普通元素类型兼容。
- [ ] Go 1.23 CI 验收定向测试、全量 `go test ./...`、`gofmt` 与 `go vet ./...`。
- **提交：** `0a3ea04`、`eb76948`。
- **边界：** Runtime 只校验 Variant 已携带的声明身份，不从类型名称或 Go 对象地址推断 Project/Module 声明关系。



### P6-HOST-ARRAY-REPEATED-REDIM — Host Array 连续 ReDim Preserve 一致性

- [x] 增加真实 Host ByRef 调用测试，覆盖同一动态数组连续两次 ReDim Preserve、跨阶段元素保留和最终 Bounds。
- [x] 断言 Host 仅进行一次快照读取与一次最终写回，并验证 ArrayArgumentMetadata 的 Bounds 更新且元素声明元数据保持不变。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 覆盖连续 ReDim 后其他 ByRef 参数写回失败时的完整 Host 数组值与声明元数据补偿恢复。
- **提交：** `6a26170`。
- **边界：** 该测试验证解释器一次调用内的最终 Host 提交语义；Host 专属元数据仍由 Adapter 在 Write 成功时同步维护，不能由解释器从 Variant 推断。


- [x] 增加连续两次 ReDim Preserve 后第二个 Host ByRef 参数写回失败的事务回滚测试，验证原始数组值和完整声明元数据恢复。


### P6-HOST-MULTIDIMENSIONAL-REDIM-PRESERVE — Host 多维数组 ReDim Preserve 约束

- [x] 增加二维 Host ByRef 数组成功扩展最后一维的真实调用回归，验证原元素保留、新元素可写、最终 Bounds 与 metadata 同步。
- [x] 增加改变非最后一维时拒绝操作的回归，验证 Host 不发生 Write，原始数组值与声明元数据不变。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 扩展 rank 大于 2、非零/负下界、Enum/UDT 元素声明及固定数组约束组合。
- **提交：** `e599041`。


### P6-HOST-3D-REDIM-PRESERVE-LOWER-BOUNDS — Host 三维数组与非零下界

- [x] 增加真实 Host ByRef 三维 Long 数组 ReDim Preserve 最后一维测试。
- [x] 覆盖负下界、非零下界、原元素保留、新元素写入、Host Bounds metadata 同步及单次 Read/Write。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 增加三维非最后维度拒绝、rank 变化拒绝和 Enum/UDT 元素类型身份组合。
- **提交：** `99d6806`。


### P6-HOST-UDT-REDIM-PRESERVE-IDENTITY — Host UDT 数组 Preserve 身份保持

- [x] 增加真实 Host ByRef UDT 动态数组 ReDim Preserve 回归。
- [x] 验证已有元素和新元素均携带目标 UDT declaration identity，字段值与默认值正确。
- [x] 验证 ElementDefault、ElementTypeIdentity、Bounds 元数据一致及 Host 单次 Read/Write。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 扩展 Enum 数组及跨 Project 同名 UDT 冲突的 Host 写回和 Preserve 场景。
- **提交：** `1c65068`。


### P6-HOST-ENUM-REDIM-PRESERVE-IDENTITY — Host Enum 数组 Preserve 身份保持

- [x] 增加真实 Host ByRef Enum 动态数组 ReDim Preserve 回归。
- [x] 使用模块声明派生 Enum identity，验证原元素、新增默认元素和新写入元素均保留该身份。
- [x] 验证 Host 元数据 ElementDefault、ElementTypeIdentity、Bounds 同步及单次 Read/Write。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 增加跨 Project 同名 UDT/Enum 的 Host 参数声明预检拒绝及零写回回归。
- **提交：** `26ff8b7`。


### P6-HOST-CROSS-PROJECT-ARRAY-PREFLIGHT — 跨 Project Host 数组身份预检

- [x] 真实 Host procedure 入口拒绝同名异声明 Enum 数组，且拒绝发生在 Host Read 之前。
- [x] 真实 Host procedure 入口拒绝同名异声明 UDT 数组，且拒绝发生在 Host Read 之前。
- [x] 断言只采样一次 ArrayMetadata，Host Read/Write 均为零。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 增加共享 ArrayStorageIdentity/ByRef alias、同名不同 Project 声明组合，以及合法共享 Public 声明的正向对照。
- **提交：** `aa421ac`。


### P6-HOST-ALIAS-DECLARATION-CACHE — Host 别名共享缓存声明身份覆盖

- [x] 同一 Host storage identity 先经 Variant alias 缓存后，Enum 强类型参数仍拒绝异 Project 同名声明。
- [x] 同一 Host storage identity 先经 Variant alias 缓存后，UDT 强类型参数仍拒绝异 Project 同名声明。
- [x] 相同 Public Enum 声明的别名可安全复用 metadata snapshot。
- [x] 验证每组仅采样一次 metadata，且不发生 Host Read/Write。
- [ ] 等待 Run #5753，完成 Go 1.23 全量 CI 验收。
- [ ] 补充共享 Public UDT 别名正向用例，并覆盖实际 procedure invoke 的多参数 alias 入口。
- **提交：** `350b7e2`。


### P6-HOST-ALIAS-ORDER-AND-UDT-POSITIVE — 别名顺序与 Public UDT 正向覆盖

- [x] 相同 Public UDT declaration identity 可在共享 Host array alias 间复用 metadata。
- [x] typed-first / Variant-second 顺序覆盖 Enum 与 UDT。
- [x] 验证单次 metadata sampling、等价快照、零 Host Read/Write。
- [ ] 等待最终提交 `302b192` 对应 CI，验收 gofmt、定向测试、`go test ./...`、`go vet ./...`。
- [ ] 增加真实 procedure invoke 的多参数共享 Host alias 正向与反向顺序测试。
- **提交：** `5fbb313`、`302b192`。


### P7-HOST-TYPED-ARRAY-ALIAS-INVOKE — 强类型数组别名真实调用

- [x] 同一 Host storage 经不同 wrapper 绑定两个 ByRef Enum 数组参数，验证第二参数可观察并修改共享数组。
- [x] 同一 Host storage 经不同 wrapper 绑定两个 ByRef UDT 数组参数，验证字段写入与 UDT identity 保持。
- [x] 验证两类正向场景均只发生一次 Host Read、一次 Host Write、一次 metadata snapshot。
- [x] 验证 Variant/Enum 与 Variant/UDT 混合别名在 Host Read/Write 前拒绝。
- [ ] 等待 Run #5762 重跑结果；随后在可用 Go 环境执行 gofmt、定向测试、`go test ./...` 与 `go vet ./...`。
- [ ] 扩展真实调用的后续参数写回失败场景，确认同一别名只回滚一次且恢复完整声明元数据。


### P8-TYPED-ALIAS-ROLLBACK — 强类型 Host 数组别名事务回滚

- [x] Enum 两个 ByRef 数组别名修改后，后续标量写入失败，验证共享数组只提交/回滚一次。
- [x] UDT 两个 ByRef 数组别名修改后，后续标量写入失败，验证共享数组只提交/回滚一次。
- [x] 回滚验证元素值、Enum/UDT declaration identity、Bounds、ElementDefault、ElementTypeIdentity。
- [x] 验证标量参数失败后的补偿写回及原值恢复。
- [ ] CI 执行 gofmt、定向测试、全量 `go test ./...` 和 `go vet ./...`。
- [ ] 增加 ReDim Preserve + 多别名 + 后续参数失败组合，验证数组形状及元素元数据一并回滚。


### P8-TYPED-ALIAS-ROLLBACK — 强类型 Host 数组别名事务回滚

- [x] Enum 两个 ByRef 数组别名修改后，后续标量写入失败，验证共享数组只提交/回滚一次。
- [x] UDT 两个 ByRef 数组别名修改后，后续标量写入失败，验证共享数组只提交/回滚一次。
- [x] 回滚验证元素值、Enum/UDT declaration identity、Bounds、ElementDefault、ElementTypeIdentity。
- [x] 验证标量参数失败后的补偿写回及原值恢复。
- [ ] CI 执行 gofmt、定向测试、全量 `go test ./...` 和 `go vet ./...`。
- [ ] 增加 ReDim Preserve + 多别名 + 后续参数失败组合，验证数组形状及元素元数据一并回滚。


### P9-TYPED-ALIAS-REDIM-ROLLBACK — ReDim Preserve 别名事务回滚

- [x] Enum 数组别名经第二参数 ReDim Preserve、修改新增元素，后续标量失败时恢复原数组。
- [x] UDT 数组别名经第二参数 ReDim Preserve、修改新增字段，后续标量失败时恢复原数组。
- [x] 断言共享 Host storage 仅一次 Read、一次提交 Write、一次补偿 Write。
- [x] 断言 Bounds、原元素值、ElementDefault、ElementTypeIdentity 与 Enum/UDT declaration identity 恢复。
- [ ] 等待 CI，并在可用 Go 环境运行 gofmt、定向测试、全量 `go test ./...`、`go vet ./...`。
- [ ] 增加数组写回本身发生部分修改后失败的 Enum/UDT Preserve alias 场景，覆盖双层补偿错误聚合。


### P10-HOST-REFERENCE-CONCURRENCY — Host ByRef 并发与事务 lease

- [x] 审查当前 Host ByRef 调用顺序、identity alias 合并、首 wrapper 提交代理和数组 metadata snapshot 边界。
- [x] 明确解释器当前只提供单次调用内 staging/补偿，不提供跨 metadata/Read/执行/Write 的并发隔离。
- [x] 设计并实现可选 Host invocation lease：定义获取/释放时机、同 identity 去重、多个 storage 的稳定锁顺序和全部错误路径释放。
- [ ] 设计乐观版本令牌协议：metadata 与 Read 同版本、提交前版本校验、冲突错误类型及部分提交后的恢复语义。
- [x] 增加独立 EvaluationContext 并发调用同一 Host location 的 lost-update 回归测试（4 个执行上下文 × 50 次递增，共享 mutex lease）。
- [ ] 增加数组 metadata/值版本一致性与外部无 lease 写入冲突测试。
- [ ] 增加不同 Host location 并行执行测试，确保无解释器全局锁。
- [x] 增加 lease 获取稳定顺序、写回期间持有、获取失败逆序释放的单元测试。
- [x] 增加同 identity 后续 wrapper 提供 lease、release panic 转错误的单元测试。
- [x] 增加后续 lease Acquire panic 时释放此前已取得租约的测试。
- [ ] 增加 Host 回调重入、调用期间 panic/提前返回和多 storage 部分提交测试。
- [ ] Go 1.23 下执行定向测试、全量 `go test ./...`、`go test -race ./...`、`go vet ./...` 并取得可诊断 CI 结果。
- **设计文档：** `docs/HOST_ADAPTER_CONCURRENCY.md`。
- **当前边界：** 本批仅固化契约与验收矩阵；尚未引入事务接口，也未声称当前实现具备并发隔离。


### P10-SESSION-CONCURRENCY-CONTRACT — Public Session 并发边界

- [x] 在 public API 的 `Session` 文档中明确同一 Session 的所有操作均须由调用方串行化，不限于过程执行。
- [x] 明确独立 Session 可用于独立并发 VBA 执行；共享 HostObject/Host storage 的同步责任仍由 Adapter 承担。
- [ ] 增加公共 API 示例，展示每个并发执行单元使用独立 Session 的安全模式。
- [ ] 审查所有公开入口是否均通过同一 Session context，避免遗漏注册、引用获取、对象激活等操作。
- [ ] 若未来引入 Session 内部并发保护，先定义重入行为；不得把互斥锁误当作 Host storage transaction。
- **提交：** `0625dacb2b0a02e474fcfca0a5bd6b517ebc30e2`。


### P10-HOST-REFERENCE-LEASE-IMPLEMENTATION — 可选 Host ByRef invocation lease 接入
- [x] 增加外部包 govba_test 的 Public Host ByRef 标量事务别名端到端测试：验证同一 location identity 去重、首参数 opaque handle 规范化、共享 staged write 与单次事务提交（48ff2f8；待 Go 1.23 CI 实际执行）。


- [x] Runtime 新增兼容扩展 `ArgumentReferenceLease`，旧 `ArgumentReference` 实现不受影响。
- [x] Host ByRef 入口在数组 metadata/Host Read 前获取 lease，覆盖 VBA 执行、Write 与补偿回滚。
- [x] 按 identity 去重并稳定排序获取，逆序释放；获取失败时释放已获取 lease 且不触碰 Host 值。
- [x] 增加稳定获取顺序、写回期间 lease 持有、获取失败清理测试。
- [ ] 补充同 identity wrapper lease 去重、释放错误、panic/重入及多 location 部分提交测试。
- [ ] 在可诊断 Go 1.23 CI 中完成定向、全量及 race 测试。
- **提交：** `31f33db`、`3085768`、`19377a9`、`4b88736`、`ffb63f5`。
- **边界：** lease 只保护主动实现扩展的 Host location；它不是多 location 原子事务，也不为旧 Adapter 自动增加隔离。


### P10-HOST-LEASE-CONCURRENCY-TESTS — Host lease 并发语义测试

- [x] 增加 4 个独立 EvaluationContext 并发调用同一 Host ByRef location 的测试，每个上下文执行 50 次递增，验证共享 mutex lease 下最终值为 200。
- [x] 增加同 identity 首个 wrapper 不支持 lease、后续 alias wrapper 提供 lease 的覆盖。
- [x] 增加 release callback panic 被转换为可检查错误的覆盖。
- [x] 增加不同 Host location 的并行租约获取测试，验证解释器不通过全局锁串行化独立 location。
- [ ] 增加数组 metadata/Read 版本一致性、无 lease 外部写入冲突检测测试。
- [ ] Go 1.23 定向/全量/race/vet 验证。
- **提交：** `7fac1d9`、`d7c81c3`、`6fbc975`、`ccacf3a`。


### P10-HOST-LEASE-PANIC-PARALLEL — 租约异常清理与独立位置并行

- [x] 后续 location 的 AcquireArgumentLease panic 时，逆序释放此前成功获取的 lease，并保留 panic 传播行为。
- [x] 两个独立 Host location 可同时进入各自的 lease 获取阶段，不受解释器全局锁串行化。
- [x] 覆盖多个 lease release 同时失败时的 errors.Is 错误聚合。
- [x] 覆盖 Host Read panic 时 invocation defer 释放已获取租约。
- [ ] 覆盖 VBA 执行期间 panic 与回调重入策略。
- **提交：** `54e351f`。


### P10-HOST-LEASE-RELEASE-ERRORS — 释放错误聚合与调用期 panic 清理

- [x] 多个 Host lease release 同时失败时，仍尝试释放全部租约，并通过 errors.Join 保留每个错误供 errors.Is 检查。
- [x] Host Read 在租约持有期间 panic 时，调用入口 defer 释放租约后继续传播 panic。
- [ ] 覆盖 VBA 过程执行阶段 panic、Host 回调重入以及 release panic 与原始执行错误的组合。
- **提交：** `7b69d58`。


### P10-HOST-VERSIONED-SCALAR — Host 标量 ByRef 乐观并发控制

- [x] 增加可选 `runtime.VersionedArgumentReference`，以原子值+token 快照和 compare-and-write 支持标量 ByRef。
- [x] Host ByRef staging 捕获版本 token；提交前 CAS，冲突时拒绝覆盖外部更新。
- [x] 对此前已提交的 versioned location 使用新 token 执行补偿 CAS，避免回滚覆盖并发外部写入。
- [x] 测试 versioned commit 成功，以及快照后外部更新导致的冲突保护。
- [ ] 为多 location 部分提交补充 CAS rollback 冲突测试；数组需单独设计 versioned metadata snapshot。
- **实现提交：** `33306b6`, `fd02e59`, `0c6051f`, `b820540`, `63f8e12`, `d92dea1`, `63eeaf6`, `01eaad6`, `c329650`, `be25d52`, `6ef0ac9`, `2a96bc0`, `0a0f56e`, `e01616e`, `05d151e`。


### P10-HOST-VERSIONED-ROLLBACK-CONFLICT — 多位置版本化补偿冲突

- [x] 增加两个标量 Host location 的部分提交测试：第二个 location 的 CAS 因外部修改失败。
- [x] 验证解释器对第一个已提交 location 执行补偿 CAS；若补偿前又发生外部修改，保留外部值并报告 rollback error。
- [x] 验证 HostArgumentWriteError.StorageMayBeInconsistent() 反映补偿失败，且 errors.Is 可识别版本冲突。
- [x] 增加重复 identity / alias 参数共享版本 token 的专门覆盖：首个 wrapper 仅实现旧接口，后续 alias 提供 versioned 扩展。
- **提交：** 3021a27、e3c4e59。


### P10-HOST-VERSIONED-ALIAS-NEGOTIATION — Alias 版本能力协商

- [x] 同一 Host identity 的任意 alias wrapper 实现 VersionedArgumentReference 时，staging 选择该版本化视图进行一致快照与 CAS 写回。
- [x] 保留首个 wrapper 作为 location 的传统引用视图；版本能力只从相同 identity 的 alias 集合中协商，不跨 location 选择。
- [x] 增加首个 alias 为 legacy wrapper、后续 alias 为 versioned wrapper 的调用测试。
- **提交：** f9b596f、abea979、e976b02。


### P10-HOST-VERSION-TOKEN-CONTRACT — 版本令牌契约错误处理

- [x] 增加 runtime.ErrHostArgumentVersionTokenInvalid，区分版本冲突与 Adapter 违反 token 契约。
- [x] 初始 ReadWithVersion 返回空 token 时拒绝执行 VBA 和 CAS 写回。
- [x] CompareAndWrite 写入成功却返回空新 token 时，将当前 location 标记为潜在不一致，不进行不安全的盲目补偿。
- [x] 普通 CompareAndWrite 错误按 Adapter 不修改存储的契约处理，并验证不误报部分提交。
- [x] 增加多个位置场景：先前 location 回滚 CAS 实际恢复值但返回空 token，解释器报告 rollback uncertainty。
- **提交：** 876284f、a93d803、40c6476。


### P10-HOST-ROLLBACK-TOKEN-UNCERTAINTY — 补偿 CAS 空令牌

- [x] 覆盖前一位置已提交、后一位置 CAS 冲突、补偿 CAS 实际恢复值但返回空令牌的场景。
- [x] 验证原始版本冲突与补偿令牌违例同时可通过 errors.Is 检索，并报告对应 RollbackErrors。
- **提交：** 2f34421。


### P10-HOST-ARRAY-VERSIONED-SNAPSHOT — Host 数组版本化快照与条件写回

设计依据：`docs/HOST_ARRAY_VERSIONING.md`。前 6 项 Runtime/Interpreter 能力已实现并提交；完整回归矩阵与 CI 验收仍待完成。

- [x] 新增可选 Runtime `VersionedArrayArgumentReference` 契约，原子返回 Array Value + 完整 ArrayArgumentMetadata + 非空版本令牌。
- [x] 定义数组版本冲突与 token 契约错误，明确普通失败、部分提交和 rollback uncertainty 的区别。
- [x] Host procedure 对同 identity alias 协商同一个版本化视图；快照前完成 lease 获取，快照后逐个验证所有 VBA 声明。
- [x] staging 保存原始 value、完整 metadata 与 version；ReDim/Erase/元素写入只改变 staging。
- [x] 实现 value + metadata 的 CompareAndWriteArray，提交时只写一次最终状态。
- [x] 实现多 location 逆序 CAS 补偿；使用每次成功提交返回的新 token，冲突时不得覆盖外部更新。
- [x] 覆盖空初始/提交/补偿 token、部分提交、alias、Enum/UDT、ReDim Preserve、多维数组、提交冲突/回滚冲突及 legacy Adapter 回退。
- [ ] Go 1.23 定向、全量、race、vet 验收并取得包含真实 steps/logs 的 CI 结果。
- **设计文档：** `docs/HOST_ARRAY_VERSIONING.md`。
- **边界：** 版本化数组快照与 CAS 已接入 Host procedure；旧 Adapter 仍走 legacy metadata + Read + Write 路径。完整 Enum/UDT/多维/异常补偿矩阵尚未在版本化路径验收。


### P10-HOST-INVOCATION-PANIC-CLEANUP — 调用期 panic 与租约清理错误

- [x] Host ByRef 调用在持有 lease 期间发生 panic，且 release callback 同时失败时，使用结构化 panic wrapper 同时保留原始 panic payload 与 cleanup error。
- [x] 增加真实 Host procedure Read panic 回归，验证 lease 释放、零 Host 写回、原始 panic payload 可取回、cleanup error 可由 errors.Is / errors.As 检索，并正确标记 WritesCommitted=false。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- [ ] 扩展至 Host Write/CompareAndWrite panic、多个 lease release 同时失败及回调重入场景。
- **提交：** `9922971a650403ee8c8dd12119616dda0d5bf38c`、`20e07b4eb0c51dd59503b5065fe9afa81c44ddc9`。


### P10-HOST-ADAPTER-WRITE-PANIC — Host 写回阶段 Adapter panic 安全

- [x] 将 Host `Write`、`CompareAndWrite`、`CompareAndWriteArray` 的 panic 转换为结构化 `HostArgumentAdapterPanicError`，纳入既有 HostArgumentWriteError / 补偿流程。
- [x] legacy `Write` panic 后允许对当前 location 执行 best-effort 原值补偿；补偿 panic 转为 rollback error，不再逃逸并中断后续清理。
- [x] versioned CAS panic 视为提交结果未知，不使用旧 version token 盲目重试；通过 rollback error 明确标记 Host storage 可能不一致。
- [x] Adapter panic payload 若本身为 error，通过 Unwrap 暴露给 errors.Is / errors.As。
- [x] 增加 legacy Write “先改值后 panic、随后补偿成功”与 versioned CAS “提交后 panic、不得使用旧 token 重试”两组回归测试。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **提交：** `8777670e0b70fc833034ebfeac740919017d6b58`、`543bede6e17475cd3f3d7ba824c9c481db3be7b6`、`75c5566d042ebf4cff665da1f0e96d58ff6f70f8`。


### P10-HOST-ROLLBACK-PANIC-CONTINUATION — 回滚 panic 隔离与多 location 清理继续性

- [x] 覆盖单 location 的初始 Write panic + rollback Write panic；确认主错误和回滚错误分别保留，panic payload 的 error 链可通过 errors.Is 检索，并将 Host storage 标记为可能不一致。
- [x] 覆盖多 location 逆序补偿：第二个 location 初始写回 panic，第一个 location 回滚 panic；确认回滚循环不会因首个恢复失败而中止，后续 location 仍成功恢复。
- [ ] 增加 versioned array CompareAndWriteArray panic、rollback panic 与元数据快照一致性测试。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **测试提交：** `792e661e6f10a3a7acd867ea099e19c5772fd471`、`2889dc527b6e1848778f594d9584debc3dd0a3bc`。


### P10-HOST-VERSIONED-ARRAY-PANIC — 版本化数组 CAS panic 不确定性

- [x] 新增版本化数组 Host fake，覆盖 CompareAndWriteArray 已修改数组值/metadata 与版本后 panic 的情形。
- [x] 验证 panic 被包装为 HostArgumentAdapterPanicError，保留原始 error payload，并纳入 HostArgumentWriteError。
- [x] 验证未知提交结果被记入 RollbackErrors / StorageMayBeInconsistent，且不使用过期 token 盲目补偿或重试。
- [x] 增加“前序数组 CAS 已成功、后续 location 写回失败”时使用最新 token 恢复原始 Value + 完整 metadata 的回归；补偿 CAS 在完成恢复后 panic 时保留错误并标记状态不确定。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **测试提交：** `44f13513387f9af97656f3fb661063110617096e`。


### P10-HOST-ARRAY-ROLLBACK-AFTER-LATER-FAILURE — 数组提交后的后续写回失败与补偿

- [x] 覆盖 VersionedArray CAS 首次提交成功、后续标量 Host Write panic 的组合事务。
- [x] 验证数组补偿使用首次 CAS 返回的新 token，而不是最初读取 token。
- [x] 验证恢复原始数组 Value 与完整 metadata（Bounds、Fixed、ElementDefault 等），且补偿成功时不误报 StorageMayBeInconsistent。
- [x] 覆盖数组补偿 CAS 已恢复 Value/metadata 后发生 panic：保留 rollback AdapterPanic 与 panic payload，标记存储状态不确定，且不使用旧 token 重试。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **测试提交：** `83b578304ec77c33454246c449d548a1bb688263`、`237193911e55794a30ae42c41ea46395d5c50dab`。


### P10-HOST-MULTI-ARRAY-COMPENSATION — 多数组 location 部分提交与逆序补偿

- [x] 覆盖第一个 VersionedArray location CAS 成功、第二个数组 location CAS 返回冲突的部分提交场景。
- [x] 验证第一个 location 使用首次提交返回的新 token 执行补偿 CAS。
- [x] 验证补偿恢复原始 Array Value bounds 与完整 metadata，且成功补偿不报告 storage inconsistency。
- [x] 验证冲突的第二个 location 按 CAS 契约不发生修改、不执行不安全的 legacy rollback。
- [x] 覆盖前序数组提交后续标量失败时，数组 rollback CAS 自身 panic 的错误聚合与未知状态标记。
- [x] 覆盖首次 VersionedArray CAS 已应用修改后 Adapter panic：保留原始 panic、标记提交结果未知、不用过期 token 补偿，并阻止后续 Host location 写回。
- [x] 覆盖第二个 VersionedArray CAS 已应用修改后 panic：第二个位置不使用旧 token 重试，前一个已提交数组仍用自身新 token 逆序补偿，且后续标量不写回。
- [x] 覆盖三个 VersionedArray 中第三个初始 CAS 冲突、前两个补偿 CAS 连续冲突：聚合两个补偿错误并按逆序提交顺序报告，同时保留外部写入。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **测试提交：** `3d85bab92b37a799d26ed60749436224ed2c9eb1`、`e9b641b3e47780322fced086af9555d9a864bfee`。



### P11-ERR-CLEAR-HISTORY — Err.Clear 与最近一次错误记录生命周期

- [x] 验证 `Err.Clear` 清空 Number/Description/Source/HelpFile/HelpContext 等公开 Err 属性。
- [x] 验证 `Err.Clear` 不清除供 `Error()` 无参调用使用的最近一次已引发错误描述与编号。
- [ ] Go 1.23 CI 验收定向测试、全量测试、race 与 vet。

- [x] 覆盖 `Resume Label` 大小写不敏感跳转、handler 退出与公开 Err 属性清空，同时保留 `Error()` 最近一次引发错误描述。
- [x] 覆盖调用方 `On Error Resume Next` 接收嵌套过程 `Err.Raise`：保留 Number/Source/Description 与 `Error()` 最近错误历史，跳过失败调用后继续执行，并验证调用栈恢复。
- [x] 覆盖子过程错误处理器内部再次执行显式 `Err.Raise`：调用方 handler 接收原始 Number/Source/Description 与 Error() 历史，Resume Next 跳过失败调用，调用栈与 handler 状态恢复。
- [x] 覆盖子过程在自身 Handler 内执行 `On Error GoTo 0` 后，后续显式 Err.Raise 不再被本地 handler 截获，而是交由调用方 handler 处理；验证错误元数据与调用状态恢复。

### P10-HOST-ROLLBACK-AGGREGATION-AND-ARRAY-ALIAS — 多重补偿失败与数组别名单次提交

- [x] 验证多个 Legacy ByRef location 的初始写回与逆序补偿均可独立失败。
- [x] 验证多个 rollback error 全部聚合，主写回错误与每个 rollback 错误均可通过错误链检索。
- [x] 验证 rollback error 按逆向提交顺序排列，并继续处理其余 location。
- [x] 验证同一 VersionedArray storage identity 被两个 ByRef 数组参数引用时只读取一次快照、只执行一次 CAS 提交。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **测试提交：** `bf4144a50c439accd9db86660eb5a3c58334e50e`。


### P10-HOST-DETERMINISTIC-ALIAS-CAPABILITY — 别名 wrapper 能力协商确定性

- [x] 标量 ByRef 同一 identity 存在 legacy wrapper 与多个 versioned wrapper 时，按参数顺序选择第一个 versioned wrapper。
- [x] 版本快照与 CAS 写回使用同一个被选中的 wrapper，避免 map 遍历顺序改变 Adapter 实例选择。
- [x] 数组 versioned wrapper 候选遍历同步改为参数顺序，消除 map iteration 非确定性。
- [x] 修正 Host procedure 中 staging proxy 与 lease provider 独立协商的注释契约。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **实现提交：** `7a95271da87df507eed7cfbabec25860cfe72f5f`、`4dd0141c86b0f0c808feb8843c8217db0584d461`。
- **测试提交：** `2e091c9ae3c713c2898e05b0ef92c546c07b2822`。


### P10-HOST-CROSS-WRAPPER-CAPABILITY-COMPOSITION — 跨 wrapper 能力组合契约

- [x] 修复标量 versioned alias provider 扫描中的 map iteration，统一按 supplied 参数顺序确定性选择。
- [x] 新增 lease provider 与 versioned scalar provider 分属不同 alias wrapper 的调用级测试，验证 lease 覆盖快照/CAS 写回。
- [x] 在 Host Adapter 并发协议中明确：相同 identity 不自动意味着共享锁、版本域或事务；Adapter 必须保证 lease、snapshot、CAS 指向同一底层存储。
- [ ] 为多个 VersionedArray wrapper 增加同等确定性选择测试，并验证值、metadata、token 来自同一原子快照。
- [x] 对 Adapter wrapper 的共同 storage/transaction handle 建立可执行契约测试。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- **实现提交：** `9735469f0c5d23b59e65d87be9d18dcf4683b150`。
- **测试提交：** `7415708dfd3f21cc429974e8a68b09e18e1b2d1b`。
- **协议文档提交：** `31c3fd34ea290179818d268a3cc199fe33aee31b`。


### P10-HOST-VERSIONED-ARRAY-ALIAS-ORDER — 数组版本化 alias provider 确定性

- [x] 新增两个 alias wrapper 均支持 VersionedArray 时的参数顺序选择测试。
- [x] 验证 snapshot 与 CAS 由同一个首选 wrapper 执行，且底层只发生一次快照和一次条件写回。
- [x] 在 Host Adapter 并发协议中明确数组版本 token 只能由生成它的 provider 对应版本域解释。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 go test ./...、go test -race ./... 与 go vet ./...。
- 测试提交：bae7b8affdb69fb91f1a7dc02f30551e6dcbae58。
- 协议文档提交：d15def278ed7df1f5584cee48778b588425a071d。


### P10-HOST-VERSIONED-ARRAY-SNAPSHOT-METADATA-DRIFT — 数组原子快照 metadata 漂移

- [x] 增加 preflight metadata 与原子 value/metadata/version snapshot 不一致的 Host Adapter 回归用例。
- [x] 验证漂移在 VBA 执行前被拒绝，且不发生 CAS 或后续 Host 参数写回。
- [x] 扩展 Fixed、ElementTypeIdentity、ObjectTypeName、ObjectTypeIdentity 的独立漂移用例；测试代码已提交，尚待执行验收。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- 基础 bounds 漂移测试：`eb91f608ca14e04447adfe28eee6d55be4c0b398`。
- 元数据漂移矩阵：`967dee3ff7ded2653befca28b4e7a590f084d97a`、`12e5849b42d94827a46698a907bffa0a5162a63f`。
- 当前勾选仅表示测试代码已提交；尚未取得编译或运行通过证据。


### P10-HOST-ARRAY-ELEMENT-DEFAULT-EQUALITY — Host 数组默认元素值一致性

- [x] 元数据比较在 Variant Kind 与类型身份匹配后继续比较可比较的标量默认值。
- [x] Enum 默认值同时比较 Enum declaration identity 与底层数值；UDT 默认值按声明名与 identity 比较。
- [x] 增加 Long 默认值从 0 漂移到 1 的原子快照拒绝测试。
- [ ] Go 1.23 CI 验收 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- 实现提交：`8b79b10a585ed8a3de9e05ac8dc25d3cde10eabe`；测试提交：`56059297b6973f9bb2f3a62e7993985218819e31`。
- 当前勾选表示实现与测试代码已提交，不代表测试执行通过。

### P10-HOST-SHARED-TRANSACTION-IDENTITY — Lease 与版本化数组共享事务域

- [x] 新增 Runtime `HostArgumentTransactionIdentity` 可选契约。
- [x] Host procedure 在 versioned array snapshot 前验证 lease provider 与 array provider 的 transaction identity 一致且非空。
- [x] 增加跨 wrapper 集成测试：匹配、冲突、lease identity 缺失、array identity 缺失；冲突时不读取快照、不执行 CAS，并释放 lease。
- [ ] 补充共同事务句柄的并发/重入契约测试，并在 Go 1.23 CI 中完成 gofmt、定向测试、全量 `go test ./...`、`go test -race ./...` 与 `go vet ./...`。
- Runtime/Interpreter：`f8138dcee9b8671fe46939f5cd15b3de47ad38e3`、`f3f449d6844f47f8cafcd4aa6231a7f3075754bb`；测试：`5cfb1ff524706d83cff2fd6cf4e00a9eee9c9e0f`；协议文档：`e582b2854cad02d159c0b6c764f818129f3260b6`。
- 当前勾选表示代码已提交，测试尚未执行验收。

### P10-HOST-VERSIONED-ARRAY-LEASE-CONCURRENCY — 版本化数组租约并发

- [x] 增加 8 个独立 EvaluationContext 并发访问同一 Host VersionedArray 的测试，每个执行 25 次递增。
- [x] Adapter 使用同一共享 mutex lease 保护 metadata preflight、原子快照、staging 和 CAS；校验最终值为 200、snapshot/CAS 各 200 次。
- [ ] 在 Go 1.23 环境执行定向测试与 `go test -race ./...`，确认无数据竞争及丢失更新。
- 测试提交：`27c7ae7fb9c98dc49665fa96e69b0e89e034ebd8`、`25a93062973640077e79cd7df960dd226ce5f35e`。
- 最新 Actions Run #6001 立即失败且未提供 job steps/logs，验收仍待诊断。
- 协议补充：`docs/HOST_ADAPTER_CONCURRENCY.md` 已记录共同事务身份、数组 lease 并发测试和重入/线程亲和要求；提交 `eeda9ba645c3b140612e718679c59d4aa3a2d346`。

### P10-HOST-CI-DIAGNOSTICS — Host 并发测试 CI 可诊断性

- [x] 复核并修正新增 VersionedArray 并发 fixture 的字段格式对齐。
- [ ] 取得 Actions Run #6007 的 annotation/log，定位 3 秒内失败原因；当前 Jobs steps 为空，logs 下载返回 BlobNotFound。
- [ ] 在 Go 1.23 环境执行 gofmt、定向并发测试、全量测试、race 和 vet；在真实执行前不标记验收完成。
- 并发测试新增精确 token 递进和 Bounds 元数据稳定性断言；提交 `38028a902bdc26690c9d7587f6d35acf4fbc4d35`。

### P10-HOST-MIXED-ARRAY-SCALAR-ROLLBACK — 多数组与标量混合补偿

- [x] 新增两个 VersionedArray + 一个标量 ByRef 的混合提交失败测试。
- [x] 验证标量写回失败后两个数组均恢复原值及 Bounds metadata，CAS 使用提交后的新 token，版本链分别推进两次。
- [ ] 在 Go 1.23 环境运行定向测试、全量测试和 race 检测。
- [ ] 增加第二个数组 CAS 失败、前一数组补偿冲突的组合故障注入，验证外部写入保留及 `StorageMayBeInconsistent` 精确性。
- 测试提交：`a16493f2213e54a790337927dbded97a469354e9`。
- [x] 增加第二数组 CAS 冲突 + 第一数组补偿冲突的组合故障注入，验证外部写入保留及 `StorageMayBeInconsistent` 报告。
- 新测试提交：`7d13b607a0a7410bcb8b1fb898cbdd254ad76b8d`。

### P10-HOST-LEASE-PARTIAL-ACQUIRE-CLEANUP — Lease 部分获取失败清理

- [x] acquisition 同时返回 error 与 cleanup closure 时，先清理本次部分获取资源，再逆序清理此前已获取的 leases。
- [x] 聚合原始获取错误、当前部分清理错误及此前 leases 清理错误；cleanup panic 转为可检查错误。
- [x] 增加 LIFO 顺序与 errors.Is 错误链回归测试。
- [ ] 在可用 Go 1.23 CI runner 上验证新增测试及 `go test -race ./...`。
- 代码/测试提交：`3cbe080b6ff64a3d762d200fa9dadbc790fd48da`、`bd787602ebb2738f4386d7d3538884a7ea35ac87`。
- [x] 增加部分 Lease cleanup panic 与此前 Lease release error 同时发生的组合故障测试，确认清理继续执行且错误链保留。
- 新测试提交：`95b4bf8d7293542c7007a536836e72b3cf2ad642`。
- [x] 增加 Host Adapter `Read()` 回调同步重入同一 EvaluationContext 的集成测试，验证内外层同名模块过程解析及调用状态恢复；同一 Lease 重入和 Context 并发安全仍独立待定义/验证。
- [x] 覆盖 Host `Read()` 回调重入同一 Context 时，内层 VBA `Err.Raise` 的错误信息、ByRef staging 不提交、Lease 清理及外层调用继续执行。
- [x] 覆盖内层 Host `Read()` panic 穿过重入调用时的双层 Lease 释放、外层写回抑制与解释器调用帧恢复。




### P10-HOST-VERSIONED-SCALAR-LEASE-TRANSACTION — 标量版本化写回与 Lease 事务域一致性

- [x] 当标量 VersionedArgumentReference 与 invocation lease 由不同 alias wrapper 提供时，要求双方实现 HostArgumentTransactionIdentity，并校验相同的非空事务域。
- [x] 在 ReadWithVersion 与 VBA 过程执行前拒绝事务域不匹配，避免错误 lease 保护错误 CAS 版本域。
- [x] 增加同事务域成功路径与异事务域拒绝路径的端到端回归测试；拒绝路径断言版本化 Provider 未被调用、CAS/写回次数为零且 Host 值不变。
- [ ] Go 1.23 定向、全量、race、vet 验收并取得真实 workflow steps/logs。
- 实现提交：d38c17a32d66c759ea821eca45256fe99974ea65；测试提交：67a7b06328596b66987c34d7cdc04588d4d8d5b2。
- 当前仅实现与文档已提交；对应回归测试和运行验收尚未完成，不得标记为兼容性验收通过。
- 补充空事务身份拒绝回归：`TestHostProcedureRejectsEmptyScalarLeaseTransactionIdentity`；异事务域拒绝回归：`TestHostProcedureRejectsLeaseAndVersionedScalarAliasesFromDifferentTransactions`。
- 最新测试提交：`7253dc2c52556119d3dc81d842434bc849f08e00`；CI Run #6118 仍 failure，Jobs API 返回 steps=null，日志下载不可用，不能定位为代码失败或环境失败。

### P10-HOST-VERSIONED-ARRAY-SNAPSHOT-VALUE-INTEGRITY — 原子快照值与元数据一致性

- [x] 增加 VersionedArray Adapter 返回非数组值、Value rank/bounds 与 metadata 不一致、元素默认声明与 metadata 不一致的回归测试。
- [x] 验证异常快照在进入 VBA 前被拒绝，不执行 CAS、legacy Read/Write 或后续 Host 参数写回。
- [ ] Go 1.23 定向、全量、race、vet 验收并取得真实 workflow steps/logs。
- 测试提交：5b45cb45165e5d5c244e632b6f61aa1bd1bc718c。
- 当前测试代码已提交，尚无该提交对应的可诊断 CI 运行结果；不得视为验收通过。

### P10-HOST-NON-ERROR-PANIC-PAYLOAD — 非 error panic payload 可观测性

- [x] 增加 Host Read panic 使用 string 等非 error payload、同时 Lease release 失败的端到端测试；验证原始 payload 通过结构化 wrapper 的 Value 保留，cleanup error 仍可由 errors.Is/errors.As 检索，Lease 释放且无 Host 写回。
- [ ] Go 1.23 CI 验收定向测试、全量测试、race 与 vet。
- **测试提交：** 3daef0207be2d432f9111b2c3688080346aae308。

### P10-HOST-MULTI-LEASE-RELEASE-FAILURES — 多 Lease 释放失败聚合

- [x] 新增 `TestHostProcedureAggregatesMultipleLeaseReleaseFailures`：两个不同 Host location 的 Lease release 均返回独立 sentinel error；验证两个错误都可由 `errors.Is` 检索，`errors.As` 可取得结构化 `HostArgumentLeaseReleaseError`，并保留 `WritesCommitted=true)。
- [x] 验证多个 release 均失败时仍按 LIFO 尝试释放全部 Lease，held 计数归零，已经完成的 Host 写回不被错误报告为未提交。
- [ ] Go 1.23 CI 定向测试、全量测试、race 与 vet 验收。
- **测试提交：** c1f555391c1898248fbd5aa24459947e726d6422。

### P10-HOST-PANIC-MULTI-LEASE-CLEANUP — Invocation panic 与多 Lease 清理失败

- [x] 新增 `TestHostProcedurePanicPreservesMultipleLeaseReleaseFailures`：Host Read panic 与两个 Lease release error 同时发生时，验证原始 panic payload 保留，两个 cleanup 原因均可由 `errors.Is` 检索。
- [x] 验证 `errors.As` 可取得 `HostArgumentLeaseReleaseError`，panic 发生在写回前时 `WritesCommitted=false`，且所有 Lease 按 LIFO 释放、无 Host 写回。
- [ ] Go 1.23 定向测试、全量测试、race 与 vet 验收。
- **测试提交：** d4ca7e20fc7a9d770c43f276cf9db7cbeb0994b9。

### P10-HOST-MIXED-LEASE-RELEASE-FAILURES — Release panic 与普通错误混合聚合

- [x] 新增 `TestHostProcedureAggregatesReleasePanicAndReturnedError`：一个 Lease release 返回普通 sentinel error，另一个 Lease release panic；验证两种故障均能通过 `errors.Is` 检索。
- [x] 验证混合故障下仍按 LIFO 尝试释放所有 Lease，held 计数归零，Host 写回结果保持已提交，`WritesCommitted=true`。
- [ ] Go 1.23 定向测试、全量测试、race 与 vet 验收。
- **测试提交：** 8d057814f8448606ab9867b904b0e0d586214236。

### P10-HOST-ACQUIRE-PANIC-MULTI-CLEANUP — Acquire panic 与多 Lease 清理混合故障

- [x] 新增 `TestHostProcedureAcquirePanicAggregatesMultiplePriorLeaseCleanupFailures`：第三个 Lease Acquire panic，前两个已获取 Lease 分别在 Release 时返回普通 error 与 panic；验证三个故障原因均通过 `errors.Is` 保留。
- [x] 验证此前 Lease 按 LIFO 继续清理、全部 held 计数归零，且 acquisition 阶段失败不会发生 Host 写回。
- [ ] Go 1.23 定向测试、全量测试、race 与 vet 验收。
- **测试提交：** 792452206c1c76f37ef8ea5267a5483797d900bf。

### P10-HOST-NIL-LEASE-RELEASE — 成功获取却缺少 Release 回调

- [x] 新增 `TestAcquireHostArgumentLeasesRejectsNilReleaseAndCleansPriorLeases`：Lease provider 返回 `nil, nil` 时，验证解释器将其作为 acquisition 协议错误拒绝。
- [x] 验证此前已成功获取的 Lease 仍被释放，清理失败仍可通过 `errors.Is` 检索，并确认失败 location key 可诊断。
- [x] 在 `docs/HOST_ADAPTER.md` 明确 `nil, nil` 不属于成功获取，且必须清理此前 Lease。
- [ ] Go 1.23 定向测试、全量测试、race 与 vet 验收。
- **测试提交：** 5951f03c0b86ff3441c284e5011aa4f965af05a2。
- **契约文档提交：** 08a28b5b27498a6d0e80fb5a7479814e1783d922。

### P10-HOST-TYPED-NIL-LEASE-PROVIDER — typed-nil Lease capability 防御

- [x] 修复 `acquireHostArgumentLeases`：识别实现了 `ArgumentReferenceLease` 但底层值为 typed-nil 的接口值，返回带 location key 的结构化 acquisition error，不调用 nil receiver。
- [x] 新增 `TestAcquireHostArgumentLeasesRejectsTypedNilProviderBeforeAcquiringAnyLease`：即使前面已有合法 Lease provider，也必须在开始任何 Acquire 前完成 provider 预检；typed-nil 不得造成 panic 或部分持锁。
- [x] 更新 `docs/HOST_ADAPTER.md`，明确 Lease provider 不得是 typed-nil。
- [ ] Go 1.23 定向测试、全量测试、race 与 vet 验收。
- **实现提交：** 9e3a73f3a20106e608ac3cf30e036378b2ccecb8；**测试提交：** a042e12703255dec632fb75f5d4efd10170c6954；**契约文档提交：** e4bb4ae6756a2c9f93ab650046b7a8fae5b5099c。

## 2026-12-05 — Sample Host ByRef identity once per invocation

- 将 ByRef identity 采样移动到 Lease acquisition 之前：每个有效 ByRef 参数只调用一次 `ArgumentReferenceIdentity()`。
- Lease 分组、数组元数据预检、别名声明检查、共享 staging 和版本化 alias wrapper 选择统一复用同一份 `argumentIdentity` 快照；数组元数据 helper 增加可选快照参数，保留既有内部调用兼容性。
- 新增 `TestHostProcedureSamplesByRefIdentityOnceBeforeLeaseAcquisition`：测试引用在第一次身份查询后故意改变返回值，验证整次调用只查询一次，仍使用首次身份获取 Lease、读取、写回与释放。
- 更新 `docs/HOST_ADAPTER.md`，明确 identity 在一次调用期间必须稳定。
- 实现提交：`22c6dd2dd216eb6b97cc1066935b37c98bf85e2a`；数组预检提交：`d4c61503132581ac69f4afe3b28263ace7e4907a`；测试提交：`cb8e0b92be3704b0e7d22ea54f2954f46a969e37`；契约文档提交：`a891884195751c99ab96803a6eae14910f2fe0f7`。
- 尚未执行本地 Go 测试；需检查本轮 CI。

## 2026-12-05 — Reject typed-nil Host ByRef references before callbacks

- 新增 `isNilHostArgumentReference`，识别 `runtime.ArgumentReference` 接口中底层为 nil 的指针/映射/切片等值。
- Host procedure 在 identity 采样及任何可选能力调用前，统一拒绝 typed-nil ByRef 引用并返回 `ErrUnsupportedArgument`，避免 identity、Lease、versioned scalar/array 或 Read/Write 方法对 nil receiver 执行。
- 新增 `TestHostProcedureRejectsTypedNilByRefReferenceBeforeCallbacks`，使用实现 Host 引用与 Lease 接口的 typed-nil 指针验证入口防御。
- 更新 `docs/HOST_ADAPTER.md`，明确 ByRef 引用不得为 typed-nil。
- 实现提交：`7036615965fbb9800581f2286f9a6b900ab077fa`；测试提交：`0f779126980b7b0563dd39845efffee58a13d8b5`；契约文档提交：`dd7739a84d59bbd2dbd8b1f26142eb169d3eb4d5`。
- 未执行本地 Go 测试；CI 待核实。

## 2026-12-05 — Sample Host transaction identities once during capability validation

- 将 Lease/versioned scalar 与 Lease/versioned array 的事务身份比较收敛到 `hostArgumentTransactionIdentitiesMatch`。
- 每次配对校验分别对 Lease provider 与 versioned provider 调用一次 `HostArgumentTransactionIdentity()`，缓存局部快照后比较；不再在布尔条件中重复调用 Adapter callback。
- 缺失能力、typed-nil provider、空事务身份或身份不一致均拒绝配对。
- 新增 `TestHostArgumentTransactionIdentityValidationSamplesEachCallbackOnce`，覆盖匹配、不匹配、空身份及每侧只调用一次。
- 更新 `docs/HOST_ADAPTER.md` 明确事务身份方法的单次采样契约。
- 实现提交：`57701a1170c315599e821a8b637af8cb2ff6b35a`；测试提交：`050cd1a66d1a6de9d3d210a1a76dfbc897f4343e`；契约文档提交：`2b3ec72af7e5bc9cedcbb09315ffa706c4f28fb6`。
- 未执行本地 Go 测试；CI 待核实。


## 2026-12-05 — P10 Type Library property index alias identity

- [x] Resolve source-visible index parameter types for each Property Get/Let/Set family during provider-aware validation.
- [x] Compare canonical library-qualified identities after local and cross-library alias resolution.
- [x] Accept distinct local aliases that resolve to the same external type.
- [x] Reject accessor index parameters that resolve to different external types.
- [ ] Add fixture-based import round trips for TYPEATTR/FUNCDESC/PARAMDESC/VARDESC metadata.
- [ ] Run gofmt, focused Type Library tests, `go test ./...`, `go test -race ./...`, and `go vet ./...` on an allocated runner.
- Implementation: `06ab1319f4ce5d794f4a0d189b8c7fa6ec585e86`; tests: `2e2db58bd58c60d30f20834a7560e847dfe631bf`.
- Actions run #7584 is queued; no verification pass is claimed.


## 2026-12-05 — TypeLib import metadata edge cases

- [x] Preserve explicit ByRef/ParamArray/Optional/default semantics when raw PARAMFLAGS are absent.
- [x] Preserve presence of a zero-valued PARAMFLAGS bitset.
- [x] Verify library major/minor/LCID, type GUID and visibility metadata.
- [x] Verify member default/hidden/restricted metadata and clone preservation.
- [ ] Add deterministic fixture corpus and import/clone/normalized-serialization round-trip assertions.
- [ ] Restore a functioning CI runner and execute gofmt, `go test ./...`, and `go vet ./...`.
- Test commit: `3c21cda47c85df717aaf66e7edec1cdad62758ae`.


## 2026-12-05 — Versioned TypeLib snapshot serialization

- [x] Add schema-versioned portable JSON snapshot encoding/decoding.
- [x] Validate models before serialization and after deserialization.
- [x] Preserve concrete scalar value types instead of degrading JSON numbers to float64.
- [x] Preserve nil default presence and representative TypeLib metadata across round trips.
- [x] Reject unsupported opaque payloads, malformed/unknown tags, unknown schema versions, and trailing JSON.
- [ ] Add a checked-in fixture corpus for Office-style TypeLib structures and cross-library references.
- [ ] Add fixture import → serialize → deserialize → provider-aware validation round-trip tests.
- [ ] Define explicit portable Automation VARIANT value tags (Empty/Null/Error/Currency/Decimal/SAFEARRAY).
- [ ] Execute gofmt, focused/full tests, race, and vet on a functioning runner.
- Commits: `6dad2d8`, `1830e43`, `fed4853`, `32c55aa`.


## 2026-12-05 — Automation VARIANT modeling

- [x] Add platform-neutral Automation VARIANT representation for scalar types and SAFEARRAY.
- [x] Preserve exact integer widths and Currency/Decimal decimal text.
- [x] Preserve SAFEARRAY dimensional lower bounds, lengths, and recursively typed elements.
- [x] Integrate AutomationValue into the versioned snapshot codec.
- [x] Validate scalar payload consistency, integer ranges, R4 representability, and SAFEARRAY bounds/counts.
- [x] Add round-trip and invalid-payload tests for the new representation.
- [ ] Add strict Currency/Decimal decimal parsing, scale, and range validation.
- [ ] Add reference/ByRef VARIANT semantics at the runtime marshalling boundary.
- [ ] Add real Office TypeLib fixture corpus and end-to-end validation.
- [ ] Run gofmt, tests, race, and vet on an allocated runner.
- Commits: `a408fb5`, `b7203d5`, `8c14d4f`, `a7cf875`, `749e3ce`.


## 2026-12-05 — Currency/Decimal validation

- [x] Enforce Currency decimal syntax, four-digit scale, and signed 64-bit scaled range.
- [x] Enforce Decimal decimal syntax, 28-digit scale, and 96-bit coefficient range.
- [x] Preserve original decimal text and scale without float conversion.
- [x] Add positive/negative boundary and malformed-input tests.
- [ ] Add VT_BYREF / VT_VARIANT wrapper semantics and nested variant representation.
- [ ] Add SAFEARRAY element type metadata and mixed/homogeneous array rules.
- [ ] Add real Office TypeLib fixture corpus and full round-trip/provider validation.
- [ ] Run gofmt, tests, race, and vet on a functioning runner.
- Commits: `62d75c8`, `ce4ba19`.


## 2026-12-05 — Automation invocation metadata

- [x] Represent VT_BYREF as a modifier with explicit referent and invocation-scoped reference identity.
- [x] Represent nested VT_VARIANT values.
- [x] Preserve SAFEARRAY element VARTYPE and validate homogeneous typed arrays versus mixed SAFEARRAY(VARIANT).
- [x] Validate finite floating-point values and OLE DATE calendar range.
- [x] Add round-trip and boundary tests for these semantics.
- [ ] Implement live runtime reference cells and ByRef argument copy-in/copy-out behavior.
- [ ] Expand nested VT_ARRAY | VT_VARIANT interoperability coverage.
- [ ] Add Office-style TypeLib fixtures and end-to-end provider validation.
- [ ] Run gofmt, tests, race, and vet on an allocated runner.
- Commits: fada66b, 8b29d94, 7ad455a, fcdc2ca, 62d31fa, 7d07710, f9fad76, 7c16e02.


Clarification on ByRef layering: the interpreter/runtime already contains substantial ByRef argument binding, alias grouping, Host argument leases/transactions, and array-reference handling (for example internal/interpreter/argument_binding_plan.go, internal/runtime/host_argument_lease.go, and internal/runtime/array_reference.go). The new TypeLib AutomationValue.ReferenceID is a portable metadata/snapshot identity field; it does not replace or reimplement those runtime reference and transaction mechanisms. The next integration step should connect imported COM parameter metadata to the existing runtime argument-binding contracts rather than build a second reference-cell subsystem.


## 2026-12-05 — TypeLib parameter metadata and snapshot isolation

- [x] Validate raw PARAMFLAGS against normalized direction, Optional, HasDefault, Retval, and LCID fields.
- [x] Reject defaults without Optional and Optional ParamArray combinations.
- [x] Add import tests for [in,out], Optional+default, [out,retval], and LCID parameters.
- [x] Deep-clone AutomationValue payloads in TypeLib members, variables, and parameter defaults.
- [x] Add regression coverage for nested Variant and SAFEARRAY clone isolation.
- [ ] Connect TypeLib parameter metadata to existing Host procedure argument binding and marshaling.
- [ ] Add Office dispatch signature fixtures and retval/LCID projection tests.
- [ ] Run gofmt, focused/full tests, race, and vet on a functioning runner.
- Commits: cd5b856, d7e7300, 7528299, 8a23fc0, f930e10.


## 2026-12-05 — Runtime Dispatch metadata fidelity

- [x] Carry qualified return TypeLib identity into DispatchRequest.
- [x] Carry raw function flags, calling convention/code, and optional parameter count.
- [x] Carry qualified parameter TypeLib identity and raw PARAMFLAGS into DispatchArgument.
- [x] Validate normalized parameter fields against raw PARAMFLAGS at dispatch request construction.
- [x] Add propagation and mismatch regression tests.
- [ ] Add Office Dispatch signature fixtures and adapter-side LCID/retval/property-put tests.
- [ ] Run gofmt, focused/full tests, race, and vet on a functioning runner.
- Commits: c3665e9, 1c98d03, 883a12c, 3bcb02f, 5577e81.


## 2026-12-05 — Automation TypeLib importer metadata regression

- [x] Add a host-neutral importer regression spanning FUNCDESC calling-convention code, function flags, optional count, vtable offset, DISPID, qualified return type, and PARAMDESC direction/flags.
- [x] Verify IMPLTYPEFLAGS default/default-vtable/source/restricted relationships survive import and snapshot cloning; verify caller-owned and clone-owned identity pointers cannot mutate the imported snapshot.
- [ ] Run focused TypeLib tests, `go test ./...`, race, and vet on an allocated runner; resolve any failures before marking the batch accepted.
- [ ] Add checked-in fixture-driven import → snapshot encode/decode → provider-aware validation round trips for Office-derived metadata.
- Next: graph-level transitive dependency tests (cycle, shared dependency across projects), then reconcile remaining importer/exporter paths against TYPEATTR/FUNCDESC/IMPLTYPEFLAGS source fields.


## 2026-12-05 — Type Library dependency graph

- [x] Add a dependency-closure builder with deterministic dependency-first ordering.
- [x] Deduplicate shared dependencies and load each library at most once.
- [x] Detect dependency cycles and report the complete cycle path.
- [x] Reject provider identity substitution, invalid dependency snapshots, nil inputs, and canceled contexts.
- [x] Keep graph snapshots isolated; expose lookup through a cloning accessor.
- [ ] Run focused tests, full Go test suite, race, and vet on CI; investigate failures before acceptance.
- [ ] Extend graph coverage to cancellation during nested loads and very deep dependency chains; consider iterative traversal to avoid recursion depth limits.
- Next: connect dependency graph resolution to provider-aware validation so one validation pass can reuse a consistent dependency snapshot instead of reloading shared libraries repeatedly.


## 2026-12-05 — Graph-backed TypeLib validation

- [x] Add ValidateWithDependencyGraph with exact root identity matching.
- [x] Resolve referenced libraries only from the captured dependency closure, not by reloading the external Provider.
- [x] Return independent graph snapshots and reject missing graph nodes or canceled contexts.
- [x] Add tests for qualified external member return types, wrong graph root, missing dependency nodes, and cancellation.
- [ ] Verify compilation, formatting, focused tests, full suite, race, and vet on a functioning CI runner.
- Next: exercise transitive alias chains and cross-library Property Get/Let/Set resolution against the same graph; add a graph integrity validator for mutated exported map/order fields.


## 2026-12-05 — Dependency graph integrity validation

- [x] Add graph integrity validation for map/order cardinality, duplicate identities, nil/mismatched nodes, structural library validity, missing dependency edges, and dependency-first ordering.
- [x] Require the graph root to be the final node in dependency-first order.
- [x] Make graph-backed TypeLib validation reject externally mutated graph snapshots before resolving types.
- [x] Update regression coverage for graph mutation and missing dependency nodes.
- [ ] Obtain successful CI execution for formatting, compilation, focused tests, full suite, race, and vet.
- Next: add graph-backed cross-library alias/property accessor fixtures; harden graph traversal for very deep dependency chains.


## 2026-12-05 — Transitive alias validation and graph mutation regressions

- [x] Add a three-library fixture where a root member type resolves through an external alias in a middle library to an interface in a transitive dependency.
- [x] Verify each transitive dependency is loaded exactly once while constructing the graph and graph-backed validation reuses the captured closure.
- [x] Add graph mutation tests for dependency-first order corruption and missing ordered nodes.
- [ ] Verify Go formatting, compilation, focused/full tests, race, and vet on a functioning runner.
- Next: add Property Get/Let/Set cross-library identity fixtures and convert dependency traversal to an explicit stack to avoid recursion-depth sensitivity.


## 2026-12-05 — Iterative dependency traversal and graph-backed property validation

- [x] Replace recursive dependency-closure DFS with an explicit frame stack; preserve deterministic dependency-first order, cycle path reporting, shared-node deduplication, cancellation checks, and provider identity validation.
- [x] Add a 4,096-library chain regression to exercise deep traversal without recursive call-stack growth.
- [x] Verify graph-backed Property Get/Let canonical type identity across an external alias boundary, including mismatch rejection.
- [x] Verify graph-backed Property Set accepts interface targets and rejects record targets.
- [ ] Confirm gofmt, compilation, focused/full test suite, race, and vet using CI with readable job logs.
- Next: make provider-based validation build/reuse a single dependency graph per pass, then route all external alias/member/variable/property resolution through that snapshot; add benchmarks for broad and deep graphs.


## 2026-12-05 — Provider validation now uses one dependency snapshot

- [x] Make the public ValidateWithProvider build the complete declared dependency graph once per validation pass.
- [x] Route all existing alias, variable, method signature, CoClass interface, and Property Get/Let/Set checks through the graph-backed provider.
- [x] Keep ValidateWithDependencyGraph as the explicit API for callers that already own a validated graph snapshot.
- [x] Add a shared-transitive-dependency regression proving each external library is loaded once during validation.
- [ ] Verify gofmt, compilation, focused/full tests, race, and vet on a runner with accessible job logs.
- Next: add dependency graph benchmarks and expand SAFEARRAY/VARIANT/VT_BYREF conversion coverage in the Automation value layer.


## 2026-12-05 — Dependency graph performance baselines

- [x] Add deep-chain benchmark (1,024 libraries) with allocation reporting.
- [x] Add wide-fanout benchmark (1,024 direct dependencies) with allocation reporting.
- [ ] Execute benchmarks and record Go version, CPU, ns/op, B/op, and allocs/op on a functioning runner.
- Next: profile graph construction and validation; use measured results to decide whether to optimize cloning, sorting, or validation passes.


## 2026-12-05 — Portable Automation VARIANT boundary validation

- [x] Add structural validation for scalar Automation VARTYPE payloads, including exact Go payload types and scalar/array metadata separation.
- [x] Validate SAFEARRAY VARTYPE, payload shape, dimensional bounds, and flattened element count before decoding.
- [x] Bound nested SAFEARRAY/VARIANT conversion to 128 levels on both VBA-to-Automation and Automation-to-VBA paths.
- [x] Add regressions for malformed scalar payloads, stray bounds, array count mismatch, unsupported typed SAFEARRAY, and excessive nesting.
- [ ] Obtain a successful Go 1.23 CI run or execute equivalent checks in a local Go toolchain; current Actions jobs terminate without step/log metadata.
- Next: design a first-class Automation reference-cell adapter for VT_BYREF that preserves alias identity and transactional writeback; do not unwrap ByRef into copied Variant values.


## 2026-12-05 — Automation VT_BYREF reference cells and atomic writeback

- [x] Add stable-identity AutomationReferenceCell with owned snapshots, versioning, and defensive array cloning.
- [x] Represent VT_BYREF as an explicit AutomationValue descriptor holding a reference cell rather than an inline copied payload.
- [x] Support typed scalar ByRef descriptors, VT_BYREF|VT_VARIANT type changes, and Variant SAFEARRAY ByRef descriptors while preserving array bounds.
- [x] Add a multi-cell AutomationReferenceTransaction with alias deduplication, read-your-writes, staged isolation, stale-snapshot conflict detection, rollback, and atomic commit.
- [x] Verify all-or-none rejection when the final location in deterministic identity order becomes stale after earlier locations have been staged; assert exactly one Commit attempt, no publication, no Rollback, and one Close (`b00f89e`).
- [x] Enforce typed ByRef storage contracts and reject duplicate identities assigned to distinct cells.
- [x] Add regressions for alias identity, current-value reads, typed/Variant ByRef behavior, array bounds, transaction commit/rollback, and all-or-none conflict handling.
- [ ] Run gofmt, focused tests, full suite, race, and vet using a functioning Go 1.23 runner; current execution environment cannot resolve github.com for local checkout.
- [x] Bind DispatchArgument ByRef slots to shared AutomationReferenceCell instances using DispatchReferenceIdentity, with one snapshot per alias group.
- [x] Add successful Invoke writeback and explicit discard-on-failure lifecycle operations, including best-effort compensation for earlier immediate writes.
- [x] Reject missing references, non-comparable/invalid identities, incompatible aliased VARTYPE contracts, and identity callback panics.
- [x] Add Windows/amd64 native VARIANTARG scalar and BSTR marshalling with ABI-aligned 24-byte layout and VariantClear ownership.
- [x] Add a contiguous native VARIANTARG buffer with exact rgvarg stride, reverse cleanup, and partial-build failure cleanup.
- [x] Assemble Windows/amd64 DISPPARAMS with contiguous rgvarg, named DISPID storage, UINT count validation, and explicit KeepAlive support.
- [x] Reject native ByRef arguments until native pointer-cell backing storage is available.
- [x] Add Windows-only ABI, scalar payload, counted BSTR, contiguous-buffer, DISPPARAMS layout/order, unsupported-type, and cleanup tests.
- [x] Implement the Windows/amd64 IDispatch::Invoke vtable wrapper with DISPID, IID_NULL, LCID, flags, DISPPARAMS, result, EXCEPINFO, and puArgErr arguments.
- [x] Decode supported scalar/BSTR result VARIANTs and copy/clear EXCEPINFO, including deferred-fill callbacks and zero-based puArgErr reporting.
- [ ] Add native VT_BYREF storage cells, SAFEARRAY allocation, and COM interface AddRef/Release ownership.
- [ ] Integrate the native Invoke wrapper with the interpreter adapter, panic-safe scope cleanup, transactional ByRef writeback, and object-result wrappers.
- [ ] Run gofmt, Windows/amd64 tests, focused tests, full suite, race, and vet using a functioning Go 1.23 runner.
- Next: add native VT_BYREF pointer-cell storage and SAFEARRAY ownership, then connect the Windows adapter to the existing external dispatch contract.

## 2026-12-05 — Fixed UDT array element type retention
- [x] Preserve Enum element identity constraints after fixed-array UDT decoding.
- [x] Preserve nested UDT declaration identity constraints after fixed-array UDT decoding.
- [x] Verify matching element assignments remain accepted after decode.
- [ ] Run focused UDT tests, `go test ./...`, race, and vet on a functioning Go runner.

## 2026-12-05 — Multidimensional fixed Enum array identity

- [x] Add a two-dimensional fixed Enum array UDT round-trip regression with non-zero and negative lower bounds.
- [x] Verify both dimensions and their inclusive bounds survive binary decoding.
- [x] Verify post-decode assignment rejects a value tagged with a different Enum declaration and accepts the matching Enum.
- [ ] Run focused UDT tests, the complete Go suite, race, and vet on a functioning runner.

## 2026-12-05 — Layout-aware UDT LSet primitive

- [x] Add an explicit-layout UDT LSet primitive that serializes the source and interprets its bytes using the destination layout.
- [x] Preserve the destination UDT declaration identity while updating its fields.
- [x] Reject source/destination layouts with different storage sizes rather than guessing truncation, padding, or ABI behavior.
- [x] Add regression tests for cross-layout byte reinterpretation, destination identity preservation, size mismatch, and invalid source declaration.
- [ ] Wire LSet into source-level lexer/parser/AST/execution after defining full VBA size-mismatch and fixed-string behavior.
- [ ] Run focused tests and the full Go suite on a functioning runner.

## 2026-12-05 — Nested declaration preservation in LSet

- [x] Add an LSet regression where a four-byte source Long is reinterpreted as a nested two-Integer UDT field.
- [x] Verify parent and nested destination declaration identities survive the byte reinterpretation.
- [x] Verify nested destination fields receive the expected values.
- [ ] Integrate the LSet primitive into source-level statements and settle VBA behavior for differing record lengths and fixed-length strings.

## 2026-12-05 — Source-level UDT LSet integration

- [x] Add `ast.LSetStatement` with target, source expression, and source span.
- [x] Parse `LSet target = source`, including member-expression targets and sources.
- [x] Execute UDT LSet by resolving the destination l-value, looking up both explicit declaration layouts, reinterpreting source bytes, and assigning the updated destination value.
- [x] Add parser tests and an interpreter source-to-execution integration test for Long-to-two-Integer byte reinterpretation.
- [ ] Implement fixed-length String LSet left alignment and its UTF-16 code-unit rules.
- [ ] Confirm Microsoft VBA behavior for unequal UDT lengths and implement the correct compatibility behavior.
- [ ] Run focused tests, full Go suite, race, and vet on a functioning runner.

## 2026-12-05 — Fixed-length String LSet

- [x] Add a fixed-length String LSet runtime helper with UTF-16 code-unit width, right-space padding, and right-side truncation.
- [x] Route source-level `LSet` String operands through the fixed-length destination cell metadata.
- [x] Add runtime helper tests and a source-to-interpreter execution test.
- [ ] Verify exact VBA behavior for truncation at surrogate-pair boundaries and non-BMP text against Office.
- [ ] Add module-declaration integration tests for fixed-length String UDT fields and local variables.

## 2026-12-05 — Fixed-length String RSet

- [x] Add `RSetStatement` and parse `RSet target = source` for identifiers and member expressions.
- [x] Implement right-aligned fixed-width String assignment with left padding and rightmost-code-unit truncation.
- [x] Integrate RSet with the interpreter's fixed-length destination metadata.
- [x] Add Runtime, Parser, and source-to-execution tests.
- [ ] Verify truncation and surrogate-pair edge behavior against Microsoft VBA.
- [ ] Add declaration-driven tests for module variables, procedure locals, and fixed-length String UDT fields.

## 2026-12-05 — Declaration-driven fixed-length String assignment

- [x] Add a parser-to-module-registration regression for `Private destination As String * 5`.
- [x] Verify module registration carries the declared width into the runtime variable cell.
- [x] Execute both `LSet` and `RSet` against module variables without manually mutating private runtime metadata.
- [ ] Extend the same declaration-driven coverage to procedure locals, UDT fields, and fixed-length String arrays.

## 2026-12-05 — Local and UDT fixed-length String coverage

- [x] Verify `Dim destination As String * 5` installs fixed-width metadata through local declaration execution.
- [x] Execute both LSet and RSet against a locally declared fixed-length String.
- [x] Add a module-source UDT field declared as `Name As String * 5` and exercise `RSet record.Name = source`.
- [ ] Extend UDT field coverage to LSet, nested UDTs, and fixed-length String array fields.
- [ ] Verify these paths through an executable local Go test run or usable CI logs.


## 2026-12-05 — Fixed-string ByRef reference-shape coverage

- [x] Cover direct fixed-string ByRef mutation of a UDT field.
- [x] Cover direct fixed-string ByRef mutation of a UDT array element field.
- [x] Cover forwarded fixed-string ByRef mutation of a UDT array element field across two procedure frames.
- [ ] Add nested UDT-field and procedure-local fixed-string ByRef coverage.
- [ ] Run focused tests, `go test ./...`, race, and vet on a functioning Go 1.23 runner.


## 2026-12-05 — Nested UDT and local fixed-string ByRef

- [x] Add ByRef integration coverage for a fixed String field nested two UDT levels deep.
- [x] Add ByRef integration coverage for a procedure-local fixed-width String variable.
- [ ] Add forwarded ByRef coverage from a local fixed-width String through multiple procedure frames.
- [ ] Verify nested/local reference cases on a functioning Go 1.23 runner.
- [ ] Differentially verify fixed-width String argument compatibility and UTF-16 edge behavior against Microsoft VBA.


## 2026-12-05 — Forwarded local fixed-string ByRef

- [x] Cover a procedure-local fixed-width String passed ByRef through two procedure frames.
- [ ] Confirm focused test and full Go 1.23 suite on a functioning runner.
- [ ] Add mixed ByRef/ByVal parameter behavior tests and validate caller-storage isolation.


## 2026-12-05 — Fixed-string ByVal isolation

- [x] Add a fixed-width String ByVal test proving callee mutation does not write back to caller storage.
- [ ] Verify ByVal fixed-string local width and caller isolation on Go 1.23 CI.
- [ ] Expand mixed ByRef/ByVal calls with repeated references to the same caller variable.


## 2026-12-05 — Mixed parameter binding and call recovery

- [x] Cover the same fixed-width String passed to both ByRef and ByVal parameters in one call.
- [x] Verify ByRef write-back is retained while ByVal local mutation does not overwrite caller storage.
- [x] Add a rejected ByRef binding followed by a valid call, asserting procedure-frame restoration and recovery.
- [ ] Inspect Actions logs and obtain successful focused/full Go 1.23 test runs.
- [ ] Extend mixed parameter matrix to multiple ByRef aliases plus ByVal snapshot, including UDT/array references.


## 2026-12-06 — Mixed array alias forwarding

- [x] Test two ByRef array parameters aliasing one caller array alongside a ByVal snapshot.
- [x] Verify caller writes through both ByRef aliases and isolation of ByVal element mutation.
- [x] Repeat the mixed alias topology through an intermediate ByRef/ByVal forwarding procedure.
- [ ] Obtain actionable CI logs and successful focused/full Go 1.23 test runs.
- [ ] Extend mixed alias tests to UDT arrays and fixed-width String array elements.


## 2026-12-06 — Mixed typed UDT-array parameter identity

- [x] Add a typed UDT-array test with two ByRef aliases and one ByVal snapshot.
- [x] Exercise the parameter topology through an intermediate procedure frame.
- [ ] Obtain actionable CI output and a successful focused/full Go 1.23 run.
- [ ] Add equivalent coverage for fixed-width String array elements and nested UDT fields.


## 2026-12-06 — Fixed-width String array-element mixed binding

- [x] Add direct mixed ByRef-alias/ByVal-snapshot coverage for a fixed-width String array element.
- [x] Add multi-frame forwarding coverage for the same array-element identity.
- [ ] Obtain actionable CI output and successful focused/full Go 1.23 test results.
- [ ] Combine named/optional arguments with mixed ByRef/ByVal array-element binding.


## 2026-12-06 — Named/Optional mixed parameter coverage

- [x] Add named-argument binding with reversed named order for aliased fixed-string ByRef parameters.
- [x] Omit a trailing Optional ByVal parameter and mutate its callee-local default value.
- [ ] Verify parser acceptance and runtime behavior in Go 1.23 CI; inspect logs rather than inferring from a run status.
- [ ] Extend to Optional Variant/Missing semantics and failure recovery after invalid named binding.


## 2026-12-06 — Optional default scope correctness

- [x] Add successful default-expression test proving evaluation occurs in the declaring module, not caller shadow scope.
- [x] Add error-path test proving caller execution state is restored when default evaluation fails.
- [ ] Verify both tests in Go 1.23 CI and obtain actionable logs for existing workflow failures.
- [ ] Continue auditing argument binding transactional guarantees and nested module/class contexts.


## 2026-12-06 — Class Optional default scope integration

- [x] Extend real class-method invocation coverage for Optional defaults shadowed by same-named caller variables.
- [ ] Run focused class argument and Optional default tests under Go 1.23.
- [ ] Audit standard-module and class-module default binding call sites to ensure declaring scope is consistently selected.
- [ ] Obtain actionable CI logs for workflow failures before diagnosing runtime behavior.


## 2026-12-06 — Class Optional default member resolution

- [x] Add a class-level integration test where an omitted Optional default calls a Private helper on the declaring class instance.
- [x] Add a caller module with a same-named procedure returning a different value to detect caller-scope leakage.
- [ ] Verify the test on a functioning Go 1.23 runner.
- [ ] Continue reviewing Optional default expression legality against Microsoft VBA's constant-expression restrictions before treating arbitrary runtime expressions as a compatibility guarantee.
- [ ] Audit default binding for class methods, standard modules, Property Get, Property Let, and Property Set through shared semantics.


- [x] Route implicit Property Get member reads through the shared source-call planner/executor.
- [x] Add regression coverage for typed Optional defaults on implicit Property Get.

## 2026-12-06 — Argument binding transaction and Optional Variant semantics

- [ ] Add Optional Variant omission coverage that distinguishes an omitted argument (Missing) from an explicitly supplied Empty Variant.
- [ ] Verify IsMissing behavior only for Optional Variant parameters and reject assumptions that Missing is interchangeable with Empty or Nothing.
- [ ] Add named-argument failure recovery coverage: an unknown name, duplicate name, or positional argument after a named argument must fail without partially binding or mutating caller storage.
- [ ] Verify a failed call does not leak temporary ByRef aliases, alter caller variables, or leave the interpreter's current module/instance context changed.
- [ ] Exercise the same failure cases through standard-module calls and class instance methods.
- [ ] Run focused tests, the complete Go test suite, race tests, and vet on an available Go 1.23 runner; record actual output before marking verification complete.

### Acceptance boundaries

- Argument planning and validation must complete before any callee frame or caller-visible write is committed.
- Omitted Optional Variant must retain a distinguishable Missing state; explicitly passed Empty and Nothing must preserve their own Variant kinds.
- Named-argument normalization is case-insensitive, but duplicate detection must happen after normalization.
- Any failure during argument mapping/default evaluation must restore execution context and leave caller-owned values unchanged.
- ByRef parameters must alias the original l-value only after all argument mapping and type checks have succeeded.


## 2026-12-06 — Host transaction Commit failure cleanup

- [x] Add an end-to-end Host procedure regression for a returned Commit error combined with a Close error.
- [x] Assert Commit is attempted exactly once, Rollback is never called after Commit has been attempted, and Close is called exactly once.
- [x] Assert the primary Commit error and cleanup Close error both remain discoverable through errors.Is.
- [x] Assert failed Commit does not publish the staged Host value and interpreter module/reentrancy state is restored.
- [ ] Execute the focused regression and full Go 1.23 suite on an allocated runner; current Actions jobs have not provided executable step logs.

- [x] Add paired Commit-panic regression with outcome-unknown classification and cleanup assertions.


## 2026-12-06 — Internal Host transaction contract alignment

- [x] Align internal runtime coordinator documentation with the public adapter contract for partial Begin handles.
- [x] Explicitly define Commit errors as definitive no-publication failures unless they wrap ErrHostArgumentCommitOutcomeUnknown.
- [x] State that every Commit invocation is terminal: no automatic Rollback or retry after Commit returns an error or panics.
- [x] State that Close releases resources and must not alter the established transaction outcome.
- [ ] Run focused Host transaction tests and the full Go 1.23 suite on a functioning runner.

- [x] Add end-to-end coverage for adapter Commit errors wrapping ErrHostArgumentCommitOutcomeUnknown; preserve the sentinel and adapter cause without Rollback.


## 2026-12-06 — Validate every Host transaction coordinator descriptor

- [x] Validate the actual Identity() returned by every descriptor's coordinator, rather than trusting only the first descriptor plus later CoordinatorID strings.
- [x] Add a regression where the second ByRef descriptor claims the first coordinator ID while its coordinator reports a different identity; reject it before Begin.
- [ ] Execute focused and full Go tests on a functioning runner.


## 2026-12-06 — Coordinator identity callback contract

- [x] Document that Host transaction Coordinator.Identity() must be stable, non-empty, side-effect-free, and safe to call during preflight.
- [x] Add a regression proving a panic from a secondary coordinator's Identity() is converted into a preflight error attributed to that argument.
- [ ] Execute focused and full Go tests on a functioning runner.


## 2026-12-06 — Descriptor snapshot and alias handle semantics

- [x] Specify that transaction descriptors are sampled once per supplied ByRef argument during preflight; descriptor fields are captured as values while opaque handles remain adapter-owned and valid through Close.
- [x] Specify deterministic alias behavior: duplicate Location.Identity values collapse to one transaction location; the first supplied argument's opaque Handle is canonical and is used for Begin and every alias operation.
- [x] Add a regression using distinct opaque handle objects for two aliases; assert Begin receives one location and the same first handle is used for both argument indices.
- [ ] Execute focused and full Go tests on a functioning runner.


## 2026-12-06 — Descriptor value-snapshot regression

- [x] Add a regression proving that once a transaction descriptor has been sampled, later mutation of the provider's reusable descriptor storage does not change the invocation's captured CoordinatorID, domain, location identity, or opaque Handle.
- [ ] Run focused and full Go tests on a functioning runner; current GitHub Actions runner allocation failures do not establish code-test results.


## 2026-12-06 — Host ByRef alias shape validation

- [x] Add invocation preflight validation for aliased Host ByRef arguments that share one non-empty storage identity.
- [x] Reject a scalar parameter and an array parameter that expose the same Host storage identity; the interpreter uses distinct scalar/array call-frame cells, so accepting both views would make mutation/write-back ambiguous.
- [x] Preserve scalar/scalar and array/array alias cases for their existing per-parameter type and array-metadata validation.
- [x] Add table-driven regression coverage for both collision orders and compatible same-shape aliases.
- [ ] Add invocation-level tests proving rejection happens before Host reads and lease acquisition; run focused/full Go tests on a functioning runner.


## 2026-12-06 — Scalar/array alias preflight integration regression

- [x] Add an invocation-level regression with two distinct Host wrappers exposing the same ByRef identity as a scalar and an array.
- [x] Assert the call is rejected with `ErrUnsupportedArgument` before scalar Read/Write, array metadata sampling, versioned array snapshot, or CAS write-back.
- [ ] Add explicit typed-scalar alias tests (Integer/Long, Enum/Long, object/interface) and confirm the declaration-key policy matches VBA compatibility requirements.
- [ ] Run focused and full Go tests on a functioning runner.


## 2026-12-06 — Scalar alias declaration compatibility

- [x] Add invocation-level coverage for two Host ByRef scalar parameters sharing one storage identity with matching Long declarations; assert one canonical Host read.
- [x] Add invocation-level rejection coverage for Integer/Long and Variant/Long aliases; assert rejection occurs before Host reads or writes.
- [ ] Extend declaration matrix to Enum, UDT, fixed-length String, and object/interface declarations before revisiting the compatibility policy.
- [x] Add an external adapter conformance test: when one member of a two-location transaction has a stale version, Commit publishes neither staged location.
- [ ] Execute focused interpreter and external conformance tests plus the full Go suite on a functioning runner.


## 2026-12-06 — Canonical scalar alias wrapper regression

- [x] Strengthen same-identity scalar alias coverage to use two distinct Host reference wrappers with the same identity.
- [x] Assert the first wrapper is the sole read/write representative and the second wrapper receives no callbacks.
- [x] Verify declaration-name casing does not make otherwise identical scalar alias declarations incompatible.
- [ ] Run focused interpreter tests and full Go suite on a functioning runner.


## 2026-12-06 — Multidimensional nested UDT field mixed argument passing

- [x] Add a source-to-interpreter regression for a nested UDT field reached through a two-dimensional fixed array with non-zero and negative lower bounds.
- [x] Pass the same nested field to two ByRef parameters and one ByVal parameter, then forward all three through an intermediate procedure frame.
- [x] Assert both ByRef aliases observe each other's writes while the ByVal snapshot remains isolated.
- [ ] Run the focused regression and full Go 1.23 suite on a functioning runner; do not infer test success from a queued or runner-allocation-failed workflow.


## 2026-12-06 — Host Enum alias declaration identity

- [x] Add a Host invocation regression where two distinct Enum declarations are bound to the same stable Host ByRef identity.
- [x] Assert the invocation rejects the incompatible alias declarations before either Host reference is read or written.
- [ ] Execute the focused and complete Go 1.23 test suites on a functioning runner; this test is committed but not yet verified.


## 2026-12-06 — Host fixed-length String alias declaration compatibility

- [x] Add invocation-level coverage for two distinct Host wrappers that share one stable ByRef identity but declare different fixed-length String widths.
- [x] Assert rejection happens before either Host Read or Write callback.
- [ ] Confirm `hostByRefParameterTypeKey` includes the fixed-length width expression; implement the missing width component if needed.
- [ ] Extend Host alias declaration coverage to UDT and object/interface declaration identities.
- [ ] Execute focused and full Go 1.23 tests on a functioning runner.


## 2026-12-06 — Host alias type-key semantic normalization

- [x] Replace fixed-length String AST-pointer comparison with evaluated fixed width in Host ByRef alias declaration keys.
- [x] Remove array-bound AST pointer identity from alias shape keys; retain rank in the key and rely on existing Host array metadata validation for concrete bounds.
- [x] Add positive matching-width fixed String alias coverage while retaining mismatch rejection coverage.
- [ ] Execute focused and full Go 1.23 suites on a functioning runner.

- [x] Add Host invocation coverage proving distinct UDT declaration identities cannot alias one Host ByRef location.

- Added `TestHostProcedureEquivalentArrayAliasesUseSemanticRank` (`73ef0135`): two independently parsed one-dimensional array parameter declarations with separate bound AST nodes but matching Host metadata must be accepted, with only the canonical first Host snapshot read.

- Added `TestHostProcedureUDTAliasesAcceptSameDeclarationIdentity` (`7d452e0c`): two ByRef parameters referring to the same module-local UDT declaration may share one Host storage identity, with the canonical wrapper sampled once. This complements the distinct-UDT rejection regression.

- Added `TestHostProcedureEnumAliasesAcceptMatchingDeclarationIdentity` (`c55df7e3`): two ByRef parameters resolving to the same module-local Enum declaration may alias one Host storage location; the canonical wrapper is read once. The distinct-Enum rejection test remains the negative counterpart.

- Added `TestHostProcedureClassAliasesRequireMatchingDeclarationIdentity` (`35640c53`): ByRef Host aliases declared with the same registered Class identity are accepted; aliases declared with different Class identities are rejected before Host reads or writes.

- Added `TestHostProcedureObjectAndConcreteClassAliasesAreRejectedBeforeRead` (`dd8db793`): an `As Object` view and a concrete Class declaration cannot alias one Host ByRef storage slot; the mismatch is rejected before either Host wrapper is read or written.

- Fixed Host ByRef type-key normalization for interface declarations: `declaredObjectIdentity` now resolves class-module identities even when the `TypeReference` is marked `IsObject`, and the Host type-key path performs that resolution for object declarations. Added `TestHostProcedureInterfaceAliasesRequireMatchingDeclarationIdentity` (`1c650b2b`): aliases of one interface declaration are accepted; two distinct interfaces implemented by the same object are rejected before Host reads/writes.

- Added `TestHostByRefInterfaceTypeKeyIsProjectQualified` (`bbe0f005`): identical interface names in separate VBA projects produce distinct Host ByRef declaration keys, while repeated declarations within the same project produce equal keys. This locks down project-boundary isolation for interface aliases.


## 2026-12-06 — TypeIdentity-scoped same-name external interface registration

- [x] Key pending external member-binding duplicate detection by canonical TypeIdentity when available, rather than only by normalized VBA type name.
- [x] Allow distinct same-named interface declarations from different Type Libraries to register in one atomic batch and in separate batches.
- [x] Preserve every identity-scoped member binding while keeping the legacy name-only index deterministic and first-wins.
- [x] Add regressions for same-batch and sequential registration, checking each identity resolves to its own library binding and the legacy fallback is not overwritten.
- [ ] Run focused interpreter tests, full Go 1.23 tests, race tests, and vet on a functioning runner; Actions Run 47590718662 failed in both jobs without step details or logs; verification remains blocked by unavailable runner diagnostics.


## 2026-12-06 — End-to-end identity-aware lookup regression

- [x] Extend same-name cross-library registration coverage to exercise the runtime member-resolution path (registeredExternalMember) using each host object's canonical TypeIdentity.
- [x] Assert that two hosts reporting the same VBA-visible interface name resolve Ping to their own Type Library binding after one atomic registration.
- [ ] Verify invocation dispatch and argument/return-value marshalling for the same dual-interface host, then run focused and full CI suites.


## 2026-12-06 — Identity-aware external dispatch execution regression

- [x] Extend same-name cross-library interface coverage beyond resolver selection into invokeRegisteredExternalMember.
- [x] Assert the host receives the selected Type Library name and that interface's own DISPID, and that the returned Variant comes from the selected library dispatch.
- [ ] Inspect the Go 1.23 CI failure. The run failed both jobs, but GitHub returned no step details and the job-log download endpoint returned BlobNotFound; determine whether the runner/workflow is failing before tests execute.


## 2026-12-06 — Qualified dispatch metadata assertions

- [x] Assert the identity-selected external invocation preserves canonical TypeIdentity, TypeName, MemberName, and InvokeKind in the outgoing DispatchRequest.
- [ ] Restore actionable CI diagnostics: the prior failed jobs had runner_id=0, empty steps, and no artifacts, indicating failure before normal runner execution; confirm this with a fresh run before attributing failures to source code.


## 2026-12-06 — Cross-library named ByRef invocation coverage

- [x] Register two same-named interfaces from distinct Type Libraries in one EvaluationContext and exercise both identity-selected hosts.
- [x] Invoke a two-parameter ByRef member with reversed named-argument source order; assert declaration-order slots, Named flags, canonical interface identity, per-library binding, aliased caller storage, and final writeback.
- [ ] Obtain a successful CI run or local Go 1.23 test output. Run `47591644036` again failed both jobs without runner steps/logs, so this test is not CI-verified.


## 2026-12-06 — Optional [out] invocation path

- [x] Exercise an omitted Optional [out] parameter through a real VBA external-member call and assert Missing is delivered without a ByRef reference.
- [x] Exercise the supplied Optional [out] parameter through the same call path and assert the host writes through the caller reference.
- [ ] Obtain successful Go 1.23 execution output; CI has repeatedly failed before job steps/logs become available.


## 2026-12-06 — Optional [in] default end-to-end coverage

- [x] Invoke an external member with an omitted Optional [in] parameter and verify the dispatch slot carries Missing plus the declared default value and optional/default metadata.
- [ ] Verify under Go 1.23 in CI or a local environment; workflow lookup had not returned a run at documentation time.


## 2026-12-06 — Optional argument holes and named binding

- [x] Add end-to-end coverage for an omitted first Optional parameter followed by a supplied second parameter, both positionally (`host.Combine(, 12)`) and by name (`host.Combine second:=12`).
- [ ] Verify parser, binder, and dispatch behavior under Go 1.23; no local test execution is available in this session.


## 2026-12-06 — External argument preflight matrix

- [x] Cover optional Variant holes followed by positional or named values in external dispatch.
- [x] Cover unknown names, duplicate names (case-insensitive), and positional-after-named rejection before evaluating side-effecting expressions or dispatching to the host.
- [ ] Verify with Go 1.23 locally or in a functioning CI runner.


## 2026-12-06 — GoSub procedure activation isolation

- [x] Add a source-to-interpreter regression proving that a child procedure's `Return` without its own `GoSub` raises runtime error 3 and cannot consume the caller's active GoSub return address.
- [x] Verify in the test assertions that caller `On Error Resume Next` continues inside the GoSub target, the caller's subsequent `Return` resumes after its GoSub, and `Err.Number` remains 3.
- [ ] Execute the focused regression and full Go 1.23 suite on an allocated runner; do not infer a pass from a workflow failure with missing steps/logs.
- [ ] Add the complementary nested caller/callee GoSub stack case and audit recovery inside nested control-flow blocks.

Devlog: `docs/DEVLOG_2026-12-06_GOSUB_PROCEDURE_SCOPE.md` (test commit `44fd170e`; devlog commit `8d12da58`).


## 2026-12-06 — Nested GoSub across procedure calls

- [x] Add the complementary normal-flow test: caller and callee each execute their own GoSub/Return pair; each Return must resume only its own activation.
- [x] Record the paired normal-flow and error-3 regressions in `docs/DEVLOG_2026-12-06_GOSUB_PROCEDURE_SCOPE.md`.
- [ ] Run both focused tests and the full Go 1.23 suite on an available runner. Current Actions failures expose no job steps/logs; treat execution as unverified.
- [ ] Continue with GoSub/Resume interaction and label-resolution edge cases after validating this batch.

Implementation/test commit: `6c1a09a8`; devlog commit: `4384ea71`.


## 2026-12-06 — GoSub and Resume Next interaction

- [x] Add regression coverage for a trappable error raised inside a GoSub target: Resume Next advances to the next statement, and Return still resumes after the original GoSub.
- [x] Assert that the error number remains observable after normal control flow reaches the completion label.
- [ ] Execute the GoSub scope and Resume Next focused tests, then the full Go 1.23 suite on an allocated runner. Latest workflow results remain infrastructure-unverified (job steps/logs absent).
- [ ] Next inspect Resume / Resume label interactions while a GoSub return address is pending, including handler re-entry and nested statement blocks.

Test commit: `cae2e509`; devlog commit: `5af721ce`.


## 2026-12-06 — Resume label with pending GoSub

- [x] Add a regression where an error handler uses `Resume Recovery` from an error inside a GoSub target; the recovery label's `Return` must consume the original GoSub continuation.
- [ ] Execute all GoSub/Resume regressions on a runner and inspect real job logs before marking compatibility verified.
- [ ] Follow with handler re-entry and nested-loop recovery while a GoSub continuation is pending.
- Test commit: `fc0df093`; devlog commit: `e34942b1`.


## Handler re-entry while a GoSub continuation is pending

- Added `TestHandlerReentryInsideGoSubPreservesReturnAddress` in commit `2b2187df`.
- The GoSub target raises two independent errors. Each error enters the same procedure-level handler, which uses `Resume Next`.
- The regression asserts both continuation segments execute, the handler is entered twice, and the eventual `Return` resumes after the original GoSub.
- This is test coverage only; no successful CI execution has yet verified it.


## GoSub recovery nested inside For

- Added `TestResumeNextInsideGoSubNestedInForPreservesBothContinuations` in commit `7dcb8b37`.
- The test places a GoSub/Return pair inside a two-iteration For body. Each GoSub target raises a trappable error; the procedure-level handler uses Resume Next.
- Assertions require the resumed GoSub target to finish, Return to continue the same loop iteration, and the For loop to advance normally. Handler and worker counts must both equal two.
- This is a high-value interaction regression. It has not been executed successfully in CI; inspect the runner logs before treating it as verified.


## GoSub recovery nested inside For Each

- Added `TestResumeNextInsideGoSubNestedInForEachPreservesEnumerator` in commit `af7f03d0`.
- The test places a GoSub target in a For Each loop over a three-element Variant array. Each target raises a trappable error; the handler uses Resume Next.
- Assertions require all three enumerated items to be processed exactly once, each GoSub target to resume and return to the same iteration, and the final sum to equal 10.
- This covers the enumerator continuation in addition to the GoSub return address. It remains unverified until a successful CI run executes it.


## Do While body-local GoSub coverage and continuation review

- Added `TestGoSubInsideDoWhileUsesBodyLocalReturnAddress` in commit `a705f717`. It exercises three Do While iterations, with GoSub/Return labels scoped to the loop body, and checks that each Return resumes the correct iteration.
- Reviewed `EvaluationContext.Execute` and the loop executors in `internal/interpreter/context.go`. Each Execute invocation currently owns a local GoSub return-address stack, while Resume recovery can re-execute nested statement tails in a new Execute invocation. This makes the interaction between a pending GoSub Return and a fault-handler round trip a separate lifecycle problem; the existing tests should not be treated as proof that this case is correct.
- No runtime change was made in this pass: moving the stack to shared context state without preserving label-frame identity and return continuations could cause cross-procedure or cross-block Return leakage. The next implementation step is to model GoSub frames with an owning execution frame and a resumable return continuation, then test nested loop and handler re-entry cases.
- CI for the preceding For Each test commit reported failure, but the GitHub Jobs endpoint returned no steps or logs. The actual failing stage remains unknown; do not mark the regression matrix as passing.


## GoSub return-frame loss across nested Resume recovery (confirmed by control-flow inspection)

- A concrete gap is now identified in the current design: `Execute` owns `goSubReturnStack` as a local `[]int`. When a nested loop-body `Execute` returns `resumeContinuationError`, that local stack is not included in the error payload.
- The loop recovery closure later replays the saved statement tail through a fresh `Execute(continuation)`. A `Return` in that replay therefore has no matching GoSub return address, even though it belongs to a GoSub started by the suspended body frame.
- This is stronger than a general lifecycle concern: the For Each regression added in commit `af7f03d0` exercises precisely this sequence (fault in GoSub target, Resume Next, then worker tail and Return). It must be executed before being considered valid; the current Actions endpoint still provides no step logs.
- Do not paper over this by making the integer stack global. Its entries are PCs relative to a particular statement slice and label table, so sharing it across Execute calls would create invalid return targets and possible cross-block leakage.
- Required design: represent a GoSub return as an owning execution-frame continuation (the remaining statement stream plus label/loop context needed to resume), and carry that frame through `resumeContinuationError` and loop continuation replay. Add nested GoSub and repeated-handler tests before migrating the execution loop.
- No runtime implementation change in this pass; the next code change should address this return-frame model as a cohesive refactor, not an unsafe local patch.


## GoSub return-frame preservation implementation

- Runtime change committed as `c7b02ee4` in `internal/interpreter/context.go`.
- Replaced the local integer-only GoSub return stack entries with `goSubReturnFrame`, which retains the owning statement stream, a snapshot of its label namespace, and the return PC. A Return restores that exact stream and label map, so the PC is not interpreted against a replayed continuation slice.
- Extended `resumeContinuationError` and `resumeExecutionState` to carry suspended GoSub frames. Resume Next/Resume Label restore them, and loop continuation replay passes them into the next Execute invocation through a one-shot pending-frame handoff.
- The existing For Each + GoSub + Resume Next regression is the primary scenario for this change. This is an initial implementation and has not been locally compiled or tested in this environment.
- GitHub Actions run `47614302435` reports Failure for both Test (Go 1.23) and Windows native Automation (Go 1.23), but the Jobs API returned no steps or log URLs. The cause is unknown; do not claim the change passes CI.
- Follow-up review must verify pending-frame cleanup on all early exits, nested loop continuation composition, procedure activation isolation, and repeated Resume/handler re-entry. In particular, ensure the one-shot pending frame handoff cannot be consumed by an unrelated nested Execute.


## Nested GoSub frame regression coverage

- Added `TestResumeNextInsideNestedGoSubFramesInForEach` in `internal/interpreter/gosub_procedure_scope_test.go`.
- The scenario nests two GoSub calls inside a For Each body, raises a trappable error in the innermost target, resumes with Resume Next, and checks that both Return statements restore their respective continuation points without restarting enumeration.
- Commit: `e510d8ef`.
- GitHub Actions run `47614458707` reports Failure for both Go 1.23 jobs; the Jobs API again exposes neither step details nor logs. The test has not been independently executed here.
- The remaining implementation risk is the temporary context-level `pendingGoSubFrames` handoff used while replaying loop continuations. Review whether it can be consumed by an unexpected nested Execute before the intended continuation starts; a future refactor should make the handoff explicit in the continuation invocation rather than ambient context state.


## 2026-12-07 — ByRef 代理在后续实参副作用后的值刷新

- [x] 新增数组元素 ByRef 回归：后续实参修改同一元素后，被调用过程必须读取当前值。
- [x] 新增 UDT 标量字段 ByRef 回归：后续实参修改同一字段后，被调用过程必须读取当前值。
- [ ] 在可用 CI Runner 上执行新增用例、已有 ByRef 刷新回归、全量测试、Race Detector 与 Vet；记录真实日志。
- [ ] 根据执行结果决定是否扩展嵌套 UDT 标量字段和混合 ByVal/ByRef 场景；不得无证据扩大 Host/外部属性代理的重读范围。

实现与测试提交：`a83fde62`；开发记录：`6cfa117d`。


## 2026-12-07 — 嵌套 UDT 标量字段 ByRef 刷新

- [x] 新增多层 UDT 字段代理刷新顺序测试，覆盖 `source.Payload.Value` 在后续 ByVal 实参副作用后的当前值读取与写回。
- [ ] 在可用 Runner 上执行本轮及上一轮刷新顺序测试和既有 ByRef 回归。
- [ ] 执行全量测试、Race Detector、Vet；根据结果再决定是否修改运行时或增加混合参数覆盖。

测试提交：`8e9ea1f7`；开发记录：`8008af7b04`。


## 2026-12-07 — ByRef 深层 UDT 跨中间父字段替换

- [x] 新增 `byref_nested_udt_parent_replacement_test.go`：后续实参整体替换 `source.Payload` 后，验证此前绑定的 `source.Payload.Value` ByRef 代理是否沿根存储路径读写。
- [ ] 在真实 Go Runner 上执行本轮和既有嵌套 UDT / ByRef / 混合 ByVal-ByRef 回归。
- [ ] 用 Microsoft VBA / Office 自动化核对中间 UDT 整体替换时的 ByRef 语义，避免将当前代理设计假设当作兼容规范。

测试提交：`8c1dab3304e13cc0fed3b4055f3b8e6d685a3e4d`；开发记录：`22814a4682e15bd24c76ab7835cb2ff805dab617`。


- [x] 扩展父字段替换回归：同一个深层 l-value 同时绑定两个 ByRef 参数；替换中间 UDT 后依次经两个别名写入，验证共享存储最终为 14。测试更新提交：`b3a56538c194b5d5838ab58615cedc55658074d8`。


## 2026-12-07 — 三层过程转发中的嵌套 UDT 重复 ByRef 别名

- [x] 新增 `byref_three_level_nested_udt_alias_forwarding_test.go`：同一 `source.Payload.Value` 以两个 ByRef 参数进入第一层，连续转发至第三层，分别经两个别名写入，调用方字段预期为 11。
- [ ] 在实际 Go Runner 上执行该测试及已有三层转发、重复别名、递归错误展开测试。
- [ ] 若验证失败，再根据代理身份和写回链路定位运行时缺陷；验证前不做推测性改动。

测试提交：`2235be7180c732f31f3b27b2410e834e572c3334`；开发记录提交：`6ed547be620f1cb00bfa064377d0f8235223ea76`。


## 2026-12-07 — ByRef 借用激活帧与 LValue 快照生命周期

- [x] 新增 `TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots`：验证 ByRef 借用激活帧关闭不会提前释放调用方拥有的索引 LValue 快照。
- [x] 覆盖两个快照的逆序释放、单个 Release 失败保留，以及重复 Close 只重试失败项。
- [ ] 在真实 Go Runner 上执行生命周期测试和相关 ByRef/索引属性/递归展开回归。
- [ ] 运行全量 go test、race、vet。

测试提交：`faa182625c7d03e6be74ac81f1ec75a594ca96b3`；开发记录提交：`2c1229708834843051eb390b3270be2f01046b53`。


## 2026-12-07 — ByRef LValue 快照注册入口覆盖

- [x] 强化 `TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots`，改为经由生产入口 `retainLValueVariantSnapshots` 注册快照，不再手工向 `lvalueCleanup` 注入。
- [x] 修正快照生命周期注释：所有权属于解析 LValue 时的当前 Environment；借用该 LValue 的 callee 不负责释放。
- [ ] 在真实 Go Runner 上执行环境清理、ByRef、indexed property 和递归错误展开测试集。

提交：测试 `7c0fcd01645537ba89eaa386a8cb647a2a039e4e`；注释 `233fc21624476305dcda9e5424e072adab47829c`；开发记录 `02a3b83d20b4021fd41f49dbc285bf12e458effb`。


## 2026-12-07 — Indexed Property ByRef 帧异常展开集成覆盖

- [x] 新增对象型索引参数的 indexed Property Get/Let + ByRef 调用集成测试，覆盖被调过程写入后 panic、调用方帧展开、索引快照释放及根环境源引用保留。
- [ ] 在 Go Runner 上执行新测试及相关 panic/ByRef/Environment 清理回归集。
- [ ] 增加带瞬时 Release 失败的同场景重试验证。

提交：测试 `9999e9302826c5b74cdfcfb45b76241793fb38fd`；开发记录 `a643373da5f3352a2697aa0c7931bba460ed1635`。


## 2026-12-07 — Indexed Property ByRef Panic Release 重试

- [x] 扩展 indexed Property ByRef caller-frame panic 集成测试，注入一次瞬时对象引用 Release 失败。
- [x] 验证首次 Context.Close 重试失败引用、第二次 Close 完成清理，并核对成功释放引用不重复 Release。
- [ ] 在真实 Go Runner 上执行该测试及 ByRef / Host ownership / panic cleanup 回归集。
- [ ] 将 fake 引用身份细分为源引用、索引快照与调用临时引用，确保失败归属可精确断言。

提交：测试 `bdd89056041bca2c38e5c9da373a675f10d1d36e`；开发记录 `9f283181f5dd6b85ec42b347ec76abc4d03a40d9`。


## 2026-12-07 — Indexed ByRef Release 失败引用身份

- [x] 为 indexed ByRef panic 测试 fake 增加 Clone 引用 ID。
- [x] 将瞬时 Release 故障绑定到 Panic 边界记录的最后一个已取得引用，并断言失败 ID 与目标 ID 一致。
- [ ] 审核 Clone 顺序的稳定性；若不稳定，使用专用测试 seam 标记持久索引快照。
- [ ] 在真实 Go Runner 执行 focused test 及解释器回归集。

提交：`f8b44da9420cc48029ac8142766bad99cd9ec748`；开发记录：`d02ad6f570868e6b77e34c5faeab799a4125593e`。


## 2026-12-07 continuation — dependency ordering across active-use close

- Added `internal/runtime/automation_resources_dependency_lease_test.go`.
- Covered `OwnAfter` registration while `Close` is waiting for an active use lease; the accepted prerequisite and dependent must both enter the same close pass and cleanup must respect the declared edge.
- Added a three-level dependency chain regression. When the root prerequisite fails, an independent resource is still cleaned while both transitive dependents remain pending; a later retry releases the root, middle, and leaf in order.
- Added a 128-iteration race between dependency registration and final lease release. Registration must be wholly accepted into the close snapshot or rejected without executing/retaining the dependent cleanup.
- Commit: `f3f59506`.
- Validation is still pending. The GitHub Actions runner allocation issue has not provided a Go test execution result; do not claim compilation, ordinary tests, or race tests passed.


## 2026-12-07 continuation — enforce dependencies on direct resource Close

- Updated `AutomationResource.Close` to check every declared prerequisite before starting its cleanup callback. This closes a bypass where callers could release a dependent resource directly and evade the Scope's topological cleanup scheduler.
- A prerequisite that is still cleaning up or whose cleanup failed remains pending; dependent cleanup is not invoked until the prerequisite reports successful completion.
- Added `internal/runtime/automation_resources_direct_close_test.go` for direct-close ordering, retry after prerequisite failure, and a concurrent prerequisite-cleanup boundary.
- Commits: `24aac335` (runtime guard), `3747a21e` (regression tests).
- Validation remains unverified until a Go runner executes the test suite. GitHub Actions jobs previously failed before runner assignment.


## 2026-12-07 continuation — scope retry while a prerequisite is independently releasing

- Added a concurrency regression test for an independently invoked prerequisite `AutomationResource.Close` that is blocked inside its native cleanup callback while `AutomationResourceScope.Close` begins.
- The test asserts the scope reports both cleanup-in-progress and dependency-pending, does not invoke or mark the dependent resource complete, and releases the dependent exactly once after a subsequent scope Close retry.
- Commit: `1f3fee00`.
- Test execution is still pending a functioning GitHub Actions runner; do not interpret commit creation as test success.


## 2026-12-07 continuation — deduplicate aliased owned Automation wrappers

- Fixed an ownership edge case where the same pointer-backed `AutomationOwnedObjectReference` appeared in multiple SAFEARRAY/VARIANT leaves and could receive multiple Release calls despite representing one wrapper-owned reference.
- Added pointer identity tracking to `CloseOwnedAutomationValue` and `automationValueCleanupScope`. Repeated aliases to the same concrete pointer wrapper are now discharged once; distinct wrappers remain independently owned. VT_BYREF remains borrowed and is not traversed for release.
- Added direct-close and `AutomationOwnedValue` regression tests for repeated aliases, including mixed VT_UNKNOWN/VT_DISPATCH leaves.
- Commits: `e10255ef` (direct close), `70424bf0` (owner cleanup), `ec193942` (tests).
- Validation has not yet run locally; GitHub Actions runner status must be checked before claiming test success.


## 2026-12-07 continuation — preserve aliases while cloning owned Automation values

- Updated `CloneOwnedAutomationValue` to memoize pointer-backed owned wrapper identities during one clone operation. Repeated references to the same source wrapper now point to one cloned wrapper, invoke Clone once, and create one rollback cleanup obligation.
- This makes snapshot semantics consistent with the alias-aware cleanup introduced in the preceding commits: a shared wrapper remains shared in the snapshot and is released once.
- Added `TestCloneOwnedAutomationValuePreservesRepeatedWrapperAliases`, covering mixed VT_UNKNOWN/VT_DISPATCH aliases, clone count, source independence, and single-release cleanup.
- Commits: `4e6e8c43` (implementation), `687485df` (regression test).
- GitHub Actions validation is pending; runner allocation has recently failed before test steps started.


## 2026-12-07 continuation — retain invalid clone cleanup failures

- Hardened the clone-contract violation path: if `CloneAutomationObjectReference` returns an object that does not implement `AutomationOwnedObjectReference`, but that object also exposes `Close() error` and its immediate cleanup fails, the failed cleanup callback is now retained in an `AutomationCloneError` cleanup scope.
- Callers can discover the retryable cleanup through `errors.As` and invoke `RetryCleanup`, matching the existing rollback-failure contract for valid owned wrappers.
- Added `TestCloneOwnedAutomationValueRetainsInvalidCloneCleanupForRetry`, checking first cleanup attempt, retry success, and idempotent subsequent retry.
- Commits: `13d50fb7` (implementation), `68053dc1` (regression test).
- CI runner allocation remains unavailable in recent runs; tests are not yet verified by Actions.


## 2026-12-07 continuation — aggregate nested clone rollback scopes

- Fixed a second-order cleanup-loss case: an invalid nested clone could retain its own failed Close, while an earlier successfully cloned leaf could also fail during the enclosing array's rollback. Previously the outer AutomationCloneError.RetryCleanup retried only the outer leaf and left the nested cleanup scope reachable only through the wrapped cause.
- The outer clone operation now detects a nested AutomationCloneError with pending cleanup and adopts its retry callback into the enclosing cleanup scope. Registration preserves reverse acquisition/rollback order: the nested failure is retried before earlier acquired leaves.
- Added TestCloneOwnedAutomationValueAggregatesNestedAndOuterRollbackFailures, asserting both independent failures survive, one top-level retry cleans both, and another retry is idempotent.
- Commits: 289b75f6 (implementation), 282fd787 (regression test).
- GitHub Actions execution remains unverified where runners fail allocation before any job steps begin.


## 2026-12-07 continuation — concurrent clone cleanup retry observation

- Hardened AutomationCloneError.RetryCleanup against concurrent callers. AutomationResourceScope.Close deliberately returns immediately when a close pass is already active; that is appropriate for re-entrant cleanup but could make a second RetryCleanup caller interpret an in-progress pass as a completed successful release.
- RetryCleanup now observes the scope's immutable close-attempt result through WaitForClose after requesting closure. Concurrent external callers therefore wait for the active attempt and receive its actual cleanup error instead of a false nil result.
- Added TestAutomationCloneErrorConcurrentRetryWaitsForActiveCleanup, using a blocked cleanup callback and asserting both callers observe the same failed attempt only after it finishes.
- Commits: 2b4c7d4e (implementation), 2d57651f (regression test).
- Actions runner allocation remains the limiting factor; no test execution has been confirmed.


## 2026-12-07 continuation — cleanup ownership transfer chain

- Added TestAutomationResourceTransferChainKeepsSingleCleanupOwner. It transfers one cleanup obligation source → middle → destination, repeats a transfer to the current owner, closes both former owners, and verifies that neither former scope releases the resource.
- The test then closes the destination twice and verifies exactly one cleanup invocation. This locks down the invariant that TransferTo moves one obligation rather than copying or duplicating it.
- Combined with the previous concurrent RetryCleanup regression, this covers two distinct lifecycle boundaries: observation of an in-flight retry and uniqueness of cleanup ownership across sequential scope transfers.
- Commit: ad4d5f63.


---

## 2026-12-07 — Incremental WAL append validation

- [ ] Replace per-append full-history copy and replay validation with validation against the current per-operation state index.
- [ ] Add append-level regression coverage proving an invalid transition is rejected without changing the journal sequence or current-state projection, and that a later valid transition still succeeds.
- [ ] Verify the implementation with gofmt, focused WAL tests, full `go test ./...`, `go test -race ./...`, and `go vet ./...` on an allocated runner.
- [ ] Confirm that snapshot loading and WAL replay reconstruct the same index used by the append fast path; retain full-history validation at recovery/checkpoint boundaries.

Acceptance: a successful append performs transition validation in O(1) expected map lookup time (excluding record validation and serialization), while full-history integrity validation remains in snapshot/replay paths. Rejected appends must not write a frame, advance the sequence, mutate the current-state projection, or poison the WAL.


## 2026-12-07 follow-up — cache WAL replay across unchanged generations

- [ ] Cache the loaded WAL/snapshot generation so repeated reads and appends do not replay an unchanged journal.
- [ ] Invalidate the cache when another in-process WAL instance appends, checkpoints, or replaces the snapshot; preserve the documented process-local writer boundary.
- [ ] Add cross-instance regression coverage for append, checkpoint, reopen, and recovery after cache invalidation.
- [ ] Run focused and full Go 1.23 Linux/Windows validation, including race and vet, on an allocated runner.

Acceptance: a cache hit performs no snapshot reload or WAL frame replay; any observed journal/snapshot generation change forces a complete validated refresh before state is used. The cache must never allow a stale sequence, operation state, or current-record projection to authorize an append.


## 2026-12-07 continuation — compact-baseline parity and append benchmarks

- [ ] Add parity coverage proving compact-baseline tail validation accepts/rejects the same candidate transitions as full-history replay across supported transaction state paths.
- [ ] Add WAL append benchmarks with pre-existing histories of 100, 1,000, and 10,000 records to measure history-size sensitivity after indexed validation and generation caching.
- [ ] Run focused baseline/WAL tests and benchmarks, full Go 1.23 test suite, race detector, and vet on an allocated Linux and Windows runner.

Acceptance: parity tests cover Prepared → CommitDecided → Committed and Prepared → Unknown → Aborted, and compare both validators for every structurally valid candidate state at each prefix. Benchmarks must report history size and avoid including seed-history construction in the timed region.


## 2026-12-07 continuation — snapshot publication durability and v2 API contract

- [ ] Sync the containing directory after atomic WAL snapshot rename on Unix before Checkpoint may truncate the WAL.
- [ ] Keep a documented platform fallback where portable Go APIs cannot provide directory fsync; add a native Windows durability implementation before claiming equivalent directory-entry guarantees.
- [ ] Add fault-injection coverage for snapshot publication/directory-sync failure proving the original WAL remains available and retry/reopen is safe.
- [ ] Implement Snapshot v2 behind an explicit compact-checkpoint API; preserve the existing full-history semantics of `Checkpoint()` and `Entries()` unless callers explicitly opt into compaction.
- [ ] Expose compact baseline and retained tail clearly; after compaction, never let `Entries()` return a partial history as though it were complete.
- [ ] Complete v1/v2 recovery, digest overlap, crash-window, rollback, and Linux/Windows validation before enabling any WAL truncation based on compact v2 state.

Acceptance: directory metadata is durably synced on Unix before destructive WAL truncation. Compact checkpointing is opt-in and API-compatible by construction; recovery accepts only a verified snapshot/WAL overlap or a fully truncated WAL, and never discards history based only on an unverified high-watermark.


## 2026-12-07 continuation — Snapshot v2 pre-truncation overlap verification

- [ ] Verify the complete pre-truncation WAL prefix against the v2 snapshot's previous and final digest boundaries.
- [ ] Reject truncated/suffix-only overlap, changed record content at an unchanged sequence, and invalid transaction transitions during overlap verification.
- [ ] Integrate overlap verification into Open/replay before accepting a v2 snapshot with a non-empty WAL.
- [ ] Add v2 baseline + tail recovery and explicit compact-history API behavior without changing v1 `Entries()` semantics.
- [ ] Exercise crash windows around snapshot publication, directory sync, WAL truncation, and WAL sync on Linux and Windows.

Acceptance: a v2 snapshot plus a non-empty pre-truncation WAL is accepted only after the entire sequence-one-to-high-watermark overlap is validated and both digest boundaries match. A truncated overlap is never treated as safe evidence for discarding WAL history.


## 2026-12-07 continuation — repeatable compact baseline advancement

- [ ] Extend an existing compact baseline with a validated contiguous tail and retain deterministic latest-record ordering.
- [ ] Build the next Snapshot v2 payload using the prior baseline digest boundary without requiring full historical entries.
- [ ] Verify incremental re-compaction produces the same baseline and digest as a full-history rebuild.
- [ ] Wire compact snapshot version dispatch into Open/replay and preserve v1 complete-history behavior.
- [ ] Add an explicit compact-history API boundary and prevent `Entries()` from returning partial history after compaction.

Acceptance: repeated compaction can advance baseline state and digest using only the prior compact baseline plus validated WAL tail; no discarded history is reconstructed or falsely represented as complete.


## 2026-12-07 continuation — Snapshot v2 lifecycle integration

- [x] Add prior compact baseline to Snapshot v2 metadata so repeated pre-truncation WAL tails can be transition-validated.
- [x] Dispatch v1/v2 snapshot loading while preserving v1 complete-history behavior.
- [x] Replay v2 from empty WAL, full sequence-one overlap, previous-baseline overlap, or a post-baseline tail.
- [x] Add explicit `CompactCheckpoint()` and keep `Checkpoint()` history-preserving.
- [x] Make `Entries()` return a dedicated history-unavailable sentinel after compaction; retain `CurrentRecords()` and append behavior.
- [x] Add first/repeated compact checkpoint, reopen, and repeated-checkpoint pre-truncation crash-window tests.
- [ ] Exercise the complete crash/fault matrix (publish failure, directory-sync failure, partial truncate, WAL-sync failure) on Linux and Windows.
- [ ] Obtain actual Go test execution on supported CI runners; runner allocation failures do not count as test passes.

Acceptance: v1 snapshots and `Entries()` semantics remain unchanged before compaction; v2 state is compact and appendable; no v1 checkpoint can misrepresent a compact tail as full history; pre-truncation overlap is verified before it is accepted.


## 2026-12-07 continuation — partial WAL truncation and fault injection

- [x] Recover a shorter valid sequence-one prefix left by an interrupted first compact truncation.
- [x] Recover a shorter valid previous-baseline tail left by an interrupted repeated compact truncation.
- [x] Inject snapshot publication failure and verify the old WAL/history remain intact.
- [x] Inject partial WAL truncation failure and verify recovery from the already-published compact snapshot.
- [x] Inject WAL Sync failure after truncation and verify recovery from the compact snapshot.
- [ ] Run all new cases on actual Linux and Windows runners before enabling destructive compaction for normal callers.

Safety boundary: only a contiguous, structurally valid prefix at a recognized old-WAL start boundary may be discarded in this crash window. Full overlap remains digest-verified; malformed complete frames and invalid boundaries remain errors.


## 2026-12-07 continuation — multi-instance WAL compaction

- [x] Validate surviving sequence-one partial-overlap events as a legal history before accepting truncation recovery.
- [x] Verify a stale open WAL instance refreshes Snapshot v2 before appending after another instance compacts.
- [x] Verify concurrent compact checkpoints across two open handles serialize and preserve the current-state projection.
- [ ] Execute the expanded compact-recovery suite on Linux and Windows before enabling destructive compaction for normal callers.


## 2026-12-07 continuation — canonical WAL path identity

- [x] Canonicalize existing WAL symlinks before selecting the process-local path lock.
- [x] Resolve parent-directory symlinks for not-yet-created WAL files.
- [x] Use the resolved WAL path for adapter-level registry read/modify/write locking.
- [x] Add low-level and adapter tests for real-path versus symlink-path lock identity.
- [ ] Execute symlink alias and WAL compaction suites on Linux and Windows; retain the destructive compact-checkpoint gate until successful execution.


## 2026-12-07 continuation — validate semantic content of partial initial overlap

- [x] Validate every complete frame in a sequence-one partial overlap before discarding it as a compact-truncate residue.
- [x] Add regression coverage for checksum-valid but transition-invalid partial history.
- [ ] Execute the compact recovery regression and full WAL suite on supported Linux and Windows runners.


## 2026-12-07 continuation — rejected transaction cleanup single-owner handoff

- [ ] Execute the root-package single-owner transfer regression and real EvaluationContext multi-Close retry integration test on supported Go 1.23 CI runners.
- [ ] Trace every production call site that can receive `HostArgumentTransactionRejectedCleanupError`; determine whether it is interpreter-owned or caller-owned before adding automatic EvaluationContext adoption.
- [ ] If a production interpreter-owned call path exists, transfer cleanup to its active EvaluationContext at the narrowest lifecycle boundary and test normal return, VBA error propagation, panic unwind, and failed transfer.
- [ ] Preserve the current public contract for callers outside an EvaluationContext; never silently discard cleanup ownership when no context is available.

Acceptance: a rejected transaction handle has exactly one cleanup owner at every point; failed cleanup survives context teardown retries; ownership transfer cannot duplicate callbacks; caller-owned APIs remain explicit where no interpreter lifecycle exists.


## 2026-12-07 continuation — interpreter-owned Host transaction Close cleanup

- [x] Pass the owning EvaluationContext into the production Host ByRef transaction Begin path.
- [x] Retain failed or panicking transaction Close handles after normal invocation teardown and retry them during Context.Close without repeating Commit or Rollback.
- [x] Retain partially initialized Begin handles when their initial Close fails; do not Rollback a transaction that never successfully began.
- [x] Add regression tests for repeated Close failures, Close panic recovery, and partial Begin cleanup retry.
- [ ] Execute the new interpreter transaction lifecycle tests and full Go 1.23 suite on supported Linux and Windows CI runners.

Acceptance: every interpreter-owned transaction handle whose Close does not succeed remains reachable through its EvaluationContext until a later Close succeeds; terminal Commit/Rollback semantics are never replayed by cleanup retry.


## 2026-12-07 continuation — durable Commit Outcome Unknown resolution boundary

- [x] Validate every recovery result against the exact requested OperationID and canonical fingerprint.
- [x] Enforce durable resolution invariants: Prepared has no commit decision; CommitDecided/Committed preserve the decision bit; Aborted requires authoritative evidence and no commit decision; Unknown preserves the monotonic decision bit.
- [x] Contain recovery adapter panics and avoid entering adapter code when the request context is already canceled.
- [ ] Run recovery validation, idempotent Begin, registry/WAL, and full Go 1.23 suites on supported Linux and Windows runners; inspect real step logs before marking verified.

Acceptance: no adapter-supplied resolution is exposed as authoritative until its identity and state invariants are validated; recovery never re-executes VBA or blindly repeats Commit.


## 2026-12-07 continuation — recoverable invocation identity bridge

- [x] Add a public Session/EvaluationContext invocation API that requires a caller-supplied stable OperationID without changing legacy invocation behavior.
- [x] Add an optional Host adapter BeginOperation capability and reject explicit recoverable invocation when the underlying adapter lacks it.
- [x] Bind coordinator, domain, normalized procedure identity, canonical Host location identities, and caller-supplied deterministic metadata into a SHA-256 fingerprint.
- [x] Expose the matching public fingerprint helper so callers can reconstruct a recovery request after process restart.
- [x] Specify duplicate operation semantics: fingerprint mismatch is rejected; already-reserved operations must be resolved rather than executed again.
- [x] Add interpreter and public Session integration tests for operation propagation, fingerprint stability, and metadata isolation.
- [ ] Run the new tests and full Go 1.23 Linux/Windows suites; verify formatting and inspect actual CI step logs.

Acceptance: the explicit recoverable invocation path never generates an OperationID, never silently falls back to ordinary Begin, and gives the adapter enough stable identity to enforce one execution owner per logical operation. Callers persist/reuse the ID and supply canonical metadata for semantic inputs.


## 2026-12-07 continuation — nested For counter advancement recovery

- [x] Add a typed inner-Integer regression for Resume Next after an implicit Next-counter overflow inside a nested For loop.
- [x] Assert the completed inner body is not replayed, the inner loop terminates, the enclosing loop advances, and post-loop execution completes.
- [ ] Run the focused interpreter test, full Go 1.23 Linux suite, race detector, vet, and Windows Automation tests on runners that execute actual steps.


## 2026-12-07 continuation — For Each early-exit resource lifecycle

- [x] Verify direct Exit For stops enumeration, closes the enumerator exactly once, and continues after the loop.
- [x] Verify nested For Each / For Exit For preserves the outer enumerator and completes all outer iterations.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows validation on runners that execute actual steps.


## 2026-12-07 continuation — mixed For Each / Do control flow

- [x] Verify Exit For crosses an inner Do and targets the enclosing For Each.
- [x] Verify the abandoned Do tail is skipped, no further enumerator item is fetched, and the enumerator is closed exactly once.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows validation on runners that execute actual steps.


## 2026-12-07 continuation — Exit For cleanup failure

- [x] Cover a failing Host enumerator Close triggered by Exit For.
- [x] Verify Resume Next skips the cleanup error without replaying the loop body or fetching another item.
- [x] Verify the failed Close obligation survives in context teardown and is retried exactly once.
- [ ] Run focused interpreter tests and full Go 1.23 Linux/Windows validation on runners that execute actual steps.


## 2026-12-07 continuation — cleanup queue transfer during teardown

- [x] Detach cleanup batches before invoking callbacks to avoid slice reuse corruption.
- [x] Preserve Host lease, For Each enumerator, and rejected transaction obligations registered while teardown callbacks execute.
- [x] Keep the context sealed and retryable when a new cleanup obligation appears during Close.
- [ ] Run focused lifecycle tests, full Go test suite, race detector, vet, and Windows Automation validation on runners that execute actual steps.


## 2026-12-07 continuation — all teardown retry queues

- [x] Apply detached-batch processing to pending clone rollback, temporary Variant, procedure frame, and l-value cleanup queues.
- [x] Include all seven retry queues in the final "new obligations remain" guard.
- [ ] Add focused callback-reentrancy tests for retained Variant/frame cleanup where a Host Release callback can register another obligation.
- [ ] Run interpreter lifecycle tests, full Go tests, race detector, vet, and Windows Automation validation on runners with executed steps.


## 2026-12-07 continuation — shared cleanup primitive

- [x] Centralize detached-batch draining for all seven retryable cleanup queues.
- [x] Preserve resource-specific release ordering and error context at each queue boundary.
- [x] Add a focused test for continue-on-error, joined errors, and failed-entry retention.
- [ ] Compile and run focused lifecycle tests, then full Go tests, race detector, vet, and Windows Automation.
- [ ] After validation, evaluate whether queue metadata/labels can be unified without erasing distinct ownership and dependency semantics.

- [x] Preserve FIFO ordering when a cleanup callback registers new obligations while older detached entries fail; add regression coverage.
- [ ] Diagnose and restore actionable CI logs, then run focused lifecycle tests and the full Go 1.23 matrix.

- [x] Isolate cleanup panics per entry so one faulty resource cannot prevent later entries from being released.
- [x] Retain panicking entries for a later Close retry and cover continue-on-panic behavior.
- [ ] Diagnose CI failure and obtain actionable Go 1.23 test logs.

- [x] Add an integration regression for FIFO ordering across actual EvaluationContext.Close retries, including callback-time registration plus a failed older lease.
- [ ] Add equivalent integration coverage for retained Variant/LValue/Frame/Clone resources where test fixtures can inject deterministic partial failures.


## 2026-12-07 continuation — Automation snapshot rollback registered after Close

- [x] Centralize late cleanup-scope registration for AutomationOwnedValue snapshot and conversion rollback paths.
- [x] Automatically drain newly retained cleanup when the owner is already closed and no cleanup pass is active.
- [x] Add a deterministic regression for nested clone failure plus rollback Release failure racing a deferred owner Close.
- [ ] Run the focused runtime regression, full Go 1.23 suite, race detector, vet, and Windows native Automation tests on runners that execute actual steps.


## 2026-12-07 continuation — Interpreter teardown callback reentrancy (Variant and Frame)

- [x] Add an EvaluationContext.Close integration regression where a Variant Release callback registers another pending Variant cleanup obligation.
- [x] Add an EvaluationContext.Close integration regression where a retained procedure-frame Release callback registers another pending frame.
- [ ] Execute the focused Interpreter tests, full Go 1.23 suite, race detector, vet, and Windows native Automation validation on runners that actually allocate and execute steps.

Acceptance: cleanup registered into an already-drained queue during teardown is not processed against a stale detached batch or silently discarded; the first Close remains sealed/retryable and a subsequent Close discharges the late obligation exactly once.


## 2026-12-07 continuation — Environment.Close reentrant Release guard

- [x] Add an explicit Environment closing state before invoking host object Release callbacks.
- [x] Reject recursive Close on the same Environment with ErrEnvironmentClosing while the outer teardown owns the resource walk.
- [x] Add a regression where an owned host object's Close callback re-enters its Environment.Close; assert one Release, a deterministic sentinel error, and idempotent later Close.
- [ ] Execute focused interpreter tests, full Go 1.23 suite, race detector, vet, and Windows native Automation validation on runners that actually execute steps.


## 2026-12-07 continuation — Class reference lease concurrent Close

- [x] Serialize each class-instance reference lease's Close attempt with an explicit in-progress state, without holding the lease mutex while executing Class_Terminate or field cleanup.
- [x] Return a stable ErrClassInstanceReleaseInProgress sentinel to concurrent or reentrant Close callers.
- [x] Preserve retry semantics after a failed dispose attempt and idempotence after successful release.
- [x] Add a deterministic blocking-Release regression proving a second concurrent Close cannot enter disposal or release the same owned object twice.
- [ ] Execute focused Interpreter tests, full Go 1.23 suite, race detector, vet, and Windows native Automation validation on runners that actually execute steps.

Acceptance: one lease can have at most one active release/dispose attempt; a concurrent caller gets a discoverable sentinel; the reference decrement is committed at most once; failed disposal remains retryable.


## 2026-12-07 continuation — Cross-path class instance disposal serialization

- [x] Protect the instance-wide disposal-in-progress state with the reference mutex shared by all leases and explicit ReleaseObject calls.
- [x] Reject overlapping disposal with ErrClassInstanceDisposalInProgress instead of returning success while another cleanup pass is still active.
- [x] Reject new object-reference leases once instance disposal has started.
- [x] Extend the blocking-release regression to enter disposal through a second path while a lease-triggered teardown is suspended.
- [ ] Execute focused Interpreter tests, full Go 1.23 suite, race detector, vet, and Windows native Automation validation on runners that actually execute steps.

Acceptance: every disposal entry point observes one instance-wide teardown guard; overlapping callers cannot mistake an in-flight cleanup for completed disposal or permanently close a retryable lease.


## 2026-12-07 continuation — Concurrent class event subscription lifecycle

- [x] Protect class event listener registration, removal, and dispatch snapshots with a dedicated read/write mutex.
- [x] Make each host unsubscribe closure safe for concurrent and repeated invocation.
- [x] Snapshot handlers in registration order while releasing the listener lock before executing user callbacks.
- [x] Close the event source to new subscriptions before detaching listeners during instance teardown.
- [ ] Execute focused Interpreter tests, full Go 1.23 suite, race detector, vet, and Windows native Automation validation on runners that actually execute steps.

Acceptance: concurrent subscription changes cannot race with listener snapshots; callbacks execute without holding the listener lock; teardown rejects late subscriptions and does not mutate a nil listener map.


## 2026-12-07 continuation — Disposal-state synchronization closure

- [x] Route disposed-state reads through the instance reference mutex, including event callbacks and RaiseEvent dispatch checks.
- [x] Protect the standalone finishDispose guard with the same synchronization domain used by dispose.
- [ ] Run the concurrent event and class disposal tests under the race detector once CI runners are available.


## 2026-12-07 continuation — WithEvents binding and teardown serialization

- [x] Serialize WithEvents field replacement against teardown using a dedicated lifecycle mutex.
- [x] Protect generation checks and subscription-map transitions with the event-state mutex.
- [x] Close the event source and invalidate all WithEvents generations atomically with detaching subscription handles.
- [x] Invoke unsubscribe callbacks outside the event-state mutex and after the relationship snapshot has been detached.
- [x] Add regression tests for repeated detach, generation invalidation, and concurrent generation checks versus teardown.
- [ ] Execute focused Interpreter tests and race detector on an available CI runner.


## 2026-12-07 continuation — Active WithEvents callback leases

- [x] Atomically admit callbacks only while their event source and generation remain active.
- [x] Track active WithEvents callbacks across handler execution and Automation ByRef write-back.
- [x] Close callback admission during teardown and defer field/environment cleanup while admitted callbacks remain active.
- [x] Return a retryable disposal error rather than releasing state still in use by a callback.
- [x] Add regression tests for disposal retry after callback completion and rejection after detach.
- [ ] Run focused Interpreter tests and race detector on an available CI runner.


## 2026-12-07 continuation — Unified class cleanup guard

- [x] Split guarded cleanup execution from the public/internal cleanup entry point.
- [x] Make construction-failure cleanup acquire the same disposal guard as explicit ReleaseObject.
- [x] Reject overlapping cleanup attempts with ErrClassInstanceDisposalInProgress instead of running cleanup concurrently.
- [x] Add a regression test for cleanup attempted while another disposal owner holds the guard.
- [ ] Execute focused tests and race detector on a functioning CI runner.


## 2026-12-07 continuation — Reentrant and panic-safe pending clone cleanup

- [x] Detach Environment and variable pending-clone cleanup batches before calling Host Release callbacks.
- [x] Preserve FIFO retry priority for older failures ahead of obligations registered reentrantly during cleanup.
- [x] Convert interpreter-side pending cleanup panics into retained cleanup errors so teardown can continue.
- [x] Restore the runtime pending cleanup handle and clear its in-progress state before propagating a Host Release panic.
- [x] Add regressions for reentrant Environment.Close registration and retry after a panic.
- [ ] Run focused interpreter/runtime tests, the full Go 1.23 suite, race detector, vet, and Windows Automation tests on functioning runners.

Acceptance: no cleanup obligation registered during a release callback is overwritten or dropped; a panic cannot permanently poison a pending cleanup handle; successful releases are not repeated, and failed/unattempted entries remain retryable in deterministic order.


## 2026-12-07 continuation — Preserve reentrant variable and l-value cleanup

- [x] Detach variable pending-object cleanup batches before Host Release callbacks.
- [x] Preserve reentrant object cleanup registrations and prioritize older failed entries.
- [x] Detach Environment l-value cleanup batches and retain registrations created during callbacks.
- [x] Route Environment variable and variable-pending object releases through the panic-safe close boundary.
- [x] Add a regression for reentrant registration during variable object cleanup.
- [ ] Diagnose CI run 13068; the job records show failure but the GitHub log artifacts are unavailable (BlobNotFound).
- [ ] Execute focused interpreter/runtime tests, full Go 1.23 tests, race, vet, and Windows Automation tests on a runner with accessible logs.

Acceptance: every cleanup queue uses detached batches when invoking Host code; callbacks cannot overwrite newly registered obligations; failed and unattempted references remain retryable in deterministic order.


## 2026-12-07 continuation — Nested Variant cleanup panic recovery

- [x] Restore detached `objectReferenceCleanupState` pending batches when nested Host Release panics.
- [x] Clear the `draining` guard before propagating the panic so future cleanup attempts are not permanently rejected.
- [x] Preserve reentrant registrations behind the older detached batch and rely on per-leaf idempotent close state for safe retry.
- [x] Add a regression for nested Variant cleanup panic, retry, and idempotent completion.
- [ ] Confirm CI execution and run focused runtime/interpreter tests, race detector, vet, and Windows Automation tests.

Lifecycle acceptance now includes panic recovery at both the transaction-level pending handle and the composite Variant cleanup-state queue.


## 2026-12-07 continuation — UDT reference order determinism

- [x] Acquire owned object references nested in UDT fields in stable ascending field-name order.
- [x] Match deterministic descending-name teardown to the exact reverse acquisition order.
- [x] Extend the UDT cleanup-order regression to assert acquisition as well as release order.
- [ ] Recover CI logs for run 13078; both Linux and Windows jobs report failure but expose no step/log details.
- [ ] Run focused runtime tests, full Go 1.23 suite, race detector, vet, and Windows Automation on a functioning runner.

The UDT ownership invariant is now deterministic across map iteration, teardown, and partial-clone rollback.


## 2026-12-07 continuation — Nested UDT panic retry coverage

- [x] Add a nested UDT Release-panic regression covering retained field ownership and retry behavior.
- [x] Assert successful sibling releases are not repeated and completed cleanup remains idempotent.
- [ ] Obtain CI execution for commit `62501b82` and investigate prior run 13078 failures when logs become available.
- [ ] Extend equivalent panic/retry coverage to nested Array elements and array defaults.


## 2026-12-07 continuation — Array cleanup panic coverage

- [x] Cover panic/retry for allocated Array elements, including reverse-index cleanup ordering and no double release.
- [x] Cover panic/retry for an unallocated Array's owned element default.
- [ ] Diagnose CI run 13086; both Go 1.23 and Windows Automation jobs failed without accessible job logs.
- [ ] Add mixed nested Array/UDT panic and retry coverage, including nested container boundaries.
- [ ] Execute focused tests, complete Go 1.23 suite, race detector, vet, and Windows native Automation on a runner with accessible logs.


## 2026-12-07 continuation — Mixed nested cleanup

- [x] Add mixed Outer UDT → Array → Inner UDT → Object panic/retry regression.
- [x] Assert deterministic reverse cleanup across nested container boundaries and idempotent repeated close.
- [ ] Obtain CI execution for commit `5e1fde9f`; the commit query returned no workflow run.
- [ ] Diagnose the recurring Go/Windows workflow failures using uploaded diagnostic artifacts or a workflow run with accessible job logs.
- [ ] Extend mixed nesting to multiple array entries and failures in different nested branches; execute focused tests, full suite, race detector, vet, and Windows Automation.


## 2026-12-07 continuation — Transaction rollback under partial acquisition

- [x] Cover multiple acquired references followed by a retain failure that returns a partial lease.
- [x] Inject a Release panic during rollback and verify rollback continues to release earlier acquisitions.
- [x] Verify only the failed lease is retained by `PendingObjectReferenceCleanup` and can be retried idempotently.
- [ ] Obtain CI execution for commit `515e3b25`; verify Go tests, race detector, vet, and Windows Automation.
- [ ] Add coverage for AddRef/Retain panic (not just returned retain error) after earlier successful acquisitions, and ensure original panic plus rollback cleanup errors remain inspectable.
- [ ] Audit transaction rollback ordering for nested arrays/UDTs and ownership-lease implementations.


## 2026-12-07 continuation — Retain panic rollback

- [x] Cover a panic thrown directly by `RetainObjectReference` after an earlier successful acquisition.
- [x] Inject a second panic while rollback releases the earlier acquisition.
- [x] Assert the original Retain panic and `PendingObjectReferenceCleanup` remain discoverable from the propagated panic error.
- [ ] Obtain CI execution for commits `515e3b25` and `afbcd37a`; verify Go tests, race detector, vet, and Windows Automation.
- [ ] Continue auditing panic boundaries for nested transaction rollback and leases that return both a non-nil lease and an error.


## 2026-12-08 continuation — Nested Array/UDT transaction rollback

- [x] Add a nested outer-UDT → Array → inner-UDT acquisition regression with a partial lease-plus-error followed by a later retain panic.
- [x] Assert global reverse-acquisition rollback order across container boundaries, retention of both failed cleanup obligations, retry order, and idempotent completion.
- [ ] Audit all ownership-lease implementations and additional multi-array branches for equivalent rollback ordering; run focused tests, full suite, race detector, vet, and Windows Automation on a runner that executes actual steps.

Acceptance: rollback order is the exact reverse of successful/partial lease acquisition, independent of nested Array/UDT boundaries; a later panic remains inspectable and no acquired lease is lost or released twice.


## 2026-12-08 continuation — Multiple Array branches rollback

- [x] Add an outer UDT containing multiple Array elements, each holding a nested UDT with independently acquired object-reference leases.
- [x] Inject a retain panic in a later Array branch after earlier branches acquired leases; assert the subsequent Array element is not visited.
- [x] Assert global reverse-acquisition rollback order across outer UDT and Array elements, retained cleanup obligations, original panic discoverability, retry order, and idempotence.
- [x] Add a multi-level nested Array → Array → UDT regression combining a partial lease-plus-error with a later Retain panic; assert reverse-order rollback, pending cleanup retry, and idempotence.
- [x] Add a sibling-branch regression combining ordinary Release errors, a Release panic, and a later Retain panic; assert all rollback callbacks run in reverse acquisition order and remain retryable.
- [ ] Execute focused tests, full suite, race detector, vet, and Windows Automation on a functioning runner.

Acceptance: resource rollback is globally LIFO across all visited nested branches; later branches are not evaluated after a panic; every acquired lease remains represented by either successful cleanup or a retryable pending obligation.


## 2026-12-08 continuation — Automation clone panic rollback

- [x] Convert provider panics during `CloneAutomationObjectReference` into clone errors without bypassing the acquired-reference rollback path.
- [x] Preserve error-valued panic identity and retain failed rollback Release operations in `AutomationCloneError.Cleanup` for retry.
- [x] Cover a panic in a later nested Array element after an earlier successful clone, including failed rollback Release and idempotent retry.
- [x] Cover Begin-time snapshot pin balancing when the nested native clone panics.
- [ ] Run focused Automation value/owned-reference tests, full Go suite, race detector, vet, and Windows Automation on a functioning runner.

Acceptance: a panic from a provider must not bypass rollback of references already acquired by the traversal or leave a Begin-time snapshot pin active; original error-valued panic cause remains discoverable.


## 2026-12-08 continuation — Rollback Release panic containment

- [x] Route immediate rollback `Close` calls for acquired Automation references through the resource cleanup panic boundary.
- [x] Route malformed partial-clone cleanup through the same panic boundary so one provider panic cannot bypass the enclosing clone rollback.
- [x] Add a regression where a later clone panics and an earlier reference's rollback Release also panics; assert both panic causes remain inspectable and the Release is retryable.
- [ ] Run focused Automation clone tests, full Go suite, race detector, vet, and Windows native Automation on a functioning runner.

Acceptance: a Release panic during rollback is represented as a cleanup error, does not escape or interrupt rollback of remaining references, and remains retryable without losing the original clone failure.


## 2026-12-08 continuation — Invalid clone Release panic and multiple rollback obligations

- [x] Route invalid cloned-object `Close` through the common cleanup panic boundary and retain the cleanup obligation when Release panics.
- [x] Cover an invalid clone result whose first Release panics, followed by successful retry and idempotent completion.
- [x] Cover two independently acquired references whose rollback Release callbacks both panic; verify every callback is attempted in reverse acquisition order and both obligations retry independently.
- [ ] Run focused clone tests, full Go suite, race detector, vet, and Windows native Automation on functioning runners.

Acceptance: no provider-supplied Release callback in the clone traversal's invalid-result and rollback paths may escape the panic boundary; all failed obligations remain independently retryable.


## 2026-12-08 continuation — Multi-cell Begin clone panic rollback

- [x] Cover a later cell snapshot Clone panic after an earlier cell snapshot has succeeded.
- [x] Assert earlier snapshot cleanup, original source-cell ownership preservation, deterministic ordering, and no leaked snapshot pin.
- [ ] Execute focused Automation value/owned-reference tests, full Go suite, race detector, vet, and Windows Automation on a functioning runner.


## 2026-12-08 continuation — Begin snapshot Release panic retry

- [x] Inject a later-cell Snapshot Clone panic after an earlier cell snapshot has been acquired.
- [x] Make rollback Release of the earlier snapshot panic; assert both the original Clone panic and cleanup panic remain discoverable.
- [x] Verify the failed snapshot owner is retained by its source cell and successfully released by RetryCleanup, without releasing either source cell's original value prematurely.
- [ ] Execute focused tests, full Go suite, race detector, vet, and Windows Automation on a runner that executes actual steps.


## 2026-12-08 continuation — Multiple Begin snapshot Release panics

- [x] Add a three-cell Begin regression where A and B snapshots are acquired and C's later Clone panics.
- [x] Inject independent Release panics for both earlier snapshots and verify rollback attempts B then A.
- [x] Verify each failed snapshot owner is retained by its own source cell, can be retried independently, and does not consume the original source values.
- [ ] Run gofmt, focused Begin/owned-reference tests, full Go suite, race detector, vet, and Windows Automation on actual runners.


## 2026-12-08 continuation — Cell.Close during active cleanup retry

- [x] Add a deterministic barrier-based race regression where RetryCleanup is blocked in the newest pending owner's Release callback while Cell.Close runs concurrently.
- [x] Verify Close does not block behind the external callback and the already-active retry drains the source owner registered by Close before returning.
- [x] Assert reverse acquisition Release order, final RetryCleanupStatus completion, and idempotent Close without duplicate Release callbacks.
- [ ] Run focused owned-reference tests, full Go 1.23 suite, race detector, vet, and Windows native Automation on a functioning runner.


---

## 2026-12-08 continuation — Native Invoke panic lease safety

- [x] Inject a panic from the native `IDispatch::Invoke` syscall seam after the call scope has acquired its lease and registered temporary resources.
- [x] Assert the deferred lease release runs during panic unwinding and leaves `ActiveUses == 0`.
- [x] Close the same scope after recovery and assert all temporary Invoke resources are released and `CleanupComplete == true`.
- [ ] Run the Windows/amd64 focused Invoke tests, full Windows Automation suite, Go tests, race detector, and vet on an allocated runner.


## 2026-12-08 continuation — Invoke panic cleanup exact-once assertion

- [x] Strengthen the native Invoke panic regression to count native result VARIANT clearing.
- [x] Assert the pending result VARIANT is cleared exactly once after panic unwinding and scope close.
- [x] Assert a repeated scope Close does not invoke native VARIANT cleanup again.
- [ ] Run Windows/amd64 focused Invoke tests and the full Go/Windows Automation suites on an allocated runner.


## 2026-12-08 continuation — Complete Automation exception mapping

- [x] Extend the portable Automation exception payload with Invoke HRESULT, EXCEPINFO WCode/SCODE, and raw `puArgErr` index metadata.
- [x] Add an inspectable AutomationExceptionError wrapper that preserves the original payload and unwraps to HostError/HRESULTError for existing VBA error mapping.
- [x] Apply COM precedence: SCODE when present; otherwise EXCEPINFO WCode/legacy Code; otherwise classify the Invoke HRESULT.
- [x] Preserve raw `rgvarg` argument indices without incorrectly presenting them as formal VBA parameter positions.
- [x] Add portable tests for HRESULT preservation, metadata propagation, error-number precedence, and wrapped argument-index inspection.
- [ ] Run portable runtime tests and Windows/amd64 Invoke tests on an allocated runner.


## 2026-12-08 continuation — Two-phase ByRef caller publication

- [x] Stage and convert every unique ByRef result cell before invoking any caller-storage Write callback.
- [x] Keep the reference set open when internal result preparation fails, allowing a clean retry without publishing or compensating caller values.
- [x] Preserve reverse-order compensation for failures that occur after external publication has begun.
- [x] Add regression coverage proving a later cell-read failure causes zero caller writes and that restoring the cell permits a successful retry.
- [ ] Run the portable runtime suite, race detector, and Windows/amd64 Automation tests on an allocated runner.


- [x] Release already-converted object snapshots in reverse order if a later ByRef preparation step fails.


## 2026-12-08 continuation — Optimistic caller ByRef revision guard

- [x] Add an optional revision capability for host-backed dispatch references.
- [x] Capture the caller-storage revision when binding a ByRef argument.
- [x] Reject writeback when a host reports that caller storage changed during Invoke, before any caller write callback runs.
- [x] Add a regression test proving an intervening host-side update is preserved and produces no writeback.
- [ ] Add host-level serialization or compare-and-write support where race-free publication is required; revision preflight alone cannot make multiple external locations atomically commit.
- [ ] Run portable and Windows Automation tests on an allocated CI runner.


## 2026-12-08 continuation — Atomic ByRef value/revision snapshot

- [x] Add an optional Host Adapter capability that returns a caller value and its revision in one atomic snapshot operation.
- [x] Prefer the atomic snapshot capability during dispatch binding; retain the separate Read plus Version fallback for existing adapters.
- [x] Add regression coverage proving the binder captures the initial value and revision with one snapshot callback.
- [ ] Run portable runtime tests and Windows Automation tests on an allocated runner.


## 2026-12-08 continuation — VBA Set object-variable assignment

- [x] Add a dedicated object-variable assignment operation that accepts only Object/Nothing sources and Object/Nothing targets.
- [x] Retain the incoming object before publishing the replacement, including self-assignment.
- [x] Release the previous owned reference after publication; preserve failed Release obligations for retry without rolling back the new assignment.
- [x] Add tests for replacement cleanup retry, self-assignment reference ordering, and rejection of scalar assignment without mutation.
- [ ] Run focused and full portable tests, race detector, and Windows Automation tests on an allocated runner.


## 2026-12-08 continuation — Typed object-variable assignment

- [x] Validate Set sources against a declared VBA class name or implemented interface before changing ownership.
- [x] Permit Nothing for every typed object variable and preserve case-insensitive class-name matching.
- [x] Isolate host-provided type/interface callbacks from panics and report type mismatch without acquiring references.
- [x] Add regression tests for matching classes, implemented interfaces, Nothing, incompatible objects, and callback panic.
- [ ] Run Linux formatting/tests/race/vet and Windows Automation tests through GitHub Actions.


## 2026-12-08 continuation — StageBatch clone rollback panic payload assertions

- [x] Preserve the original cleanup panic payload in the StageBatch clone rollback regression and assert it through both `errors.Is` and `AutomationResourceCleanupPanicError.Value`.
- [x] Assert lifecycle status before and after retry so cleanup completion is distinguished from transaction terminality.
- [ ] Run the focused regression, full Go suite, race detector, vet, and Windows Automation tests on an allocated runner.

Acceptance: the test proves typed panic-payload preservation, retryability, and lifecycle semantics without treating an open transaction as terminal.


## 2026-12-08 continuation — independent StageBatch cleanup panics

- [x] Add a StageBatch regression where nested clone rollback and candidate-owner cleanup independently panic during the same failed batch.
- [x] Assert both original panic causes and the shared cleanup-panic classification remain discoverable.
- [x] Assert both callbacks are attempted, retry independently in deterministic order, and complete without duplicate successful cleanup.
- [ ] Execute the focused regression, full Go suite, race detector, vet, and Windows Automation on runners that actually start.

Acceptance: one cleanup panic must not prevent another independent cleanup obligation from being attempted or retained for retry.

## 2026-12-08 continuation — independent resource-scope cleanup panics

- [x] Add regression for two independent resource cleanup callbacks panicking in one Scope.Close pass.
- [x] Assert both panic causes and the shared panic classification survive errors.Join aggregation.
- [x] Assert reverse-registration cleanup order, both pending resources, and deterministic retry of both obligations.
- [ ] Execute the focused test, full Go suite, race detector, vet, and Windows Automation suite on allocated runners.

Acceptance: independent cleanup failures are aggregated without short-circuiting later cleanup, and every failed obligation remains retryable.

## 2026-12-08 continuation — multi-level dependency graph

- [x] Add a three-level prerequisite chain (root → middle → leaf) with an independent resource.
- [x] Verify a root cleanup failure blocks all descendants without blocking independent cleanup.
- [x] Verify retry releases the root first, then middle and leaf in dependency order.
- [ ] Run focused, full, race, vet, and Windows Automation validation on an allocated CI runner.

## 2026-12-08 continuation — property setter argument validation

- [x] Reject property-value slots that are also marked named, ByRef, ParamArray, or variadic.
- [x] Reject property-value slots that collide with reserved LCID or retval metadata.
- [x] Add table-driven regression coverage for every malformed slot shape.
- [ ] Run focused dispatch tests, full Go suite, race detector, vet, and Windows Automation tests on allocated runners.

## 2026-12-08 continuation — optional Missing argument contract

- [x] Require the DispatchArgument.Missing flag to agree with the Variant Missing sentinel.
- [x] Reject Missing for required parameters.
- [x] Reject Missing sentinels for Property Put / Property PutRef assigned values.
- [x] Preserve correctly represented optional Missing arguments and positional holes.
- [ ] Validate the focused dispatch test suite and full platform matrix on allocated CI runners.

## 2026-12-08 continuation — reserved dispatch metadata slots

- [x] Reject a slot marked as both LCID and retval.
- [x] Reject duplicate LCID and duplicate retval metadata slots.
- [x] Reject named, ByRef, reference-bearing, ParamArray, or variadic metadata slots.
- [x] Preserve one valid LCID slot and one valid retval slot as non-marshaled metadata.
- [ ] Run focused dispatch tests, full Go suite, race detector, vet, and Windows Automation suite on allocated CI runners.

## 2026-12-08 continuation — ByRef base VARTYPE preflight

- [x] Centralize Automation ByRef base-VARTYPE validation in one runtime helper.
- [x] Validate each actual ByRef argument's base VARTYPE before lifecycle, identity, or storage callbacks.
- [x] Keep unused base-type entries for ByVal arguments semantically irrelevant.
- [x] Add regression coverage for pre-callback rejection of nested VT_BYREF and unsupported typed-array base types.
- [ ] Run focused dispatch tests, full Go suite, race detector, vet, and Windows Automation suite on allocated CI runners.

## 2026-12-08 continuation — native ByRef descriptor preflight

- [x] Validate the native ByRef descriptor shape before reading caller storage.
- [x] Reject missing VT_BYREF, payload-bearing descriptors, unsupported typed-array base types, and unsupported native base types before invoking reference callbacks.
- [x] Share the same preflight validation between initialized and uninitialized native ByRef allocation paths.
- [x] Add Windows regression coverage asserting invalid descriptors perform zero caller reads.
- [ ] Run Windows amd64 native Automation tests and the cross-platform Go suite on allocated CI runners.

## 2026-12-08 continuation — DECIMAL ByRef output initialization

- [x] Clear the complete 16-byte native DECIMAL structure when initializing a pure [out] ByRef argument.
- [x] Keep the eight-byte zeroing path for scalar cells only.
- [x] Add Windows regression coverage that seeds all DECIMAL bytes with nonzero data and verifies all 16 bytes are reset.
- [ ] Execute Windows amd64 native Automation tests and the cross-platform Go suite on allocated CI runners.

## 2026-12-08 continuation — allocated Array default cleanup retry

- [x] Cover an allocated Array whose declared element default and stored elements each hold distinct leases for the same Host object identity.
- [x] Inject a first-attempt Release panic specifically at the default lease, after all element leases have been released.
- [x] Verify retry re-attempts only the failed default lease, never double-releases successful element leases, and remains idempotent.
- [ ] Run the focused runtime test, full Go suite, race detector, vet, and Windows native Automation suite on an allocated runner.

Acceptance: ownership is tracked per Array storage position rather than deduplicated by Host identity; a failed default cleanup remains retryable without repeating successful element cleanup.


## 2026-12-08 continuation — partial retain failure during composite clone

- [x] Exercise an owner returning a non-nil object-reference lease together with a retain error.
- [x] Verify the partial lease is included in reverse-order transaction rollback.
- [x] Verify a Release error does not short-circuit cleanup of earlier successful acquisitions.
- [x] Verify the failed rollback obligation is returned as `PendingObjectReferenceCleanup`.
- [x] Verify retry releases only the failed lease and a subsequent retry is idempotent.
- [ ] Run the focused regression, full Go suite, race detector, vet, and Windows Automation suite on allocated runners.

Acceptance: a partially successful AddRef/retain callback cannot leak its returned lease, and rollback remains complete and retryable even when Release itself fails.

## 2026-12-08 continuation — nested Array/UDT clone rollback

- [x] Exercise an Array containing a typed UDT with multiple object-reference fields.
- [x] Verify deterministic field acquisition order despite Go map iteration randomization.
- [x] Inject a partial retain failure and a Release failure during rollback.
- [x] Verify pending cleanup retries only the failed field lease and does not repeat successful field cleanup.
- [ ] Run the focused regression, full Go suite, race detector, vet, and Windows Automation suite on allocated runners.

Acceptance: clone rollback order is deterministic across composite Array/UDT boundaries, and partial acquisition plus failed release remains recoverable.

## 2026-12-08 continuation — UDT field replacement lifecycle

- [x] Verify SetField retains the replacement before publishing it.
- [x] Verify a failed Release of the replaced field does not roll back the committed assignment.
- [x] Verify the old lease remains pending and is retried during UDT close.
- [x] Verify the replacement lease is released exactly once after pending cleanup is drained.
- [ ] Execute focused and full Go tests, race detector, vet, and Windows native Automation checks on CI runners.

Acceptance: UDT field replacement preserves assignment atomicity while retaining recoverable cleanup obligations for the displaced value.

## 2026-12-08 continuation — Array element replacement lifecycle

- [x] Verify SetArrayAt retains the replacement before publishing it.
- [x] Verify a failed Release of the displaced element does not undo the committed element assignment.
- [x] Verify the displaced lease remains pending and is retried during Array close.
- [x] Verify the replacement lease is released exactly once.
- [ ] Execute focused and full Go tests, race detector, vet, and Windows native Automation checks on CI runners.

Acceptance: Array element assignment and UDT field assignment follow the same commit-first, retryable-cleanup ownership contract.

## 2026-12-08 continuation — multiple cleanup failures

- [x] Inject independent Release errors from multiple Array elements in one close pass.
- [x] Verify teardown continues and aggregates all independent causes.
- [x] Verify retry visits only failed elements and does not repeat successful sibling releases.
- [x] Verify a subsequent close is idempotent after successful retry.
- [ ] Execute focused and full Go tests, race detector, vet, and Windows native Automation checks on CI runners.

Acceptance: composite teardown is best-effort across siblings, preserves every failed cleanup obligation, and exposes joined errors for caller inspection.

## 2026-12-08 continuation — concurrent teardown boundaries

- [x] Hold an Array element Release callback open while attempting a competing `SetArrayAt`; require the in-progress sentinel and ensure close completes after release resumes.
- [x] Repeat the same exclusion check for UDT field assignment through `SetField`.
- [ ] Add race-detector coverage for shared Variant container copies and concurrent readers.
- [ ] Verify reentrant callbacks cannot deadlock cleanup-state transitions.
- [ ] Run focused tests, full suite, `go test -race`, and Windows native Automation CI.

Acceptance: a container's active Close and a new mutation cannot overlap; the competing mutation fails deterministically without replacing or leaking the currently owned value.

## 2026-12-08 continuation — reentrant Host callbacks

- [x] Exercise a Host Lease.Close callback that re-enters Close on the same Array.
- [x] Exercise a Host Lease.Close callback that attempts mutation on that same Array.
- [x] Require deterministic in-progress errors without deadlock; verify the outer close remains idempotent.
- [ ] Extend reentrancy coverage to cleanup-queue draining and nested UDT/Array ownership trees.
- [ ] Run focused tests, full suite, race detector, and Windows native Automation CI; diagnose current CI failures from actionable logs.

Acceptance: Host callbacks may call back into the runtime without deadlocking or corrupting the in-progress ownership transition.

## 2026-12-08 continuation — mutation serialization

- [x] Hold an old UDT field reference Release callback open during assignment.
- [x] Attempt a second assignment to the same field while the first mutation is active.
- [x] Verify the second mutation is rejected and the first committed value remains intact.
- [ ] Add equivalent overlapping-mutation coverage for Array elements and object-variable slots.
- [ ] Diagnose CI failures using runner logs, then run focused tests and `go test -race`.

Acceptance: a single owning container cannot execute overlapping mutation transactions; rejected operations do not partially publish values or acquire references.

## 2026-12-08 continuation — complete mutation exclusion matrix

- [x] UDT field: reject overlapping `SetField` while the previous reference is releasing.
- [x] Array element: reject overlapping `SetArrayAt` while the previous reference is releasing.
- [x] Object variable: reject overlapping `SetObjectReference` while the previous reference is releasing.
- [ ] Add equivalent coverage for concurrent Close against each assignment boundary where not already covered.
- [ ] Diagnose CI failures once runner logs are available; execute focused package tests and race tests.

Acceptance: each owning container/slot serializes mutation transactions; an overlapping mutation is rejected without publishing a second value.


---

## P10-RC-04 — Reentrant owner cleanup failure retention (2026-12-08)

Detailed scope and evidence: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_REENTRANT_OWNER_FAILURE_RETRY.md).

- [x] Add source-level regression for an owner registered from a Release callback after the cell has closed.
- [x] Inject failure in the active owner's Release and repeated failures in the reentrant owner's Release.
- [x] Assert the active drain continues to the source owner despite independent cleanup failures.
- [x] Assert deterministic LIFO retry ordering and exact Release attempt counts.
- [x] Assert cleanup status remains incomplete until every retained owner is released.
- [ ] Run gofmt and the focused regression on Go 1.23.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 Automation tests on a runner that exposes job steps and logs.

The test is committed but not executed; the checked items above describe delivered regression code, not verified behavior.


---

## P10-RC-05 — StageBatch cleanup panic during callback re-entry (2026-12-08)

Detailed scope and evidence: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_STAGEBATCH_REENTRANT_CLEANUP_PANIC.md).

- [x] Re-enter StageBatch from a rejected candidate's Release callback while cleanup is active.
- [x] Replace an existing staged owner and verify its release is deferred.
- [x] Panic after re-entry and preserve panic cause/classification.
- [x] Retry the rejected candidate and displaced owner in reverse acquisition order.
- [x] Roll back the replacement installed by the reentrant StageBatch.
- [ ] Run gofmt and the focused test on Go 1.23.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 native Automation tests.

Commit: `94d7f6c4`. Regression code is committed; execution is pending.


---

## P10-HA-01 — End-to-end Host Commit panic / unknown outcome (2026-12-08)

Detailed scope and evidence: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_HOST_COMMIT_PANIC_UNKNOWN_OUTCOME.md).

- [x] Invoke a VBA procedure through transactional Host ByRef.
- [x] Simulate Host publication followed by adapter Commit panic.
- [x] Assert structured unknown outcome and preserve original panic cause.
- [x] Assert Rollback is not attempted after Commit dispatch.
- [x] Assert Close runs exactly once and the published Host value remains visible.
- [ ] Run gofmt and focused test on Go 1.23.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commits: `0b2e0d09`, `47bee410`. Regression execution pending.


---

## P10-HA-02 — End-to-end Host Stage panic / rollback (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_HOST_STAGE_PANIC_ROLLBACK.md).

- [x] Invoke public VBA procedure with transactional Host ByRef.
- [x] Inject panic during Host writeback Stage.
- [x] Preserve original panic cause and keep Host value unchanged.
- [x] Assert Commit=0, Rollback=1, Close=1.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commit: `8b6c0cb7`. Regression execution pending.


---

## P10-HA-03 — Rollback + Close panic aggregation at public invocation (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_HOST_ROLLBACK_CLOSE_PANIC_AGGREGATION.md).

- [x] Invoke public VBA procedure with transactional Host ByRef.
- [x] Cause an unhandled VBA error after local ByRef mutation.
- [x] Inject Rollback and Close panics.
- [x] Preserve the primary VBA error and both adapter panic causes.
- [x] Assert structured rollback-failed outcome; Commit=0, Rollback=1, Close=1.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commit: `a0dbf31f`. Regression execution pending.


---

## P10-HA-04 — Host Commit failure outside procedure-local On Error (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_HOST_COMMIT_FAILURE_OUTSIDE_VBA_HANDLER.md).

- [x] Execute public Host ByRef procedure with `On Error Resume Next`.
- [x] Handle a VBA runtime error inside the procedure.
- [x] Inject a definite Host Commit rejection after procedure return.
- [x] Keep the Host Commit failure visible to the invocation caller.
- [x] Assert `commit-failed`, no post-dispatch Rollback, and one Close.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commit: `b80fcb1c`. Regression execution pending.


---

## P10-HA-05 — Host commit after GoTo handler recovery (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_HOST_GOTO_HANDLER_SUCCESSFUL_COMMIT.md).

- [x] Invoke public Host ByRef procedure with `On Error GoTo Handler`.
- [x] Handle an unknown-identifier error with `Resume Next`.
- [x] Commit the staged Host ByRef value after normal procedure return.
- [x] Assert Begin=1, Commit=1, Rollback=0, Close=1.
- [ ] Run gofmt and focused Go 1.23 test.
- [ ] Run full tests, race detector, and vet.
- [ ] Run Windows/amd64 integration matrix.

Commits: `6800d11b`, `4403c566`. Regression execution pending.


---

## P10-ER-06 — Err.Source project identity fallback (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_ERR_SOURCE_PROJECT_IDENTITY_FALLBACK.md).

- [x] Omitted Err.Raise Source falls back to project identity.
- [x] Explicit empty Source remains empty.
- [x] Explicit Source overrides the fallback.
- [x] Host error without Source uses project identity.
- [ ] Focused Go 1.23 tests pass.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Tests committed in `internal/interpreter/err_object_test.go`; execution pending.


---

## P10-ER-07 — Preserve Err.Erl across procedure boundaries (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_ERR_ERL_NESTED_PROCEDURE_PROPAGATION.md).

- [x] Raise on numbered line 100 in a nested callee.
- [x] Catch in caller invoked from numbered line 200.
- [x] Assert caller observes Err.Erl=100 and Err.Number=741.
- [x] Assert procedure activation state restoration.
- [ ] Focused Go 1.23 test passes.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Test committed; execution pending.


---

## P10-ER-08 — Automatic Err.Clear on On Error statements (2026-12-08)

Detailed scope: [development plan addendum](DEVELOPMENT_PLAN_ADDENDUM_ON_ERROR_AUTOMATIC_ERR_CLEAR.md).

- [x] GoTo label resets Err properties.
- [x] Resume Next resets Err properties.
- [x] GoTo 0 resets Err properties.
- [x] Number, Description, Source, and Erl are covered.
- [ ] Focused Go 1.23 test passes.
- [ ] Full tests, race detector, and vet pass.
- [ ] Windows/amd64 integration matrix passes.

Test committed; execution pending.

## 2026-12-08 — Procedure activation cleanup aggregation

- [x] Add a regression covering independent ordinary-error and error-valued-panic failures across retained procedure activation frames.
- [x] Require cleanup to continue across the detached activation batch and preserve both causes in the aggregate error.
- [x] Require failed activation obligations to remain retryable and successful cleanup not to repeat.
- [ ] Execute the focused interpreter regression on a Go-enabled runner.
- [ ] Execute gofmt, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

Validation is pending until the workflow allocates runners and reports actual test steps.

## 2026-12-08 — Activation cleanup panic payloads and retry

- [x] Add cross-activation coverage for ordinary Release errors and error-valued Release panics; require aggregate error discoverability and continued cleanup.
- [x] Ensure the regression fixtures acquire owned object references through `CloneAutomationObjectReference`.
- [x] Preserve structured non-error panic payloads from owned-object Release callbacks during context teardown.
- [x] Cover `panic(nil)` during activation cleanup and verify the retained frame can be retried.
- [ ] Execute the focused interpreter tests on a usable Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

GitHub Actions run 47969621891 failed before runner allocation on both platforms (`runner_id=0`, no steps). Validation remains pending; this is not evidence of a source-level test failure or success.

## 2026-12-08 — Reentrant activation cleanup registration

- [x] Cover a Release callback registering a new procedure activation while the detached activation cleanup batch is being drained.
- [x] Require the newly registered activation to remain queued and prevent premature context closure.
- [x] Require a subsequent Close to release the callback-enqueued activation exactly once.
- [ ] Execute the focused interpreter regression on an allocated Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

Validation remains pending until CI obtains usable runners and executes the test steps.

## 2026-12-08 — Late-phase cleanup registration

- [x] Cover root/current environment cleanup registering a pending activation after the activation cleanup phase has passed.
- [x] Assert that cross-phase work is retained and prevents premature context closure.
- [x] Assert a subsequent Close drains the late activation exactly once.
- [ ] Execute focused interpreter tests on an allocated Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

Validation remains pending; authored regression tests are not treated as passing tests.

## 2026-12-08 — Recursive Static-local storage semantics

- [x] Cover sharing of one procedure's Static local across recursive activations.
- [x] Cover persistence of that Static cell across later top-level calls.
- [x] Cover isolation of same-named Static locals declared by different procedures.
- [ ] Execute focused Static tests on a usable Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

Validation is pending; tests authored do not imply runtime acceptance.

## 2026-12-08 — Recursive Static error-unwind acceptance

- [x] Verify Static writes survive an error raised in the deepest recursive activation.
- [x] Verify a later top-level invocation observes the completed recursive writes.
- [ ] Execute recursive Static tests on an allocated Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

The regression is authored; runtime validation remains pending.

## 2026-12-08 — Static reset during active procedure execution

- [x] Verify `ResetModuleStaticLocals` rejects reset while a procedure call is active.
- [x] Verify `ResetAllModuleStaticLocals` rejects reset while a procedure call is active.
- [x] Verify rejected reset leaves the procedure Static environment intact for subsequent calls.
- [ ] Execute focused Static-local tests on an allocated Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.

The regression tests are authored; runtime validation remains pending.

## 2026-12-08 — Class-instance Static ownership

- [x] Verify Static locals persist across calls on the same class instance.
- [x] Verify same class method uses independent Static storage for distinct instances.
- [ ] Execute focused class Static tests on an allocated Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.

The per-instance isolation regression is authored; runtime validation remains pending.

## 2026-12-08 — Reentrant Class_Terminate during context teardown

- [x] Add regression for a Class_Terminate callback explicitly releasing another class instance already present in the teardown snapshot.
- [x] Assert both Class_Terminate callbacks execute exactly once and context instance registry drains completely.
- [ ] Execute the focused regression and full Go validation on an allocated runner.

## 2026-12-08 — Instances created by Class_Terminate

- [x] Add regression for constructing a new class instance from a Class_Terminate callback after the context teardown snapshot is captured.
- [x] Preserve the live class-instance registry and leave the context retryable when teardown callbacks create new instances.
- [x] Verify a subsequent Close disposes the newly created instance exactly once.
- [ ] Run focused lifecycle tests and full Go validation on an allocated runner.

## 2026-12-08 — Nested construction during failed Class_Initialize

- [x] Add a regression for a child object constructed by an outer object's `Class_Initialize` before that initializer fails.
- [x] Verify failed-parent rollback does not dispose the independently registered child.
- [x] Verify context teardown later terminates the retained child exactly once.
- [ ] Run focused lifecycle tests and full Go validation on an allocated runner.


## 2026-12-08 — Durable registry lookup integration

- [x] Add a WAL-backed integration regression covering request reservation, Prepared -> CommitDecided, read-only lookup, close/reopen, explicit Resolve, and terminal Committed lookup.
- [ ] Add an end-to-end idempotent coordinator fixture that binds BeginOperation, durable reservation, transaction staging, CommitDecided, and terminal publication to one operation identity; prove duplicate Begin never executes VBA or publishes twice.
- [ ] Re-run Go 1.23 tests, `go vet ./...`, and Windows native Automation after the CI runner/log issue is resolved; record exact results rather than inferring success from job creation.


## 2026-12-08 — Durable reservation concurrency and fingerprint isolation

- [x] Add a 32-caller WAL-backed concurrency regression for one shared operation ID and request fingerprint.
- [x] Assert exactly one caller receives the newly-created reservation result.
- [x] Assert all callers observe the same reservation and the durable state remains Prepared.
- [x] Reuse the same operation ID with a different request payload and assert fingerprint mismatch.
- [x] Assert a conflicting retry cannot mutate the original durable reservation.
- [ ] Execute the focused WAL registry tests on an allocated Go runner.
- [ ] Execute `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Execute Windows/amd64 native Automation validation.

The regression coverage is committed; CI execution remains pending. A successful workflow enqueue is not considered test evidence.


## 2026-12-08 — Idempotent operation coordinator foundation

- [x] Add a coordinator that accepts a validated immutable operation request.
- [x] Atomically reserve the operation before invoking the VBA/Host staging callback.
- [x] Ensure duplicate reservations return the existing resolution and never invoke staging.
- [x] Require staging to retain a durable payload before returning its publication callback.
- [x] Persist CommitDecided before Host publication.
- [x] Persist Committed with an opaque result token after successful publication.
- [x] Convert staging failures to Unknown without automatic VBA re-execution.
- [x] Convert publication failures to Unknown while preserving the irreversible commit-decision marker.
- [x] Add concurrent duplicate-execution, publication ordering, stage-failure, and publication-failure regressions.
- [ ] Run focused coordinator tests, `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a usable Go runner.
- [ ] Add a durable Host adapter fixture that recovers CommitDecided from staged payload after process restart.
- [ ] Validate Windows/amd64 native Automation behavior.

The coordinator is an execution-ordering foundation, not a claim of end-to-end exactly-once semantics. Host adapters must durably stage payloads and make publication idempotent; process-restart recovery remains a separate required integration.


- [x] Add a WAL-backed coordinator regression proving a committed operation remains terminal after registry close/reopen and duplicate execution does not call Stage or Publish again.

- [x] Convert staging and publication panics into explicit errors and persist the corresponding Unknown state; preserve the commit-decision marker for publication panics.


## 2026-12-08 — Commit-decision recovery after process restart

- [x] Add a recovery coordinator that accepts the original validated operation request and durable registry.
- [x] Recover CommitDecided operations without invoking VBA or the staging callback.
- [x] Permit replay from Unknown only when the monotonic commit-decision marker is present.
- [x] Refuse to replay Prepared or pre-decision Unknown operations.
- [x] Require the Host recovery publisher to load staged data by stable OperationID and make publication idempotent across processes.
- [x] Persist Committed and its result token after successful recovery publication.
- [x] Keep an unsuccessful recovery in Unknown and preserve CommitDecisionRecorded.
- [x] Add WAL close/reopen recovery, second-pass idempotency, Unknown gating, and publisher-failure regressions.
- [ ] Run focused recovery/coordinator tests, `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a usable Go runner.
- [ ] Implement and validate a concrete Host adapter that durably stores and retrieves staged payloads by OperationID.

This layer provides a restart-safe recovery entry point, but does not itself serialize arbitrary Host values or persist the staged payload. Those responsibilities remain with the Host adapter; the recovery callback must not rely on an in-memory closure or re-execute VBA.


## 2026-12-08 — Durable Host staging payload store

- [x] Define a HostArgumentTransactionStagingStore contract for opaque adapter-owned payload bytes.
- [x] Implement a file-backed store with versioned envelopes, SHA-256 payload integrity, restrictive file permissions, temp-file sync, atomic no-replace publication, and directory sync on supported platforms.
- [x] Hash domain/operation identity before deriving storage paths; do not expose caller-supplied IDs as filesystem paths.
- [x] Make identical Save operations idempotent and reject conflicting bytes for an already-bound operation.
- [x] Verify request fingerprint and operation identity on Load; return defensive payload copies.
- [x] Integrate durable Save before CommitDecided through ExecuteWithStagingStore.
- [x] Integrate stored-payload loading into recovery through RecoverStoredCommitDecision; recovery does not invoke VBA.
- [x] Add binary payload, immutable binding, corruption, concurrent save, pre-publication persistence, and WAL restart recovery tests.
- [ ] Run focused staging/coordinator/recovery tests, `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on a usable Go runner.
- [ ] Add Windows CI coverage for file-link no-replace semantics and platform durability behavior.
- [ ] Define a versioned serialization contract for actual Host object/Variant/ByRef mutations; the store intentionally treats payload bytes as opaque.

The store guarantees durable storage of opaque bytes, not semantic serialization of arbitrary Office objects. The Host adapter remains responsible for producing a complete, versioned, replayable payload and for idempotent publication keyed by OperationID.


## 2026-12-08 — Versioned structured Host mutation payload

- [x] Define a versioned `HostArgumentTransactionPayload` envelope bound to AdapterIdentity, OperationID, and request Fingerprint.
- [x] Define declarative mutation kinds for value writes, property writes/deletes, and method invocation.
- [x] Define tagged Variant-like values for Empty, Null, Boolean, Integer, Float, Decimal, String, Date, Error, Array, UDT, and stable ObjectReference payloads.
- [x] Require stable location identities; reject process pointers and unknown locations at the protocol boundary.
- [x] Validate strictly increasing mutation sequence numbers and backward-only dependencies; reject missing/duplicate dependencies and invalid mutation/value combinations.
- [x] Add strict JSON marshal/unmarshal with unknown-field, trailing-data, schema-version, and request-identity rejection.
- [x] Add typed Save/Load helpers layered on the opaque durable staging store.
- [x] Add round-trip, request binding, schema version, malformed JSON, mutation graph, and file-store integration tests.
- [ ] Define canonical adapter-specific encodings for Decimal, Date, SAFEARRAY bounds, UDT layout/version, and object-reference lifetime/reacquisition.
- [ ] Add transactional precondition/postcondition snapshots and conflict policy for each mutation kind.
- [ ] Verify focused and full Go tests, race tests, vet, and Windows native CI on a runner with readable logs.

This schema is a transport/recovery contract, not a claim that every VBA Variant or COM object can be serialized generically. Adapters must define stable encodings for their Host types and reacquire object references by durable identity after restart.


## 2026-12-08 — Host mutation state conditions and conflict-aware recovery planning

- [x] Add mandatory ExpectedBefore and ExpectedAfter state conditions to every mutation.
- [x] Represent absent Host state explicitly; validate SHA-256 digests for present values.
- [x] Provide a helper for hashing adapter-canonical state bytes.
- [x] Classify fresh Host observations as Apply, AlreadyApplied, or Conflict without mutating the Host.
- [x] Build an ordered recovery plan only when every mutation has an observation and every observation is either the expected before-state or after-state.
- [x] Reject the entire recovery plan on a conflict or missing observation; do not return an applicable prefix.
- [x] Require before/after conditions to differ so a no-op invocation cannot be misclassified as already applied based on an indistinguishable state.
- [x] Add tests for before/after/external state, absent properties, malformed digests, missing conditions, and all-or-nothing planning.
- [ ] Define adapter-level canonical state encoding and ensure snapshots include all semantically relevant fields.
- [ ] Persist per-mutation apply receipts / idempotency markers for side-effecting Invoke operations whose effects are not represented by a stable state digest.
- [ ] Integrate observation and plan execution with the recovery coordinator, including a durable per-mutation progress journal.
- [ ] Execute focused/full tests, race tests, vet, and Windows native CI with readable diagnostics.

The current planner is deliberately read-only. It does not apply mutations and does not itself guarantee atomic multi-mutation publication. Adapters must acquire fresh observations, persist progress, and provide idempotent mutation application before the recovery coordinator can safely execute a plan.


## 2026-12-08 — Per-mutation durable receipt contract

- [x] Define per-mutation receipt identity bound to DomainIdentity, OperationID, request Fingerprint, and mutation Sequence.
- [x] Define Applying, Applied, and Conflict receipt states.
- [x] Require the first persisted receipt to be Applying; permit an Applying receipt to survive a crash and be re-observed.
- [x] Make Applied and Conflict terminal and reject regressions or conflicting rewrites.
- [x] Add a receipt-store interface whose Save implementation must provide atomic, cross-process monotonic compare-and-save semantics.
- [x] Add lifecycle, idempotent-repeat, terminal-state, and identity-binding tests.
- [ ] Implement a durable file/WAL receipt store with cross-process compare-and-save, checksums, and restart tests.
- [ ] Connect receipt transitions to the adapter recovery loop: fresh read, classify, persist Applying, idempotent apply, verify postcondition, persist Applied.
- [ ] Define a separate durable idempotency receipt for side-effecting Invoke operations.
- [ ] Run focused/full tests, race tests, vet, and Windows native CI with readable diagnostics.

The receipt interface is a persistence contract, not a concrete durable store. Adapter implementations must make Save atomic across processes; the generic helper's read/validate/save sequence alone is not a substitute for that atomicity. An Applying receipt is intentionally inconclusive after a crash and always requires a fresh Host observation.


## 2026-12-08 — Append-only file-backed mutation receipt journal

- [x] Implement FileHostArgumentTransactionMutationReceiptStore with per-operation/per-mutation journal identity.
- [x] Persist each receipt transition as a separate versioned file; never overwrite an earlier receipt version.
- [x] Publish each version with atomic no-replace hard-link creation to prevent independent processes from overwriting the same transition.
- [x] Bind receipt identity and fingerprint, validate state transitions, and checksum the canonical receipt body.
- [x] Reject unknown JSON fields, trailing data, unsupported journal versions, malformed entries, and version gaps.
- [x] Use restrictive directory/file permissions where supported and sync the journal directory on non-Windows systems.
- [x] Add reopen/restart, idempotent save, terminal regression, identity mismatch, corruption, concurrent identical transition, and missing-version tests.
- [ ] Verify hard-link and directory durability semantics on supported Windows filesystems; provide a documented fallback if hard links are unavailable.
- [x] Add a two-process divergent-terminal race regression using independent Go test processes.
- [ ] Expand multi-process stress coverage and add crash-injection tests around temp write, link publication, and directory sync.
- [ ] Connect the receipt journal to the Host mutation executor and add durable per-mutation Invoke idempotency receipts.
- [ ] Run focused/full tests, race tests, vet, and Windows native CI with readable diagnostics.

Journal versions are immutable append-only records. Competing writers for the same next version cannot replace each other: one publishes, and a different payload receives a receipt conflict. If a caller observes cancellation after publication, it must reload the journal because the durable transition may already have succeeded.


### Receipt journal integrity refinement

- [x] Validate every historical journal entry on Load and before Save, not only the newest record.
- [x] Verify each historical checksum, request binding, sequence, and legal state transition.
- [x] Reject a journal whose earlier version was altered even when its newest version remains intact.


- [x] Complete the receipt directory durability sync after link publication even if the caller context is cancelled; cancellation is returned only after the publication durability step, and callers are instructed to reload before retrying.


## 2026-12-08 — Staged payload recovery across store reopen

- [x] Add an integration regression that persists an opaque Host mutation payload and operation commit decision, closes/reopens the WAL and staging stores, and recovers publication from the exact staged bytes.
- [x] Assert recovery preserves operation identity and fingerprint, does not invoke the original VBA staging callback again, and publishes at most once across repeated recovery calls.
- [ ] Run the focused integration test and full Go test suite in a runner with readable Actions diagnostics.
- [ ] Replace the in-process test boundary with a child-process crash/restart harness for the full WAL + staging + recovery sequence.
- [ ] Connect per-mutation receipts to the adapter's actual mutation execution boundary; do not treat operation-level commit recovery as a substitute for idempotent individual Invoke effects.


## 2026-12-08 — Mutation receipt publication fault boundaries

- [x] Add deterministic fault seams for the receipt journal's atomic link publication and post-publication directory sync.
- [x] Verify a pre-publication failure leaves no visible journal entry and removes the temporary file, allowing a safe later retry.
- [x] Verify a directory-sync failure is reported even though the receipt is already visible; callers must reload before deciding whether to retry a Host side effect.
- [ ] Add process-kill tests around the receipt link and directory-sync boundaries on supported CI platforms.
- [ ] Establish and document the supported-filesystem durability contract, especially Windows directory metadata persistence and filesystems without hard-link support.


## 2026-12-08 — CI runner availability investigation

- [x] Inspect the latest failed Actions run at the job level rather than assuming a Go test failure.
- [x] Confirm both jobs report `runner_id: 0`, empty step lists, and a roughly one-second start-to-completion interval; the run produced no diagnostic artifacts.
- [x] Record the CI result as infrastructure/runner-unavailable evidence, not as a source-code test failure and not as a passing validation.
- [ ] Restore a functioning Actions runner or provide another authenticated build runner, then execute gofmt, `go test ./...`, race tests, and vet against the latest main commit.


## 2026-12-08 — Receipt-backed single-mutation executor

- [x] Introduce a narrow Host adapter contract for authoritative mutation observation and conditional/idempotent application.
- [x] Add a reconciliation entry point that persists Applying before attempting a mutation and freshly observes Host state before any retry.
- [x] Recover an Applying receipt as Applied when the Host already matches ExpectedAfter, without invoking Apply again.
- [x] Resolve an ambiguous Apply result by observing Host state after the call; an observed ExpectedAfter is authoritative evidence of success.
- [x] Persist Conflict and stop when Host state matches neither ExpectedBefore nor ExpectedAfter.
- [x] Add tests for already-applied recovery, ambiguous post-apply outcomes, terminal idempotency, and third-state conflicts.
- [ ] Add cross-process competing executor tests and validate that adapter conditional-apply semantics are enforced by conformance tests.
- [ ] Bind the executor to the interpreter's real ByRef / HostObject invocation path after the Host adapter exposes stable mutation descriptors and state observations.


## 2026-12-08 continuation — mutation reconciliation conflict and retry boundaries

- [x] Surface a typed receipt-conflict error when the initial authoritative Host observation is neither ExpectedBefore nor ExpectedAfter.
- [x] Verify a definitive no-effect Apply failure leaves the durable receipt in Applying and a later conditional retry can complete it.
- [x] Verify Conflict is terminal: later Host changes do not cause automatic mutation replay or silently rewrite the terminal receipt.
- [ ] Add deterministic multi-process executor contention tests, including divergent observations and conditional-apply races.
- [ ] Run gofmt, focused mutation tests, full Go tests, race tests, vet, and Windows native Automation on actual runners; current Actions jobs have not produced executable step logs.


## 2026-12-08 continuation — concurrent mutation reconciliation

- [x] Add a 12-worker concurrent reconciliation regression sharing one durable receipt journal and one conditional Host adapter.
- [x] Assert that concurrent Apply attempts produce exactly one effective Host state transition, all successful callers converge on Applied, and the durable receipt records ExpectedAfter.
- [x] Validate a receipt reloaded after a concurrent initial-publication race before trusting its state.
- [ ] Add a true child-process executor race (not only goroutine contention) and exercise divergent Host observations / external writers.
- [ ] Define and test the Host adapter idempotency key contract using the stable tuple (DomainIdentity, OperationID, Fingerprint, Sequence); exactly-once external effects still require Host-side conditional/idempotent support.
- [ ] Obtain actual Go 1.23 Linux and Windows test, race, vet, and native Automation results; recent Actions jobs complete without executable step details.


## 2026-12-08 continuation — stable Host idempotency identity

- [x] Expose a deterministic, domain-separated SHA-256 idempotency key derived from DomainIdentity, OperationID, request Fingerprint, and mutation Sequence.
- [x] Use length-prefixed identity fields and a fixed-width big-endian sequence to avoid ambiguous concatenation.
- [x] Add regressions for determinism, operation/sequence scoping, and rejection of sequence zero.
- [ ] Require Host adapters to pass this key to a Host-side deduplication/conditional mutation mechanism; the key alone cannot guarantee exactly-once effects.
- [ ] Execute focused and full tests, race tests, vet, and Windows native Automation on actual Go 1.23 runners.


## 2026-12-08 continuation — ordered multi-mutation transaction execution

- [x] Add a batch reconciler that validates strictly increasing mutation sequences and verifies each dependency refers to a unique earlier mutation in the same batch.
- [x] Reuse the durable single-mutation reconciler for every step; do not duplicate Host observation, conditional apply, or receipt recovery logic.
- [x] Stop immediately on the first conflict/error and do not create or execute receipts for dependent/later mutations.
- [x] Add tests for ordered three-step execution, per-step durable Applied receipts, conflict fail-stop behavior, and preflight rejection of missing dependencies.
- [ ] Add child-process batch recovery after a crash between two mutation sequences and verify already-Applied steps are not replayed.
- [ ] Add durable batch-level terminal state / completion query so callers can distinguish all-steps-complete from partial progress without scanning individual receipts.
- [ ] Run Go 1.23 focused/full/race/vet and Windows native Automation on functioning runners; current Actions jobs expose no step details or logs.


## 2026-12-08 continuation — batch restart semantics and receipt-race observation

- [x] Add an interruption/restart regression: mutation 1 is Applied, mutation 2 remains Applying after a definitive no-effect failure, and mutation 3 has no receipt yet.
- [x] Re-run the batch and verify mutation 1 is not applied again, mutation 2 completes, and mutation 3 then executes in order.
- [x] Fix the initial receipt publication race: when another worker wins Applying publication, discard the pre-publication Host snapshot and perform a fresh authoritative observation before deciding whether to apply.
- [x] Improve competing terminal receipt handling: return the durable terminal receipt and surface a typed receipt conflict when it differs from the local proposed transition.
- [ ] Add deterministic multi-process batch recovery and concurrent terminal publication tests around these executor-level races.
- [ ] Add a durable batch manifest/status record (batch identity + ordered mutation digest + terminal completion) before exposing whole-transaction completion as an API guarantee.
- [ ] Obtain actionable Go 1.23 Linux/Windows test, race, vet, and native Automation results; current workflow jobs have not exposed step details/logs.


## 2026-12-08 continuation — immutable batch manifest

- [x] Add a batch manifest binding (domain, operation ID, request fingerprint) to the exact ordered mutation digest and sequence list.
- [x] Add a file-backed manifest store with create-only atomic publication; competing attempts to replace a manifest with different content fail closed.
- [x] Add `ReconcileHostArgumentTransactionMutationsWithManifest`: persist or verify the immutable manifest before any Host mutation can run, then delegate to the established per-mutation recovery state machine.
- [x] Share batch preflight validation between manifest creation and execution so malformed sequences/dependencies are rejected before persistence or Host access.
- [x] Test manifest persistence across store reopen, tampered mutation rejection, and fail-before-Host behavior when a caller retries an operation with changed batch content.
- [ ] Add checksum/envelope versioning and corruption-focused manifest journal tests.
- [ ] Add batch-level status lookup that derives progress from the immutable sequence manifest and per-mutation receipts; distinguish incomplete, applied, and conflict without claiming cross-mutation atomic rollback.
- [ ] Add process-kill and multi-process races for manifest publication and batch resume.


## 2026-12-08 continuation — checksummed manifest and batch progress lookup

- [x] Wrap immutable batch manifests in a versioned envelope with a SHA-256 checksum over the canonical JSON manifest body.
- [x] Reject malformed envelopes, unknown fields, trailing JSON, unsupported versions, checksum mismatch, and invalid embedded manifests with a stable corruption sentinel.
- [x] Add a read-only batch progress query derived from the manifest's ordered sequence list and durable per-mutation receipts.
- [x] Distinguish `incomplete`, `applied`, and `conflict`; report Applied/Applying/Conflict/Missing counts and return receipts in manifest order.
- [x] Document that batch-level Applied means every listed mutation receipt is Applied; it does not promise cross-mutation atomic rollback.
- [x] Add regressions for checksum tampering and all three batch progress classifications.
- [ ] Add child-process crash/restart and multi-process manifest publication/resume tests.
- [ ] Verify Linux/Windows durability semantics for manifest no-replace publication and directory sync.
- [ ] Run gofmt, focused tests, full `go test ./...`, race tests, vet, and Windows native Automation on an actual Go 1.23 runner. Do not infer success from source commits.


## 2026-12-08 continuation — concurrent immutable manifest publication

- [x] Add concurrent identical-publication regression using independent file-store instances.
- [x] Add competing different-manifest publication regression: exactly one immutable manifest wins and the other writer receives the manifest-conflict sentinel.
- [ ] Add subprocess crash/restart coverage and run race/full-suite validation on Go 1.23 CI.


## 2026-12-08 continuation — staged payload/manifest binding

- [x] Add a combined staging API that validates and durably publishes the typed replay payload before publishing its immutable ordered-mutation manifest.
- [x] Add a recovery loader that strictly decodes the payload and verifies its exact ordered mutation set against the persisted manifest before returning either to the Host adapter.
- [x] Cover identical restaging, recovery after a payload-only crash gap, and rejection of payload/manifest mutation-set mismatch.
- [ ] Add crash-injection around each durable publication boundary and run the Go 1.23 suite/race detector on CI.


## 2026-12-08 continuation — public Host parameterized Property Get bridge

- [x] Add an optional `HostMemberReaderWithNamedArguments` capability for public HostObject implementations, without expanding the required HostObject interface and breaking existing adapters.
- [x] Bridge interpreter `runtime.NamedArgument` getter slots to public `CallArgument` values and return updated values while preserving caller reference slots.
- [x] Keep legacy zero-argument property reads working; return a typed sentinel when an older HostObject receives an argument-bearing Property Get without implementing the optional capability.
- [x] Add tests for named indexed getter, legacy zero-argument fallback, and explicit unsupported-capability behavior.
- [ ] Run gofmt, focused tests, full tests, race, vet, and Windows Automation on a runner that actually starts.


## 2026-12-08 continuation — public Host ByRef reference bridge

- [x] Extend public `CallArgument` with an optional `HostArgumentReference`, retaining existing positional/name/value construction compatibility.
- [x] Convert interpreter-owned `runtime.ArgumentReference` slots to public references for Host member calls, named Property Get, default-member calls, and property assignment argument lists.
- [x] Convert public references back to interpreter-owned references so ByRef write-back remains connected to caller storage.
- [x] Add round-trip conversion and parameterized Property Get reference-preservation tests.
- [ ] Preserve optional identity/lease/versioned transaction capabilities across this public reference wrapper and validate through end-to-end VBA procedure invocation.
- [ ] Run gofmt, focused/full tests, race, vet, and Windows Automation.


### Public Host ByRef capability bridge — follow-up

- [x] Forward the complete scalar reference capability set (identity, transaction identity, lease, versioned compare-and-write) when all are implemented by the interpreter reference.
- [x] Add tests for capability detection and delegated behavior.
- [ ] Support arbitrary partial capability subsets without masking capabilities or advertising unsupported guarantees.
- [ ] Bridge the transaction descriptor/coordinator interface in both directions.
- [ ] Add end-to-end VBA invocation tests for successful write-back, aliasing, conflict, and rollback.


Correction: the interpreter runtime exposes transaction descriptors through `runtime.HostArgumentTransactionReference`, not a standalone `runtime.HostArgumentTransactionIdentity` interface. The public bridge in this slice therefore forwards only the actual runtime scalar capability contracts: `ArgumentReferenceIdentity`, `ArgumentReferenceLease`, and `VersionedArgumentReference`. Transaction descriptor/coordinator conversion remains a separate pending task. The wrapper exposes these three optional capabilities together only when all are implemented, to avoid masking capabilities through nested interface embedding.


### Arbitrary ByRef scalar capability subsets

- [x] Preserve each of the seven non-empty combinations of identity, lease, and versioned reference capabilities.
- [x] Add interface-surface tests for all seven combinations.
- [ ] Bridge `runtime.HostArgumentTransactionReference` descriptors and coordinator/transaction operations back into the public API.
- [ ] Bridge recoverable operation reservation and status lookup in both directions.
- [ ] Add end-to-end VBA procedure tests for transactional ByRef write-back, conflict, and rollback.


### Runtime-to-public transaction bridge

- [x] Expose runtime transaction descriptors through public HostArgumentTransactionReference.
- [x] Bridge coordinator Begin and transaction Read/Stage/Commit/Rollback/Close.
- [x] Preserve opaque handles and forward optional array transaction methods.
- [x] Add descriptor and lifecycle forwarding regression coverage.
- [ ] Bridge recoverable operation reservation, resolution, and read-only status lookup.
- [ ] Add end-to-end VBA Host callback tests for transaction-backed scalar and array arguments.
- [ ] Verify the complete bridge with an executed Go test workflow.


## 2026-12-08 continuation — operation coordinator process-crash boundary

- [x] Add a child-process crash regression that exits after the durable CommitDecided transition and before the Host publisher returns.
- [x] Reopen the WAL registry in the parent process and verify CommitDecided survives abrupt child termination.
- [x] Verify a duplicate Execute returns the recovered resolution and does not re-run VBA staging.
- [ ] Add child-process crash coverage after durable Prepared reservation but before CommitDecided, including staged-payload ownership and recovery policy.
- [ ] Add fresh-process reconciliation that consumes the durable staged payload and Host idempotency key without re-executing VBA.
- [ ] Add cross-process contention around concurrent Execute/Resolve and competing terminal transitions.
- [ ] Run focused/full Go 1.23 tests, race, vet, and Windows native Automation with readable runner diagnostics.

## 2026-12-08 continuation — staged-payload process-crash recovery

- [x] Exercise ExecuteWithStagingStore in a child process and terminate after the durable CommitDecided transition but before Host publication returns.
- [x] Reopen WAL and staging stores after child termination; verify the exact adapter payload and commit decision survive.
- [x] RecoverStoredCommitDecision from the reopened stores and verify the original request identity and payload are passed to the recovery publisher.
- [x] Verify recovery commits the operation and a subsequent recovery pass does not republish.
- [ ] Add a child-process crash boundary after Prepared reservation but before staged payload persistence / CommitDecided.
- [ ] Specify and implement safe stale-Prepared recovery without blindly re-executing VBA.
- [ ] Add cross-process writer locking or an explicit single-writer ownership contract for WAL-backed registry operations.
- [ ] Run focused/full Go 1.23 tests, race, vet, and Windows native Automation with actionable runner diagnostics.

## 2026-12-08 continuation — Prepared reservation crash boundary

- [x] Add a subprocess crash test immediately after durable Prepared reservation and before VBA staging or payload persistence.
- [x] Verify a fresh process observes Prepared with no commit decision.
- [x] Verify commit-decision recovery refuses stale Prepared and never invokes the Host publisher.
- [x] Verify duplicate Execute does not invoke Stage for the recovered Prepared operation.
- [ ] Define an explicit operator/adapter reconciliation API for stale Prepared records; keep automatic replay disabled until side-effect absence is authoritative.
- [ ] Add cross-process writer locking or document/enforce exclusive WAL writer ownership at the process boundary.
- [ ] Restore actionable CI diagnostics and run Go 1.23 Linux/Windows validation.


## 2026-12-08 continuation — WAL writer ownership decision

- [x] Record the cross-process WAL ownership constraints and fail-closed design in `docs/ADR_HOST_ARGUMENT_TRANSACTION_WAL_WRITER_OWNERSHIP.md`.
- [ ] Implement process-local reference-counted ownership marker with exclusive cross-process creation.
- [ ] Add independent-process contention and stale-marker tests on Linux and Windows.
- [ ] Do not auto-steal stale ownership markers; require verified operator cleanup.
- [ ] Keep external Host publication idempotency/reconciliation separate from WAL locking.


## 2026-12-08 continuation — WAL writer lease implementation

- [x] Acquire a sibling `.writer-lock` marker with exclusive creation before opening/replaying the WAL.
- [x] Share one writer lease among same-process handles using reference counting.
- [x] Refuse a second process with a typed writer-owned error and marker diagnostics.
- [x] Release the marker only when the final same-process handle closes, and only if marker bytes still match.
- [x] Add explicit verified stale-marker cleanup; do not infer liveness from PID.
- [x] Sync the containing directory after marker creation/removal where supported.
- [x] Add subprocess contention, same-process handle lifecycle, crash-left marker, and verified cleanup tests.
- [ ] Validate gofmt, race, Go 1.23 Linux and Windows tests in a functioning CI runner.
- [ ] Add stronger native Windows directory-entry durability if required by the supported durability contract.


## 2026-12-08 continuation — Staging Store cross-process mutation ownership

- [x] Canonicalize the staging root after creating it, so symlink aliases share one local identity.
- [x] Acquire a per-directory exclusive writer marker before every file-store Save mutation.
- [x] Keep Save's atomic no-replace hard-link publication and immutable payload binding.
- [x] Sync the marker and its directory entry using the existing platform abstraction.
- [x] Release only when the marker bytes still match the lease created by this Save.
- [x] Refuse a competing process with `ErrHostArgumentTransactionStagingWriterOwned`.
- [x] Add explicit verified stale-marker cleanup; no PID liveness guessing or automatic stealing.
- [x] Add independent-process contention, crash-left marker, and explicit cleanup tests.
- [ ] Validate race detector and Go 1.23 Linux/Windows test suites in a functioning runner.
- [ ] Extend combined WAL + staging recovery tests to inject crashes at each cross-store boundary.


## 2026-12-08 continuation — WAL + Staging crash boundary

- [x] Add a real subprocess crash after Staging Store Save has durably published the payload but before the coordinator can record CommitDecided.
- [x] On restart, verify the WAL remains Prepared without a commit decision while the payload is present and checksummed.
- [x] Verify stored-payload recovery refuses to publish and invokes no publisher for this state.
- [ ] Add deterministic crash injection for each lower-level staging write boundary (temp write, file sync, hard-link publish, directory sync).


## 2026-12-08 continuation — deterministic Staging persistence crash matrix

- [x] Add internal crash hooks after temp creation, completed write, file Sync, file Close, atomic Link publication, and directory Sync.
- [x] Add subprocess termination tests for all six boundaries.
- [x] Reopen WAL and Staging Store after each child exit; assert WAL remains Prepared without CommitDecided.
- [x] Assert payload is absent before publication and present after publication.
- [x] Assert recovery never invokes Publisher for any of these Prepared states.
- [ ] Run the full matrix under Linux and Windows Go 1.23 CI and Race Detector.
- [ ] Define and implement a safe maintenance policy for temp files orphaned by process termination before publication.

## 2026-12-08 — Optional ByRef accessor error unwinding

- [x] Add Property Get/Let/Set regressions for nested Optional Variant ByRef mutation followed by a raised error.
- [x] Assert omitted-default local storage and explicitly supplied caller aliasing independently for all three accessor kinds.
- [x] Assert caller Resume Next, Err metadata, and procedure-frame restoration.
- [x] Add an intermediate procedure with an active error handler to the nested ByRef failure matrix.
- [ ] Run focused accessor tests and full Go 1.23 Linux/Windows suites on a functioning runner.
- [ ] Confirm the covered error/storage semantics against Microsoft VBA.

## 2026-12-08 — accessor-local Optional ByRef handler matrix

- [x] Add Property Get/Let/Set cases with accessor-local `On Error GoTo` handlers and nested Optional Variant ByRef mutation followed by error 723.
- [x] Verify `Resume Next` resumes after the failed nested call, preserving default-local versus explicit-caller storage.
- [x] Verify accessor handler state does not leak into the caller.
- [ ] Execute focused Optional ByRef tests and the complete Go 1.23 suite on an allocated runner.
- [ ] Verify the expected VBA behavior against Microsoft Office VBA reference execution.

## 2026-12-08 — Property Let accessor-owned handler

- [x] Add a Property Let test with an accessor-local `On Error GoTo` handler and nested Optional Variant ByRef mutation followed by error 723.
- [x] Assert omitted default storage remains local and explicit caller storage is updated.
- [x] Assert Resume Next continuation, Err.Number, procedure-frame restoration, and handler-state isolation.
- [ ] Execute focused tests and the full Go 1.23 Linux/Windows suites on a functioning runner.


## 2026-12-08 — Property Get/Set accessor-owned handler coverage

- [x] Add Property Get and Property Set tests with accessor-local `On Error GoTo` handlers around nested Optional Variant ByRef mutation followed by error 723.
- [x] Verify Resume Next, default-local storage, explicit caller write-through, and handler/frame cleanup.
- [ ] Execute focused tests and the complete Go 1.23 Linux/Windows suites on a functioning runner.


## 2026-12-08 — ByRef dynamic-array rank refresh after argument side effects

- [x] Add regression where a later argument expression reallocates the earlier ByRef array from rank 1 to rank 2 before the callee frame is created.
- [x] Assert a rank-2 ByRef parameter binds against live storage and returns the expected result.
- [ ] Execute focused argument-refresh tests and the full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — Host Property Get side-effect boundary

- [x] Add a regression asserting ByRef preflight does not repeat a Host Property Get after later argument expressions run.
- [x] Assert the later Host Property Let occurs once and preserves its updated value.
- [ ] Run the focused host-member tests and full CI suites on functioning runners.


## 2026-12-08 — Host Property Get failure boundary

- [x] Add a regression proving a failed Host Property Get used as a ByRef argument is invoked exactly once.
- [x] Preserve the original adapter error and stop before evaluating later argument expressions.
- [x] Assert no Host Property Let occurs after failed argument capture.
- [ ] Execute the focused regression and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — ByRef getter-failure test signature correction

- [x] Give the probe procedure a second ByVal parameter so the two-argument call is structurally valid and reaches argument evaluation.
- [x] Keep the first parameter ByRef so the failing Host Property Get is the actual failure boundary under test.
- [ ] Execute the focused test and full suites when GitHub Actions allocates runners.


## 2026-12-08 — Multi-argument Host ByRef capture failure

- [x] Add a two-parameter ByRef call where the first Host Property Get succeeds and the second fails.
- [x] Assert each getter is called once, no callee writes are committed, and the first property remains unchanged.
- [x] Keep the earlier single-argument failure regression with a valid two-parameter procedure signature.
- [ ] Run focused Host Property ByRef tests and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — Host ByRef Property Get and caller error handling

- [x] Cover a later Host Property Get failure after an earlier ByRef property was captured; assert no premature write-back.
- [x] Cover `On Error Resume Next` at the caller boundary for a Host Property Get failure during ByRef argument binding.
- [x] Assert `Err.Number` is populated, the next statement executes, and call/execution frames are restored.
- [ ] Execute the focused regression tests and full Go 1.23 suites once GitHub Actions runners are available.


## 2026-12-08 — Host-backed ByRef Property Put failure boundary

- [x] Add a registered External Dispatch regression where the Host method mutates a ByRef property snapshot and the subsequent Property Put rejects the write-back.
- [x] Assert the Property Get, Host method, and Property Put each execute once; rejected write-back leaves Host storage unchanged.
- [x] Assert caller `On Error Resume Next` receives a non-zero `Err.Number`, continues execution, and leaves no procedure-frame state behind.
- [ ] Run focused interpreter tests and full Go 1.23 suites when Actions runners are available.


## 2026-12-08 — Repeated Host Property ByRef alias identity

- [x] Add a registered External Dispatch test proving repeated references to the same scalar Host Property Get expose one stable `DispatchReferenceIdentity` to the adapter.
- [x] Exercise writes through both aliases in sequence and assert each reference observes the other's update, with exactly one Host method call and two Property Put calls.
- [x] Add the equivalent regression for repeated indexed Property Get expressions with the same evaluated index, including verification that write-back retains the original index.
- [ ] Extend coverage to distinct indexed locations and non-comparable Host receivers to ensure identity separation; run focused and full suites when Actions runners are available.


## 2026-12-08 — Host Property ByRef identity separation

- [x] Verify two indexed Host properties with different evaluated indices do not expose the same `DispatchReferenceIdentity`.
- [x] Verify same-named Host properties reached through different receiver objects do not expose the same identity.
- [ ] Add explicit coverage for non-comparable Host receiver fallback and mixed ByVal/ByRef argument isolation.
- [ ] Run focused Host member tests and full Go 1.23 suites when GitHub Actions runners are available.


## 2026-12-08 — Mixed Host ByVal and ByRef argument isolation

- [x] Add a registered External Dispatch regression for the same Host Property supplied once ByVal and once ByRef.
- [x] Assert the ByVal slot carries a detached value with no caller `DispatchReference`, while the ByRef slot carries the caller reference.
- [x] Assert only the ByRef slot writes back to the Host Property; the ByVal slot cannot join the alias/write-back chain.
- [ ] Add non-comparable receiver fallback coverage and execute focused/full Go 1.23 suites on functioning CI runners.


## 2026-12-08 — Non-comparable Host receiver identity fallback

- [x] Add a regression proving a non-comparable dynamic `runtime.Object` receiver (map containing a slice) returns no shared property-reference identity rather than attempting unsafe map-key coalescing.
- [x] Add a companion regression proving comparable receiver identity is stable across case-insensitive member spelling and distinct across receiver pointers.
- [ ] Exercise non-comparable receivers through the complete registered Host Dispatch path where the adapter contract permits them; verify each wrapper remains independently writable and no alias is inferred.
- [ ] Add multi-property write-back failure tests that assert immediate successful writes remain visible after a later setter fails, matching `DispatchReference.Write`'s documented non-transactional contract.


## 2026-12-08 — Multiple Host ByRef writes and partial-commit semantics

- [x] Add an end-to-end registered Dispatch regression with two ByRef Host properties on distinct receiver objects.
- [x] Verify the first Property Put remains committed when the second Property Put returns an error; the rejected second write leaves its prior value intact.
- [x] Verify the failing call is handled by On Error Resume Next, Err.Number is non-zero, subsequent VBA statements execute, and the host method/getter/setter call counts are not replayed.
- [ ] Run the focused regression and full Go 1.23 suite on a functioning CI runner; current Actions jobs have not been scheduled.

- [x] Add parsed-source regression for a Host Property Get l-value passed ByRef, a Host method write-through, and a failing Property Put; assert caller Err metadata and unchanged host value.
- [ ] Execute the focused test and full Go 1.23 Linux/Windows suites on an allocated runner.
- [x] Add a follow-up invocation to the same regression: the first Host Property Put fails, the next independent ByRef call succeeds, proving the failure does not poison future reference use.
- [ ] Execute the focused test and full Go 1.23 Linux/Windows suites on an allocated runner.
- [ ] Verify that a failed Property Put leaves no stale reference/lease under repeated/concurrent use.
- [ ] Confirm the expected Automation error/writeback behavior against a real Host implementation.
- [ ] Confirm the expected Automation error/writeback behavior against a real Host implementation.

## 2026-12-08 — Host ByRef lease cleanup retry at context teardown

- [x] Add a Host reference fixture whose first lease release fails transiently while preserving the lease obligation.
- [x] Verify the VBA procedure's Host write remains committed even though invocation cleanup reports the release failure.
- [x] Verify EvaluationContext.Close retries the retained release callback and discharges the lease exactly once after the transient failure.
- [ ] Execute the focused test and full Go 1.23 Linux/Windows suites on functioning runners.
- [ ] Verify retry ordering when several Host leases fail release and when cleanup callbacks enqueue additional obligations.

## 2026-12-08 — Multi-lease LIFO cleanup retry

- [x] Add a focused lease-batch regression with three distinct Host locations and deliberately out-of-order input requests.
- [x] Inject transient release failures for two leases and assert all releases are attempted in LIFO order.
- [x] Assert a retry invokes only failed release callbacks, preserves LIFO order, and becomes idempotent after all obligations are discharged.
- [ ] Execute the focused lease tests and full Go 1.23 Linux/Windows suites on functioning runners.

## 2026-12-08 — Partial lease acquisition error cleanup retry

- [x] Acquire the first Host lease and inject a later lease acquisition error.
- [x] Inject a transient failure while unwinding the already-acquired lease; assert both acquisition and cleanup causes remain discoverable.
- [x] Assert the procedure body and Host write-back do not run after incomplete acquisition.
- [x] Transfer the exact failed cleanup obligation to EvaluationContext and retry it during Context.Close.
- [ ] Execute focused lease tests, full Go 1.23 Linux/Windows suites, race, and vet on runners with readable logs.

## 2026-12-08 — Lease release panic retry

- [x] Convert a release callback panic into a discoverable cleanup error.
- [x] Retain the exact failed lease callback after panic and retry it on the same cleanup handle.
- [x] Verify successful retry discharges the lease and subsequent cleanup calls are idempotent.
- [ ] Execute focused lease tests, full Go 1.23 Linux/Windows suites, race, and vet on runners with readable logs.

## 2026-12-08 — Mixed Host Lease release failures

- [x] Exercise a batch containing a successful release, an error-returning release, and a panic-throwing release.
- [x] Verify the first cleanup pass attempts every lease in LIFO order and preserves both failure causes.
- [x] Verify retry attempts only failed leases, still in LIFO order, and completed cleanup is idempotent.
- [ ] Execute focused tests, full Go 1.23 Linux/Windows suites, race, and vet with readable runner logs.

## 2026-12-08 — Context.Close cleanup registration ordering

- [x] Verify cleanup callbacks can register additional Host lease cleanup obligations while Close is draining a detached batch.
- [x] Verify failed obligations from the detached batch remain ahead of newly registered obligations on the next Close.
- [x] Verify Close remains retryable and marks the context closed only after every queued obligation completes.
- [ ] Execute focused lifecycle tests, full Go 1.23 Linux/Windows suites, race, and vet with readable runner logs.

## 2026-12-08 — Earlier-phase cleanup obligations enqueued by root teardown

- [x] Add table-driven regression coverage for Host lease, enumerator, and rejected-transaction cleanup registered after their teardown phases have drained.
- [x] Verify late obligations remain attached without inline execution and are discharged exactly once by a subsequent `EvaluationContext.Close`.
- [ ] Execute focused lifecycle tests, full Go 1.23 Linux/Windows suites, race, and vet with readable runner logs.

## 2026-12-08 — Late Clone, Variant, and Persistent LValue cleanup registration

- [x] Cover Variant cleanup obligations registered after the Variant teardown phase has drained.
- [x] Cover Persistent LValue cleanup obligations registered after the LValue teardown phase has drained.
- [x] Cover partial Automation clone rollback retained as PendingObjectReferenceCleanup and retried by a subsequent Close.
- [ ] Execute focused lifecycle tests, full Go 1.23 Linux/Windows suites, race, vet, and gofmt verification with readable runner logs.

## 2026-12-08 — Recursive Class_Terminate generations

- [x] Cover Class_Terminate creating a new instance during context teardown.
- [x] Cover the newly created instance creating another generation during the next Close retry.
- [x] Assert fresh snapshots, exact-once termination, retained live-instance registry, and final closure across three attempts.
- [ ] Exercise spawn-plus-error/panic paths and verify disposal retries do not repeat successful termination side effects.
- [ ] Audit Static-local creation/reset during Class_Terminate; execute focused/full Linux and Windows tests, race, vet, and gofmt.

## 2026-12-08 — Class_Terminate spawn-and-error path

- [x] Cover construction of a child instance immediately before Class_Terminate returns an error.
- [x] Assert preservation of the original error and retention of both original and child instances.
- [x] Assert retry does not repeat the spawn callback or the child's successful termination.
- [ ] Add panic-after-spawn coverage and test partially mutated Static locals across failed termination/retry.
- [ ] Execute focused/full Linux and Windows tests, race, vet, and gofmt with actual CI runners.

## 2026-12-08 — Class_Terminate panic-after-spawn path

- [x] Cover a Class_Terminate callback that creates a child instance and then panics.
- [x] Assert original panic payload preservation, retention of original and child instances, and retry completion without duplicate child creation.
- [x] Add the missing errors import required by the returned-error regression in the same test file.
- [ ] Test Static-local mutation/reset during Class_Terminate and cleanup failure after successful termination.
- [ ] Execute focused/full Linux and Windows tests, race, vet, and gofmt with actual CI runners.

## 2026-12-08 — Static environment created during Class_Terminate

- [x] Cover first-time method-level Static environment creation from Class_Terminate.
- [x] Inject a transient owned-reference Release failure during disposal of that environment.
- [x] Assert retained Static environment, retryable instance state, exactly-once termination, and exactly-once successful reference release.
- [ ] Cover Static creation followed by a returned error or panic, then audit cross-references between module Static and class-instance Static environments.
- [ ] Execute focused/full Linux and Windows tests, race, vet, and gofmt on actual runners.

## 2026-12-08 — module Static alias-safe reset

- [x] Make per-module Static reset deterministic by sorting procedure keys.
- [x] Make all-module Static reset deterministic by sorting module names and procedure keys.
- [x] Close shared Environment pointers once per reset pass and preserve every alias when cleanup fails.
- [x] Add regression tests for successful shared cleanup and failed cross-module shared cleanup with retry.
- [ ] Test reentrant reset callbacks and actual VBA object references crossing module and class Static storage.
- [ ] Run focused/full tests, gofmt, race, vet, and Windows native Automation on allocated CI runners.

## 2026-12-08 — cross-module Static alias reset

- [x] Remove all registered module Static aliases when one shared Environment is successfully closed by per-module reset.
- [x] Preserve aliases across modules when cleanup fails, allowing retry through another module.
- [x] Add regression tests for successful cleanup and cross-module failure/retry.
- [ ] Decide whether cross-registry Environment aliasing should be validated at registration time.
- [ ] Cover standalone procedure Static aliases and real VBA object references between module Static and class-instance Static storage.
- [ ] Run focused/full tests, gofmt, race, vet, and Windows native Automation on allocated CI runners.

## 2026-12-08 — Static reset reentrancy

- [x] Reject nested module Static reset calls made from Host Release callbacks while an outer reset is mutating registries.
- [x] Share one guard across per-module and all-module reset APIs; release it on every return path.
- [x] Add regression coverage for reentrant ResetAll from Environment-owned object Close.
- [ ] Cover reentrant EvaluationContext.Close attempts and interactions with teardown.
- [ ] Cover alias relationships among module Static, standalone procedure Static, and class-instance Static registries.
- [ ] Add VBA-level cross-scope object graph tests and run the Go/Windows CI suites on allocated runners.



## 2026-12-08 — Default-member assignment completion and remaining binding gaps

- [x] Wire positional Host default-member l-values into parsed Let/Set execution when no registered TypeLib default-property binding applies.
- [x] Preserve outcome-aware default-member Set commit state and reject `committed=false, err=nil` as an ambiguous result.
- [x] Add parsed Let/Set regressions, including post-publication errors and the contradictory no-commit/no-error result.
- [x] Add an outcome-aware default-member Property Let contract and route committed post-publication errors through the shared assignment-committed marker.
- [x] Add parsed default-member Let regressions for committed-error propagation and contradictory uncommitted/no-error outcomes.
- [ ] Add end-to-end multi-target ReDim/Erase compensation regressions for default-member Let adapters, if the grammar exposes those targets as supported l-values.
- [x] Preserve named arguments end-to-end for Host default-member Get/Let/Set; define the matching named invoker/writer capability contracts and public adapter bridge.
- [ ] Define ByRef index-argument behavior for default-member l-values; ensure argument capture is single-evaluation and write-back targets the original caller storage.
- [ ] Execute focused default-member tests and full Go 1.23 Linux/Windows suites on runners with actual steps and logs.


## 2026-12-08 — Outcome-aware default-member Property Let

- [x] Add the backward-compatible optional `DefaultMemberLetWriterWithOutcome` capability.
- [x] Prefer the outcome-aware capability in positional default-member l-value writes while retaining the legacy writer fallback.
- [x] Mark post-publication errors as committed so the existing assignment/transaction layer can compensate the target.
- [x] Reject the contradictory `committed=false, err=nil` result.
- [x] Add parsed VBA regressions for committed-error propagation and no-commit/no-error rejection.
- [ ] Add end-to-end ReDim/Erase compensation coverage for default-member Let l-values where supported by the grammar.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites on runners with readable steps and logs.


## 2026-12-08 — Named default-member arguments (P10-2)

- [x] Add named default-member Get/Let/Set Runtime capability contracts, including optional Set outcome reporting.
- [x] Route named default-member LValues through named argument snapshots while preserving source order and argument names.
- [x] Support named default-member invocation in ordinary expression evaluation, not only assignment targets.
- [x] Bridge named default-member Get/Let/Set through the public `govba.HostObject` adapter.
- [x] Add parsed interpreter regressions for named default Get/Let/Set and ordinary named invocation; add public adapter bridge regression coverage.
- [ ] Add ByRef index-argument reference capture and write-back semantics; this remains the next distinct workstream.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites with readable runner steps and logs.


## 2026-12-08 — Default-member ByRef index references (P10-3, first slice)

- [x] Add an optional Runtime invocation capability that carries named or positional default-member arguments together with caller references.
- [x] Capture simple identifier index arguments as live caller-cell references without evaluating the expression twice; keep constants and compound expressions value-only.
- [x] Forward references through positional and named default-member invocation, and through positional/named default-member getter l-values.
- [x] Bridge references through the public HostObject adapter and apply Host-returned updated argument values without overwriting direct writes made through the reference.
- [x] Add interpreter and public adapter regressions for positional/named reference forwarding, direct reference writes, and returned-value writeback.
- [ ] Extend capture to member, array-element, and nested assignable expressions with one-time receiver/index evaluation and stable storage identity.
- [ ] Add reference-aware default-member Property Let/Set writer contracts and setter-side ByRef index writeback.
- [ ] Verify aliasing across separately reconstructed proxy cells for the same underlying storage, including duplicate index parameters.
- [ ] Cover declared-type conversion, validation errors, partial writeback semantics, Host callback failures, and cleanup/lease behavior.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites with readable runner steps and logs.


## 2026-12-08 — Indexed Property default-parameter parity (P10-3)

- [x] Validate indexed Property Get/Let/Set index parameter names, types, passing modes, Optional/ParamArray/array flags, dimension counts, and default-presence parity before exposing a writable ByRef LValue.
- [x] Validate the trailing Property Let/Set value parameter type against the Property Get return type.
- [x] Add regression cases for matching signatures and the implemented mismatch categories.
- [x] Define and implement a side-effect-free structural comparison policy for Optional default expressions; compare AST structure while ignoring source spans/line metadata and never evaluate defaults during accessor-family validation.
- [x] Add regressions for matching and differing Optional identifier defaults, including distinct source line metadata to prove source locations do not affect structural parity.
- [x] Add parsed VBA coverage proving invalid accessor families are rejected before index-expression evaluation; preflight accessor signatures and index arity before evaluating positional or named arguments.
- [ ] Execute focused tests, full Go 1.23 Linux/Windows suites, race, vet, and gofmt on runners with readable logs.

- [x] Add explicit With-block implicit-receiver and named-argument preflight regressions; verify positional and named calls are rejected before evaluating side-effecting index expressions.

- [x] Add positive-path regressions proving valid indexed Property Get/Let calls accept positional and named arguments through explicit and implicit With receivers.

- [x] Add a side-effecting dispatch counter regression proving valid positional indexed Property Get/Put index expressions execute exactly once in left-to-right source order.

- [x] Extend exact-once and source-order evaluation coverage to named indexed Property arguments and With-block receivers, including deliberately reversed named-argument source order.
- [ ] Cover Optional/defaulted indexes and verify source-order semantics across omitted arguments.


## 2026-12-08 — External indexed Property ByRef error handling

- [ ] Execute the expanded source-level integration test for external indexed Property ByRef forwarding under `On Error Resume Next`, including both Get and Put failures, on Linux and Windows Go 1.23 runners with readable logs.
- [ ] Cover Optional/defaulted external indexed Property arguments, including omitted index positions and source-order evaluation.
- [ ] Design and implement chained external receiver ByRef forwarding without evaluating receiver expressions more than once; preserve value-only semantics when no assignable indexed Property can be resolved.
- [ ] Verify that failed Get never invokes Put, failed Put preserves the original error, and Resume Next resumes at the correct following statement with Err populated.


## 2026-12-08 — Optional/defaulted indexed Property argument evaluation

- [x] Extend the indexed Property evaluation-order regression with matching Optional `layer` parameters and a default value on Get and Let signatures.
- [x] Omit the Optional index in positional and named calls, including explicit and With receivers; assert the Host receives the default value for both Get and Put.
- [ ] Cover omitted middle Optional arguments followed by later named arguments and verify both source-order evaluation and final parameter-slot mapping.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites with readable runner logs.


## 2026-12-08 — omitted middle Optional external argument

- [x] Add a registered external method regression for a required / Optional-defaulted / required signature.
- [x] Verify `obj.Probe(11, last:=33)` preserves the omitted middle argument as Missing with default 17 and maps the later named argument into the correct signature slot.
- [ ] Extend omitted-middle Optional mapping to indexed Property Get/Let/Set signatures.
- [ ] Verify named index expressions preserve source evaluation order while Automation arguments are arranged in signature order.
- [ ] Obtain readable CI logs and execute focused/full Go 1.23 tests on Linux and Windows.


## 2026-12-08 — indexed Property Optional middle slot

- [x] Add registered Automation indexed Property Get/Put coverage for a required / Optional-defaulted / required index signature.
- [x] Verify omitted middle Optional index is retained as Missing with default 17 for both Get and Put.
- [x] Verify named index expressions evaluate exactly once in source order even though dispatch arguments are emitted in type-library signature order.
- [x] Verify Property Put RHS and Property Get return value.
- [ ] Add equivalent Optional middle index coverage for Property Set / PutRef.
- [ ] Cover nested receiver chains and ByRef alias identity without receiver re-evaluation.
- [ ] Obtain readable CI logs and execute focused/full Go 1.23 tests on Linux and Windows.


## 2026-12-08 — indexed PropertyPutRef dispatch metadata

- [x] Add external dispatch request-builder coverage for indexed PropertyPutRef with an omitted middle Optional index.
- [x] Verify Missing/default metadata and final object assignment slot identity/PropertyPutRef value-slot marker.
- [ ] Add interpreter-to-adapter end-to-end Property Set / PutRef coverage with Optional index slots.
- [ ] Verify nested receiver chains evaluate exactly once while preserving lvalue/ByRef identity.


## 2026-12-08 — imported indexed PropertyPutRef fixture

- [x] Import an Office-style Type Library descriptor for indexed PropertyPutRef with an omitted middle Optional index and an object assignment value.
- [x] Verify imported metadata reaches the runtime request without losing identity, declaration order, Missing/default state, PropertyPutRef kind, or object identity.
- [ ] Add full interpreter expression-to-adapter dispatch coverage for indexed external PropertyPutRef.
- [ ] Verify nested receiver chains evaluate exactly once and retain ByRef/lvalue identity.


## 2026-12-08 — interpreter-level indexed PropertyPutRef

- [x] Execute VBA indexed Property Set against a registered external member binding.
- [x] Verify named indices, omitted middle Optional slot, declaration-order Dispatch slots, PropertyPutRef, and object identity.
- [ ] Verify nested receiver chains evaluate exactly once when resolving external indexed property lvalues.
- [ ] Verify ByRef alias identity is preserved through nested external property/index chains.


## 2026-12-08 — nested receiver evaluation guard

- [x] Add interpreter regression for a two-level nested Host receiver ending in external PropertyPutRef.
- [x] Assert each intermediate getter is evaluated exactly once.
- [x] Assert one PropertyPutRef request and assigned object identity preservation.
- [ ] Execute focused and full Go test suites on a functioning runner.


## 2026-12-08 — nested external receiver failure boundary

- [x] Add a parsed VBA regression where an intermediate nested Host member getter fails while resolving an external indexed Property Set target.
- [x] Verify each receiver getter is evaluated exactly once before the original error is propagated.
- [x] Verify a failed receiver resolution never reaches the external PropertyPutRef dispatcher.
- [ ] Add nested external receiver ByRef alias identity coverage for member and array-element l-values.
- [ ] Execute focused interpreter tests and the full Go 1.23 Linux/Windows suites on runners with actual steps and logs.


## 2026-12-08 — nested external indexed Property ByRef receiver identity

- [x] Add parsed-source coverage forwarding a nested Host member's external indexed Property Get as a ByRef argument to a Host default member.
- [x] Assert each explicit nested receiver occurrence is evaluated once; ByRef capture/write-back must not re-evaluate the indexed property's receiver.
- [x] Assert the indexed Property Get and Property Put use the same evaluated index vector and the Host mutation is written back to that location.
- [ ] Extend the same invariant to array-element and UDT-field receivers, including duplicate aliases through separately reconstructed l-value proxies.
- [ ] Execute focused Host ByRef tests and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — nested Host receiver alias identity

- [x] Cover two separately reconstructed external indexed-property l-values reached through a nested Host member receiver and passed to the same external ByRef method.
- [x] Verify reordered named index arguments resolve to one storage identity and preserve alias-visible writes.
- [x] Verify the nested receiver getter runs exactly once per explicit source occurrence, not again during ByRef write-back.
- [ ] Extend identity coverage to a mixed chain combining Host member, UDT field, and array element in one l-value.
- [ ] Execute focused Host member tests and the full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — mixed Host / UDT / array ByRef chain

- [x] Add a regression for one l-value crossing a Host member receiver, a Host-exposed UDT value, a UDT array field, an array element, and nested UDT scalar fields.
- [x] Pass the same nested scalar location twice as ByRef and verify both aliases observe each other's writes.
- [x] Verify Host receiver and member getters execute only once per explicit source occurrence and that the updated UDT is committed once through the Host setter.
- [ ] Extend the same chain to multidimensional array fields and an external indexed property at the outer or inner boundary.
- [ ] Run focused and full Go 1.23 test suites on functioning GitHub Actions runners.


## 2026-12-08 — multidimensional Host-exposed UDT array ByRef chain

- [x] Extend the mixed Host/UDT/array chain to a two-dimensional UDT array field.
- [x] Use non-zero and negative lower bounds and verify the exact element location survives duplicate ByRef aliasing.
- [x] Verify receiver/member getter counts and one Host UDT write-back.
- [ ] Add an external indexed Property boundary to the same mixed storage chain.
- [ ] Validate focused and full Go 1.23 tests when GitHub Actions runners become available.


## 2026-12-08 — mixed Host/UDT ByRef regression review

- [x] Review duplicate-alias arithmetic against the existing nested UDT array ByRef regression.
- [x] Correct both mixed Host/UDT tests to expect 6: the second alias observes the first alias's committed value before evaluating `first + second`.
- [x] Remove an unused local declaration that would cause a Go compile error.
- [ ] Execute the focused tests and full Go 1.23 suites on functioning Linux and Windows runners.


## 2026-12-08 — indexed external Property over nested UDT ByRef storage

- [x] Add an Automation indexed Property Get/Put fixture whose Get returns a UDT value.
- [x] Pass the same nested UDT scalar field from two separately evaluated indexed-property expressions as ByRef arguments.
- [x] Verify Host receiver evaluation, indexed Property Get/Put counts, and the final nested UDT field value.
- [ ] Validate the regression on functioning Linux and Windows Go 1.23 runners; investigate any semantic mismatch rather than weakening alias assertions.


## 2026-12-08 — indexed Property Put failure through nested UDT ByRef

- [x] Add a failing Automation indexed Property Put fixture for a Property Get-returned UDT.
- [x] Trigger the failure while writing through a nested UDT scalar passed as ByRef.
- [x] Verify the original Automation error reaches `Err.Number` under `On Error Resume Next`.
- [x] Verify no retry/second Put occurs, the stored UDT remains unchanged, subsequent VBA statements execute, and call/execution stacks are restored.
- [ ] Run the focused regression and full Go 1.23 suites on functioning Linux and Windows runners.


## 2026-12-08 — multi-frame indexed UDT ByRef forwarding

- [x] Extend the indexed external Property → UDT nested-field alias regression with two intermediate VBA procedures.
- [x] Declare every forwarding parameter ByRef and forward both aliases through two procedure frames before mutation.
- [x] Retain the assertions for receiver/Get/Put counts and shared final value, ensuring forwarding does not reconstruct or detach the l-value.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — recursive external indexed UDT ByRef forwarding

- [x] Change the nested external indexed Property → UDT field alias regression to recurse through three activations of the forwarding procedure.
- [x] Keep both aliases ByRef across every recursive frame and forward them into a separate intermediate procedure before mutation.
- [x] Preserve dispatch-count and final shared-value assertions to detect receiver reevaluation or alias detachment.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — Fencing epoch publication contract

- [x] Allow a newly acquired higher fencing epoch to be published monotonically by Memory and WAL registries.
- [x] Keep same-epoch publication idempotent and reject stale lower epochs.
- [x] Require exact equality with the published epoch for fenced state transitions in Memory and WAL implementations.
- [x] Extend shared registry conformance coverage for idempotent publication and stale publication.
- [ ] Run focused fencing conformance tests and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — Lease-fenced commit decision recovery

- [x] Add a lease-aware recovery entry point while preserving the existing API.
- [x] Publish the lease fencing epoch before Host recovery and use exact-epoch transitions throughout.
- [x] Avoid epoch allocation for already committed operations.
- [x] Cover success, stale-owner rejection, terminal retries, publisher failure, and lease release.
- [ ] Run focused tests and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — WAL recovery owner handoff

- [x] Cover two independent WAL registry handles sharing one journal during recovery.
- [x] Exercise epoch-1 delayed owner versus epoch-2 successor and assert stale transition rejection.
- [x] Assert final durable result and lease high-water epoch remain owned by epoch 2.
- [ ] Execute focused handoff test and complete Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-08 — Host-boundary fencing for commit recovery

- [x] Pass lease token and epoch into the recovery Host publisher contract.
- [x] Require active lease validation and durable lease high-water lookup before Host publication.
- [x] Verify delayed stale-owner Host publication is rejected after owner handoff.
- [ ] Run focused recovery lease tests and full Go 1.23 Linux/Windows suites.


## 2026-12-08 — fenced Host adapter contract

- [x] Separate lease-backed fenced adapter requirements from the legacy unfenced adapter interface.
- [x] Add stale-epoch rejection and same-epoch idempotency contract regressions.
- [ ] Validate the contract against concrete Office/Host adapters when integration implementations are introduced.
- [ ] Run focused and full Go test suites on functioning CI runners.


## 2026-12-08 — mutation/receipt handoff regressions

- [x] Verify delayed epoch-1 Host mutation is rejected after epoch 2 has been accepted.
- [x] Verify delayed epoch-1 receipt publication is rejected when it starts after epoch-2 lease acquisition.
- [ ] Design cross-store serialization if receipt publication itself must be linearizable with lease acquisition; current preflight validation does not close that TOCTOU window.
- [ ] Run focused and full Go suites on functioning CI runners.


## 2026-12-08 — receipt handoff race convergence

- [x] Inject handoff between lease validation and receipt journal publication.
- [x] Verify a stale Applying receipt can be upgraded by the successor, followed by fresh Host observation and Epoch-2 application.
- [ ] Decide whether future requirements justify a cross-store atomic/linearizable receipt publication primitive; current design instead treats receipts as recoverable progress metadata.
- [ ] Execute focused and full Go test suites on functioning CI runners.


## 2026-12-08 — Host-effect / receipt crash-window recovery

- [x] Add file-journal reopen test for crash after Host side effect and before Applied receipt.
- [x] Verify successor re-observes Host state and completes receipt without replaying the effect.
- [ ] Add restart tests for earlier crash points (before Host apply and ambiguous/unknown Host outcome) and for manifest/WAL/receipt reconstruction together.
- [ ] Run focused and full Go suites on functioning CI runners.


## 2026-12-08 — Recovery before Host effect and Conflict terminality

- [x] Cover crash after Applying receipt but before Host apply; successor performs one fenced effect.
- [x] Cover terminal Conflict across lease handoff; successor must not silently clear it or write Host state.
- [x] Document terminal Conflict as fail-closed pending explicit repair workflow.
- [ ] Add combined WAL + manifest + receipt restart/reconstruction tests.
- [ ] Run focused and full Go suites on functioning runners.


## 2026-12-08 — UDT array element receiver in Host default-member ByRef

- [x] Resolve a visible UDT array element used as a member receiver as one stable l-value when capturing Host default-member ByRef arguments.
- [x] Add a source-level regression proving `obj(records(0).Value)` forwards a live reference and mutates the original UDT array element.
- [ ] Execute the focused interpreter regression and full Go 1.23 Linux/Windows suites on functioning runners; inspect formatting, test, and vet results.
- [ ] Extend coverage to multidimensional UDT array receivers, nested array fields, and receiver replacement during Host dispatch.


## 2026-12-09 — Nested UDT array-field element as Host default-member ByRef argument

- [x] Add regression for `obj(records(0).Items(0))`, where the indexed member call is received through an array-element UDT receiver.
- [x] Assert Host receives a live argument reference and mutation reaches the nested array element.
- [ ] Run focused test and full Go 1.23 Linux/Windows suites; verify gofmt, race, and vet on functioning CI.
- [ ] Extend to multidimensional nested array fields and replacement/Erase during argument evaluation.


## 2026-12-09 — Multidimensional nested UDT array ByRef

- [x] Add Host default-member ByRef coverage for a two-dimensional UDT array containing a dynamic array field.
- [x] Exercise non-zero and negative lower bounds (`records(2, 0).Items(-2)`) and assert the parent bounds survive the write.
- [ ] Execute focused and full Go suites; validate syntax and runtime behavior on a functioning runner.
- [ ] Add receiver replacement and erase/reallocation during Host argument evaluation, including stale-reference detection.


## 2026-12-09 — Host default-member ByRef across nested array replacement

- [x] Add a regression where the first Host default-member argument captures `records(0).Items(0)` by reference.
- [x] Make a later argument `Erase` and `ReDim` the same nested field before Host dispatch.
- [x] Assert the captured reference follows the replacement storage and Host mutation updates the rebuilt array element.
- [ ] Execute focused and full Go suites on functioning CI; verify no stale-storage write or runtime panic.
- [ ] Extend to parent UDT element replacement and Host failure after partial reference writes.


## 2026-12-09 — Host ByRef across parent UDT array-element replacement

- [x] Add regression capturing `records(0).Value` before a later argument assigns a replacement UDT to `records(0)`.
- [x] Assert Host's write through the captured reference reaches the replacement UDT field.
- [ ] Execute the focused regression and full interpreter suite; validate UDT ByRef assignment and argument evaluation order on CI.
- [ ] Add partial multi-reference Host write followed by failure, and document the adapter's partial-effect contract.


## 2026-12-09 — Host ByRef partial effects when callback fails

- [x] Add a Host default-member regression that writes the first ByRef argument and then returns a typed HostError.
- [x] Assert the first write remains visible, later arguments remain untouched, and the original VBA error number/description/source/help metadata survives mapping.
- [ ] Execute the focused test and the complete Go test matrix on a functioning runner.
- [ ] Define an explicit opt-in transactional Host callback contract for adapters that require atomic multi-location updates; do not imply ordinary callback writes can be rolled back.


## 2026-12-09 — VBA error-handler continuation after partial Host ByRef failure

- [x] Add `On Error Resume Next` coverage around a Host callback that writes one ByRef target and fails before the next.
- [x] Assert execution resumes at the following VBA statement, the committed first write remains visible, and the untouched second argument can still be modified by subsequent VBA code.
- [x] Assert `Err.Number`, `Err.Description`, and `Err.Source` preserve the original Host error metadata after continuation.
- [ ] Execute focused regressions and the complete Go test matrix on a functioning runner.
- [ ] Extend the same scenario to `On Error GoTo` plus `Resume Next`, including preservation of the primary error when handler code itself fails.


## 2026-12-09 — GoTo handler recovery after partial Host default-member failure

- [x] Add a Host default-member regression that writes one ByRef argument and then raises a typed HostError.
- [x] Handle the error through `On Error GoTo`, capture `Err.Number`, `Err.Description`, and `Err.Source` inside the handler, and continue with `Resume Next`.
- [x] Assert the first Host write remains visible, the second argument is updated by the resumed VBA statement, and the handler is no longer active after recovery.
- [ ] Execute focused tests and the full interpreter/runtime suites on a functioning Go runner.
- [ ] Add a dedicated nested-handler case for a second failure raised inside the active handler and specify which error metadata is observable at the caller boundary.


## 2026-12-09 — second failure inside active Host ByRef error handler

- [x] Add a partial Host ByRef callback failure that enters an `On Error GoTo` handler.
- [x] Capture the primary Host Err number, description, and source before raising a second error inside the active handler.
- [x] Assert the second error escapes without recursive handler entry, while the first partial Host write and captured primary Err metadata remain observable.
- [ ] Execute the focused regression and full Go 1.23 Linux/Windows suites on functioning runners; verify gofmt, race, and vet.



## 2026-12-09 — caller recovery from nested Host handler failure

- [x] Add a Host default-member ByRef failure that is handled by a callee-local `On Error GoTo` handler.
- [x] Raise a second typed VBA error inside that handler and verify it propagates to the caller's independent handler.
- [x] Verify the caller resumes after the failed procedure call, the first partial Host write remains visible, the second argument is unchanged, and the secondary Err metadata is preserved.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites on functioning runners; verify gofmt, race, and vet.



## 2026-12-09 — Session-wide Host ByRef recovery API

- [x] Add context-level retry over all registered class-instance compensation queues.
- [x] Aggregate failures while continuing to attempt later instances in registration order.
- [x] Permit recovery after failed context teardown while still rejecting execution-time, reentrant-Close, and completed-context calls.
- [x] Expose context recovery stats and retry through the public Session API.
- [x] Add interpreter and public API regression tests.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites, gofmt, race, and vet on functioning runners.



## 2026-12-09 — Public Session teardown lifecycle

- [x] Expose idempotent `Session.Close` as the public resource teardown boundary.
- [x] Expose `ErrSessionClosed` for errors.Is-compatible lifecycle checks.
- [x] Add regression coverage for repeated Close and rejected post-close operations.
- [ ] Add failure-injection coverage proving failed Host cleanup retains a retryable Session and a subsequent Close completes teardown.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites, gofmt, race, and vet on functioning runners.



## 2026-12-09 — End-to-end retryable Session teardown

- [x] Inject repeated Host lease-release failures across invocation unwind and the first Close attempt.
- [x] Assert the failed Close retains the Host lease and keeps the context sealed but retryable.
- [x] Assert new module registration is rejected while teardown is pending.
- [x] Assert a later Close retries only the outstanding lease and completes teardown.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites, gofmt, race, and vet on functioning runners.



## 2026-12-09 — Class_Terminate cleanup ownership handoff

- [x] Test cleanup obligations transferred by Class_Terminate after the initial cleanup queues have been drained.
- [x] Verify newly registered cleanup prevents premature context closure.
- [x] Inject a release failure on the next Close and verify the cleanup remains retryable.
- [x] Verify Class_Terminate executes once while cleanup is retried independently.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites, gofmt, race, and vet on functioning runners.



## 2026-12-09 — Class disposal and ByRef recovery barrier

- [x] Verify Dispose refuses to destroy an instance while Host ByRef compensation remains pending.
- [x] Verify fields and disposed state remain intact while recovery is outstanding.
- [x] Retry a stable task ID and verify the original Host value is restored.
- [x] Verify Dispose completes after the recovery queue is empty.
- [ ] Execute focused and full Go 1.23 Linux/Windows suites, gofmt, race, and vet on functioning runners.



## 2026-12-09 — Active ByRef recovery / Dispose race

- [x] Hold a Host ByRef restore callback in flight using a deterministic synchronization barrier.
- [x] Assert concurrent Dispose returns the recovery-in-progress sentinel without releasing Class fields.
- [x] Resume recovery, verify Host restoration, and then dispose successfully.
- [ ] Run focused and race-enabled interpreter tests on a functioning Go runner.



## 2026-12-09 — Shared Host reference ownership across Class instances

- [x] Retain one shared Host object in two independent Class field environments.
- [x] Inject a release failure for one owner and ensure the other owner remains unaffected.
- [x] Release the second owner's independent lease while the first remains retryable.
- [x] Retry the failed owner and assert each acquired Host reference is successfully released exactly once.
- [ ] Validate with focused interpreter tests and race-enabled suite on a functioning runner.


## 2026-12-09 — Alias graph compatibility coverage

- [x] Add same-library Alias-cycle rejection coverage.
- [x] Add a compatibility regression proving an Alias to an intrinsic Automation type (for example, `Long`) remains accepted.
- [ ] Run focused and full Go tests with actionable CI output.

## 2026-12-09 — Qualified interface inheritance

- [x] Permit Interface and Dispatch declarations to identify an external base Type Library, subject to the declaring library's References list.
- [x] Resolve qualified base interfaces to canonical identities during registration.
- [x] Reuse the canonical inheritance graph validator to reject cross-library inheritance cycles atomically.
- [ ] Obtain focused/full test results from a CI run with actionable logs.

## 2026-12-09 — Inherited member identity coverage

- [x] Add direct interpreter-level regression coverage proving a derived external interface resolves a member from its qualified base interface by canonical identity.
- [x] Verify a same-named member registered under an unrelated library identity is not selected.
- [x] Verify an unknown explicit canonical host identity never falls back to the legacy name index.
- [ ] Obtain actionable CI results for the new tests.

## 2026-12-09 — CoClass member lookup and default-member dispatch

- [x] Cover identity-based CoClass traversal with the default interface preceding additional implemented interfaces.
- [x] Cover Property Get, Property Put, and Property PutRef lookup as distinct invocation kinds on one canonical interface identity.
- [ ] Add inherited default-member lookup through the CoClass default interface and its base-interface chain.
- [ ] Define and test ambiguity behavior when multiple additional interfaces expose competing default members.
- [ ] Exercise the selected default member through actual implicit/default-member dispatch, not only registry lookup.
- [ ] Run focused and full Go tests on Linux and Windows with actionable CI logs.

## 2026-12-09 — P10-14 Static cleanup dependency matrix

- [x] Add a failure-injection regression for module procedure Static environment cleanup.
- [x] Verify failed Static child cleanup retains the Static registry entry and all module/project ancestors.
- [x] Verify retry closes the Static child before releasing its parent environments.
- [ ] Cover context-level procedure Static environments with the same dependency assertions.
- [ ] Cover cleanup callbacks that register fresh obligations during Static reset and ensure remaining scopes are retained.
- [ ] Add focused reentrancy/retry ordering coverage for clone, Variant, frame, and persistent l-value cleanup queues.
- [ ] Run focused and full Go 1.23 Linux/Windows suites on functioning runners.


## 2026-12-09 — P10-14 Static cleanup dependency matrix follow-up

- [x] Cover context-level procedure Static environments with parent-preservation assertions.
- [x] Cover a module Static release callback that registers a new Host cleanup obligation during teardown.
- [x] Verify the Static reset stops before releasing subsequent scopes and retries newly registered Host work before continuing on the next Close.
- [ ] Cover the same callback-handoff behavior for context-level Static environments.
- [ ] Verify deterministic teardown order across multiple module Static registries when callbacks fail or enqueue new work.
- [ ] Audit cross-phase reentrancy: a later cleanup phase registering work into an already-drained earlier phase must leave the context retryable without releasing dependent parents.
- [ ] Run focused and full Go 1.23 Linux/Windows suites with actionable logs.


## 2026-12-09 — P10-15 cross-phase cleanup handoff

- [x] Cover Variant cleanup callback registering a Host cleanup obligation after the Host phase has drained.
- [x] Assert the project environment and context remain open until the newly registered Host cleanup is retried.
- [x] Cover context-level Static release registering new Host cleanup work.
- [x] Assert Context Static storage can finish its own release while the dependent project environment remains available until Host cleanup completes.
- [ ] Cover Enumerator and Transaction cleanup callbacks that register work in earlier phases.
- [ ] Cover Clone cleanup callbacks registering Host/Enumerator/Transaction work and verify no later dependent phase runs.
- [ ] Cover Frame and persistent LValue cleanup callbacks registering earlier-phase work.
- [ ] Consider replacing repeated queue-length gates with an explicit teardown phase/dependency epoch if tests expose gaps.
- [ ] Run focused and full Go 1.23 Linux/Windows suites with actionable logs.


## 2026-12-09 — P10-15 Enumerator/Transaction callback handoff

- [x] Cover Enumerator cleanup callback registering new Host Lease work after the Host phase drained.
- [x] Cover rejected Host transaction cleanup callback registering new Host Lease work.
- [x] Verify both callbacks preserve the project environment and context until the next Close drains Host work.
- [ ] Cover Clone cleanup callbacks registering Host/Enumerator/Transaction work.
- [ ] Cover Frame and persistent LValue cleanup callbacks registering earlier-phase work.
- [ ] Obtain actionable Go 1.23 Linux/Windows test results.

 
## 2026-12-09 — P10-15 Class_Terminate callback handoff

- [x] Cover Class_Terminate registering new Host Lease cleanup after the initial Host phase.
- [x] Stop teardown before file, Clone, Variant, Frame, LValue, and Static phases when Class_Terminate creates earlier-phase work.
- [x] Verify the disposed Class instance is not terminated twice and pending Variant cleanup remains retryable.
- [ ] Cover Clone cleanup callbacks registering Host/Enumerator/Transaction work.
- [ ] Cover Frame and persistent LValue cleanup callbacks registering earlier-phase work.
- [ ] Obtain actionable Go 1.23 Linux/Windows test results.

 
## 2026-12-09 — P10-15 Clone rollback callback handoff

- [x] Exercise the real partial `CloneOwnedObjectReferences` rollback path and capture its `PendingObjectReferenceCleanup` retry handle.
- [x] Make the failed Clone Release callback register a new Host Lease cleanup obligation during context teardown.
- [x] Verify the first Close preserves both obligations and the project environment; the next Close drains Host before retrying Clone Release.
- [ ] Cover Clone cleanup callbacks registering Enumerator and Transaction work.
- [ ] Cover Frame and persistent LValue cleanup callbacks registering earlier-phase work.
- [ ] Obtain actionable Go 1.23 Linux/Windows test results.


## 2026-12-09 — P10-15 cleanup callback matrix completion

- [x] Cover Clone rollback cleanup callback registering Host Lease work.
- [x] Cover Clone rollback cleanup callback registering Enumerator cleanup.
- [x] Cover Clone rollback cleanup callback registering Transaction cleanup.
- [x] Cover Frame cleanup callback registering Host Lease work and preserving the Project parent.
- [x] Cover persistent LValue cleanup callback registering Host Lease work and preserving the Project parent.
- [ ] Audit repeated phase gates and error classification; consolidate only where the dependency rule remains explicit.
- [ ] Obtain actionable Go 1.23 Linux/Windows test results.


## 2026-12-09 — P10-15 cleanup phase dependency audit

- [x] Centralize earlier-phase queue predicates for Clone, Variant, Frame, and persistent LValue boundaries.
- [x] Keep current-phase queues out of their own prerequisite predicate.
- [x] Verify dependency truth table for Host, Enumerator, Transaction, Clone, Variant, Frame, and LValue queues.
- [x] Make dependency predicates nil-safe.
- [ ] Audit CloseAllFiles, Environment.Close, and Class_Terminate error propagation for hidden cleanup handoffs.
- [x] Verify child-scope Close never releases a borrowed ByRef alias owned by its parent; owner cleanup occurs exactly once at the declaring scope.
- [x] Verify multi-level ByRef alias forwarding preserves original storage ownership through leaf-to-root Environment teardown.
- [ ] Obtain actionable Go 1.23 Linux/Windows test results.


## 2026-12-09 — Checked child Environment lifecycle contract

- [x] Verify the checked child-scope constructor rejects a closed parent without returning a partial child.
- [x] Verify the legacy constructor preserves its non-error-returning signature while returning a rejected scope that cannot be used or closed as a live child.
- [x] Verify parent teardown remains pending while a child scope is active and succeeds after the child closes.
- [x] Add concurrent child-registration versus parent-close stress coverage (250 independent lifecycle races).
- [ ] Run focused Environment tests, full Go 1.23 Linux/Windows suites, race, and vet with actionable CI logs.

- [x] Add lock-order/deadlock regression coverage for reentrant child teardown callbacks and leaf-to-root nested scopes.

- [x] Extend child lifecycle tests to concurrent close attempts on sibling scopes, holding both cleanup callbacks open while parent teardown is attempted.

- [x] Reject ByRef alias binding when the target cell's declaring Environment has expired, and reject mutation of a closing/closed alias Environment.
- [x] Verify ByRef binding fails promptly when the destination scope has an active dispatch lease or the target owner is in exclusive teardown.
- [x] Close class-instance procedure Static child Environments before the parent field Environment; make Static teardown ordering deterministic and cover single-pass disposal.


## 2026-12-09 — P11 Host ByRef alias publication and recovery conformance

The current implementation has staged alias snapshots, identity-based grouping, Host recovery leases, retained compensation, and a public retry capability. These pieces are individually covered, but the remaining acceptance gap is end-to-end conformance through a real class Host invocation when multiple VBA ByRef parameters address the same Host storage.

- [x] Add an invocation-level regression that passes two ByRef parameters backed by distinct wrappers with one shared storage identity.
- [x] Assert exactly one Host snapshot/read for the shared location; the second parameter observes the first parameter's staged write before failed commit.
- [x] Inject a publication error after the Host value changes and a failed compensation; assert exactly one recovery obligation is retained for the shared storage identity, not one per alias.
- [x] Retry compensation through the class recovery API and assert the original Host value is restored exactly once and the recovery queue drains.
- [x] Assert both the primary publication error and compensation error remain discoverable with `errors.Is` / `errors.As`.
- [ ] Assert all alias cells retain consistent values and revisions after success, failure, and retry; no stale staged snapshot may be published after its EvaluationContext closes.
- [ ] Run the focused interpreter regression under `go test -race`, then run `gofmt`, `go test ./...`, and `go vet ./...` on Go 1.23 Linux and Windows runners with readable job steps.

Validation boundary: recent Actions failures have exposed no runner steps or actionable logs. Until a runner executes these checks successfully, this workstream remains implemented-but-unverified; no atomicity or race-safety claim is made for arbitrary Host adapters.



## 2026-12-09 — Cleanup error formatter panic containment

- [x] Recover panics from Host-supplied `error.Error()` while producing the stable cleanup diagnostic fallback.
- [x] Reuse the existing regression that verifies token retention, event recording, invariant validity, and successful completion after formatter panic.
- [ ] Run focused cleanup dependency tests and `go test -race`.
- [ ] Obtain actionable Go 1.23 Linux/Windows results for `gofmt`, `go test ./...`, and `go vet ./...`.
- [ ] Audit other cleanup/error formatting panic boundaries for deferred handlers that fail to call `recover()`.


## 2026-12-09 — Host lease diagnostic panic containment

- [x] Snapshot Host lease release errors through a panic-safe formatter before retaining them in cleanup diagnostics.
- [x] Preserve the original Host error for `errors.Is` / `errors.As` through an explicit unwrap chain.
- [x] Make acquisition/release panic error rendering safe when panic values implement a panicking `String()`.
- [x] Add regressions for returned errors with panicking `Error()`, panic values with panicking `String()`, and sentinel discoverability.
- [ ] Run focused Host lease tests and `go test -race`.
- [ ] Obtain readable Go 1.23 Linux/Windows results for `gofmt`, `go test ./...`, and `go vet ./...`.


## 2026-12-09 — Host transaction descriptor panic diagnostics

- [x] Ensure recovered Host descriptor panic values are formatted behind a panic-safe boundary.
- [x] Preserve ordinary panic text while replacing panicking Stringer diagnostics with a stable fallback.
- [x] Add root-package regression tests for both formatting cases.
- [ ] Run focused descriptor adapter tests, `go test -race`, and full Go 1.23 Linux/Windows checks.

## 2026-12-09 — descriptor callback error formatting

- [x] Snapshot Host descriptor callback errors behind a panic-safe diagnostic wrapper.
- [x] Preserve the original error chain with `Unwrap()`.
- [x] Add regression coverage for a panicking `Error()` formatter and `errors.Is` preservation.
- [ ] Obtain actionable CI logs and run focused tests, race tests, and Windows Automation validation.

## 2026-12-09 — transaction terminal callback safety

- [x] Snapshot returned Commit/Rollback/Close errors behind a panic-safe wrapper.
- [x] Convert panics from terminal callbacks into stable errors.
- [x] Classify Commit panic as an unknown publication outcome.
- [x] Add lifecycle regression tests for hostile errors and panic formatters.
- [ ] Run focused tests, full Go 1.23 tests, race tests, and Windows native Automation.

## 2026-12-09 — transaction Begin and data callback isolation

- [x] Apply panic-safe error wrapping to Begin and BeginOperation.
- [x] Apply panic-safe error wrapping to scalar Read and Stage.
- [x] Apply panic-safe error wrapping to array ReadArray and StageArray.
- [x] Preserve partial transaction handles returned alongside Begin errors.
- [x] Add hostile error and panic regression coverage for transaction data callbacks.
- [ ] Obtain actionable CI logs and run focused, race, full Go 1.23, and Windows Automation tests.

## 2026-12-09 — recovery callback safety

- [x] Harden read-only transaction status Lookup against hostile error formatters and panic Stringers.
- [x] Harden transaction Resolve callback with stable error snapshots and cause preservation.
- [x] Harden operation registry Get callback in the public read-only status adapter.
- [x] Add regression tests for Lookup, Resolve, and registry Get hostile errors/panics.
- [ ] Diagnose Actions failures (job metadata is missing steps/logs; artifact list is empty).
- [ ] Execute gofmt, focused tests, full tests, race detector, vet, and Windows Automation in an environment with a real Go toolchain.

## 2026-12-09 — public Host reference callback error handling

- [x] Snapshot hostile returned errors from scalar Host reference Read and Write.
- [x] Snapshot hostile returned errors from scalar versioned ReadWithVersion and CompareAndWrite.
- [x] Snapshot hostile returned errors from array metadata and versioned array snapshot/CompareAndWriteArray.
- [x] Preserve error causes and sentinel matching through Unwrap.
- [x] Keep panic handling for potentially mutating writes in the interpreter's existing compensation path; do not disguise uncertain writes as definite failures.
- [ ] Diagnose GitHub Actions job startup/runtime failures and obtain a functioning local Go toolchain for gofmt, focused tests, full tests, race, vet, and Windows Automation.


## 2026-12-09 — Class Host invocation and context teardown integration

- [x] Add a deterministic integration regression in which a Class Host ByRef invocation owns an active invocation lease and Host argument lease while teardown is requested from a controlled Host Read callback.
- [x] Assert `EvaluationContext.Close` reports `ErrClassInstanceCleanupPending` and `ErrClassInstanceInvocationsInProgress`, leaves the context retryable, and does not dispose the active instance.
- [x] Complete the invocation's staged writeback while the context is closing; inject one Host lease release failure, retain the retry obligation, then retry Close and assert the lease, class instance, and cleanup queue drain exactly once.
- [ ] Run the focused test, `go test ./...`, `go test -race ./...`, `go vet ./...`, and formatting on Go 1.23 Linux and Windows; require readable job steps/logs before marking validation complete.

Implementation: `internal/interpreter/class_host_close_integration_test.go`, commit `fef10304` (test source and assertion correction commits `b60e92f`, `b6bfdfc`). GitHub Actions run `48304812725` failed both Go 1.23 jobs; GitHub returned `steps=null` and `logs_url=null`. No local Go toolchain execution is claimed. Keep validation open until actionable results are available.


## 2026-12-09 — Class Host partial Lease acquisition rollback

- [x] Add a Class Host integration regression where the first ByRef Lease is acquired, the next adapter returns both a partial release handle and an acquisition error, and re-entrant Close is requested during acquisition.
- [x] Inject failure while rolling back the earlier acquired Lease; assert both acquisition and rollback causes remain discoverable and the exact failed cleanup closure is retained by EvaluationContext.
- [x] Assert successful partial cleanup is not repeated, then retry Close and verify the retained Lease is released exactly once and class/context teardown completes.
- [ ] Run focused tests, full Go 1.23 tests, race, vet, formatting, and Windows Native Automation; require readable CI job steps/logs.

Implementation: `internal/interpreter/class_host_partial_acquire_test.go`, commits `38dce32`, `03f7018`, `b4b8006`. Validation is pending; no local Go toolchain result is claimed.


## 2026-12-09 — Class Host alias Lease negotiation

- [x] Add a Class Host regression where two distinct ByRef wrappers share one stable Host storage identity, but only the later wrapper exposes `ArgumentReferenceLease`.
- [x] Assert capability negotiation finds the later lease-capable alias, acquires/releases exactly one Lease for the shared location, and leaves no held Lease.
- [x] Assert alias semantics remain intact: one Host snapshot, one publication, and both returned arguments expose the same final value.
- [ ] Run focused Class Host alias and partial-acquisition tests, full Go 1.23 tests, race, vet, formatting, and Windows Native Automation with actionable CI logs.

Implementation: `internal/interpreter/class_host_alias_lease_negotiation_test.go`, commits `f8cd73c`, `4ae293b`, `85dc1c4`. Validation pending; no test pass is claimed.


## 2026-12-09 — Class Host split Lease / Versioned Array alias capabilities

- [x] Add a Class Host ByRef array integration fixture where the canonical first wrapper provides the invocation Lease and a later alias wrapper provides VersionedArrayArgumentReference.
- [x] Require both wrappers to share stable ByRef identity, ArrayStorageIdentity, and the same non-empty Host transaction identity before combining the capabilities.
- [x] Assert one Lease acquire/release, one versioned snapshot, one CAS publication, zero legacy writes, preserved alias semantics, and matching final array values/bounds for both returned arguments.
- [ ] Run focused Class Host array/lease tests, full Go 1.23 tests, race, vet, formatting, and Windows Native Automation with readable CI diagnostics.

Implementation: `internal/interpreter/class_host_array_cross_capability_alias_test.go`, commits `d51fc0c`, `42ee39f`. Validation pending. Actions run `48306610716` failed in approximately three seconds with no job steps or artifacts; this is not actionable evidence of a test failure.


## 2026-12-09 — Reject split Class Host capabilities across transaction domains

- [x] Add the negative counterpart to the split Lease/Versioned Array alias integration test.
- [x] Give the Lease wrapper and Versioned Array wrapper the same ByRef and array-storage identity but different Host transaction identities.
- [x] Assert ErrUnsupportedArgument is returned before Lease acquisition, versioned snapshot/CAS, legacy reads, or writes.
- [ ] Run focused tests and the full Go 1.23/Linux + Windows validation matrix; CI currently fails before exposing job steps or artifacts.

Implementation: appended to `internal/interpreter/class_host_array_cross_capability_alias_test.go`, commit `a1f556f`. Validation pending.


## 2026-12-09 — Context.Close across active Class Host ByRef transaction

- [x] Add a real Class member invocation regression with aliased Host ByRef arguments and a blocking Host write-back callback.
- [x] Assert Context.Close cannot dispose the Class or release its field Environment while the outer invocation/Host lease is active.
- [x] Assert Host lease release occurs exactly once after write-back resumes and a subsequent Context.Close completes teardown.
- [ ] Run the focused regression, `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23; inspect actionable Linux and Windows CI logs.
- [ ] Add the corresponding blocked lease-release callback scenario, including committed-write reporting and cleanup handoff ordering.


## 2026-12-09 — constructor rollback and nested object cleanup ownership

- [x] Add a real parent/child Class construction case where parent Class_Initialize fails after creating a typed child field.
- [x] Make the child's one-shot Class_Terminate fail during constructor rollback and assert both initialization and cleanup errors remain discoverable.
- [x] Assert the parent remains registered as cleanup owner and a later Context.Close drains it.
- [ ] Execute the focused lifecycle regression, full Go 1.23 test suite, race detector, vet, and Windows Automation with usable CI logs.


## 2026-12-09 — lifecycle panic payload containment

- [x] Cover Class_Initialize panic containment when the panic payload String method panics.
- [x] Cover Class_Terminate panic containment under the same hostile payload.
- [ ] Run focused lifecycle tests, full Go 1.23 suite, race detector, vet, and Windows Automation with downloadable logs.


## 2026-12-09 — Host adapter panic in constructor

- [x] Exercise a registered Host object factory from a real VBA Class_Initialize body.
- [x] Assert adapter panic is converted to ErrClassInitializeFailed and its diagnostic is preserved.
- [x] Assert failed construction rolls back the registered class instance without invoking the factory more than once.
- [ ] Verify focused and full Go 1.23 tests, race detector, vet, and Windows Automation on a runner with accessible logs.


## 2026-12-09 — nested child ownership during later Host factory panic

- [x] Construct and assign a real typed Child before the Parent invokes a failing Host object factory.
- [x] Make Child Class_Terminate fail once and verify constructor rollback retains Parent ownership.
- [x] Assert initialization and termination errors plus original Host panic diagnostic remain discoverable.
- [x] Assert Context.Close retries cleanup without replaying Child Class_Terminate.
- [ ] Verify focused/full Go 1.23 tests, race detector, vet, and Windows Automation with usable logs.


## 2026-12-09 — three-level construction rollback with Grandchild compensation

- [x] Construct Parent → Child → Grandchild through the production Class constructor path.
- [x] Enqueue Host ByRef compensation on the real Grandchild from the later Host factory callback, then panic the factory.
- [x] Assert constructor rollback retains all three instances and preserves the Host panic diagnostic.
- [x] Fail compensation retries before succeeding; assert one-shot lifecycle callbacks are not replayed and Context.Close drains the graph.
- [ ] Verify focused/full Go 1.23 tests, race detector, vet, formatting, and Windows Automation with usable logs.

## 2026-12-10 — Close callback cleanup-retention admission

- [x] Exercise public transaction-cleanup retention from an active Close callback.
- [x] Assert reentrant registration returns `ErrEvaluationContextCloseReentrant` and does not invoke or enqueue the rejected callback.
- [ ] Run focused admission tests under `go test -race` and repeat them under load.
- [ ] Run `gofmt`, `go test ./...`, and `go vet ./...` on Go 1.23 Linux and Windows with actionable logs.
- [ ] Continue auditing exported cleanup ownership APIs outside `context_lifecycle.go`; preserve the serialized-lifecycle contract.


## Context / Host callback lifecycle follow-up
- [x] Acquire Context operation lease at public Host ByRef procedure entry, before identity/capability negotiation and transaction callbacks.
- [x] Seal operation admission before Close inspects Host invocation state.
- [x] Restore operation admission when a first-time Close is rejected by execution/reset preflight; preserve sealing for retryable teardown.
- [ ] Continue auditing direct Host adapter entry points outside proxy cells and Host ByRef procedure calls.


## 2026-12-10 — Close admission rollback regression coverage
- [x] Add deterministic coverage proving a first Close rejected by active execution restores external operation admission.
- [x] Add deterministic coverage proving a retryable teardown remains sealed when a later Close preflight is rejected.
- [ ] Run focused tests, race detector, full suite, and vet with actionable Go 1.23 runner logs.


## 2026-12-10 — HostObject adapter boundary hardening
- [x] Reject typed-nil implementations when unwrapping a Variant into the public HostObject contract.
- [x] Add regression coverage for typed-nil class instances.
- [ ] Audit every public HostObject dispatch entry for Context operation admission and teardown behavior.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation on runners that emit actionable logs.


## 2026-12-10 — Typed interface HostObject admission
- [x] Acquire the concrete ClassInstance invocation lease across every public HostObject method exposed by classInterfaceView.
- [x] Preserve argument snapshots and return shapes when admission is rejected during Context teardown.
- [x] Add table-driven regression coverage for all typed-interface HostObject entry points after Context close admission is sealed.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation with actionable runner logs.


## 2026-12-10 — External Event callback admission
- [x] Hold an EvaluationContext operation lease while registering a Host EventSource subscription.
- [x] Require every external event callback to acquire a strict external-operation lease before copying arguments or invoking user code; reject callbacks throughout teardown, including nonzero teardown depth.
- [x] Cover callbacks delivered after Context.Close and Close racing an in-flight callback.
- [ ] Audit context-owned event subscription cleanup ownership and retry semantics.
- [ ] Audit Enumerator.Close behavior across normal completion, Resume, Resume Next, Exit For, and Context.Close.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation with actionable runner logs.


## 2026-12-10 — Context-owned external Event subscriptions
- [x] Track successful external EventSource subscriptions in EvaluationContext.
- [x] Automatically unsubscribe Context-owned external subscriptions before Class_Terminate and object-graph teardown.
- [x] Keep failed unsubscriptions registered and retry them on a later Close call.
- [x] Transfer failed rollback obligations from partially successful SubscribeEvent calls into Context ownership.
- [x] Cover automatic unsubscribe, idempotent Close, transient unsubscribe panic retry, and partial-registration rollback retry.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation with actionable runner logs.


## 2026-12-10 — Event subscription concurrency and ownership isolation
- [x] Lease explicit unsubscribe operations so Context.Close cannot race adapter callbacks that may re-enter GoVBA.
- [x] Verify two EvaluationContexts subscribing to the same EventSource retain independent listener ownership.
- [x] Verify explicit repeated unsubscribe is idempotent and Context.Close does not invoke it again.
- [x] Verify partially registered subscriptions whose rollback panics transfer the cleanup obligation to Context.Close retry.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation when actionable runner logs are available.


## 2026-12-10 — Reentrant unsubscribe safety
- [x] Never hold the Context subscription mutex while calling a host-provided unsubscribe callback.
- [x] Mark an unsubscribe as in-progress and reject recursive/concurrent attempts without deadlocking.
- [x] Keep failed unsubscribe obligations retryable after the external callback returns or panics.
- [x] Add a regression test where the host unsubscribe callback synchronously re-enters the public unsubscribe closure.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation when actionable runner logs are available.


## 2026-12-10 — Partial Enumerator acquisition rollback
- [x] Handle a ForEachProvider that returns both a non-nil Enumerator and an error.
- [x] Immediately close a partially created Enumerator when it implements EnumeratorCloser.
- [x] Transfer failed rollback to the Context-owned Enumerator cleanup queue for Close retry.
- [x] Preserve the provider's original error while joining rollback failure diagnostics.
- [x] Add regression coverage for successful immediate rollback and failed rollback followed by Context.Close retry.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation when actionable runner logs are available.


## 2026-12-10 — Enumerator cleanup reentrancy and panic retry
- [x] Verify Enumerator.Close cannot recursively start a second Context.Close teardown pass.
- [x] Verify cleanup registered by Enumerator.Close while a detached cleanup batch is running is preserved for the next Close pass.
- [x] Verify an Enumerator.Close panic is converted into a retryable cleanup failure.
- [x] Verify the next Context.Close retries the retained Enumerator cleanup exactly once.
- [ ] Validate focused/full tests, race detector, vet, and Windows Automation when actionable runner logs are available.


## 2026-12-10 — Mixed Host/native ownership inside Variant arrays
- [x] Add a nested-container regression where ordinary Host objects and native `ObjectReferenceOwner` values coexist in one Variant array.
- [x] Verify partial native Retain failure rolls back acquired leases in reverse order and never calls `Close` on an ordinary Host object.
- [x] Verify a failed native Release remains retryable without replaying successful releases.
- [ ] Run the focused runtime test, full Go 1.23 suite, race detector, vet, and Windows Automation with actionable CI logs.
- [ ] Extend the same mixed-ownership assertions through public Host `ReadArray`/`StageArray` conversion and callback-failure cleanup.


## 2026-12-10 — Public Host array staging preserves ordinary object identity
- [x] Add a public transaction bridge regression with a closeable ordinary Host object nested in a Host-owned Variant array.
- [x] Verify StageArray receives the exact original Host object identity while the callback receives an isolated array container.
- [x] Verify callback mutation does not modify the caller's original array and does not invoke the Host object's Close method.
- [ ] Diagnose and repair the Go 1.23 and Windows Automation workflow failures for commit `274a9444`; retrieve actionable logs before attributing the failure to this test.
- [ ] Add the corresponding ReadArray object-identity and ownership regression, then validate focused/full/race/vet checks.


## 2026-12-10 — Public Host array read preserves ordinary object identity
- [x] Add a public transaction bridge regression with an ordinary closeable Host object inside a Host-owned Variant array returned by ReadArray.
- [x] Verify ReadArray preserves the exact Host object identity, isolates the array container, and never calls the ordinary Host object's Close method.
- [ ] Re-run failed Go 1.23 and Windows Automation jobs from workflow run `48450552305`; inspect fresh logs and classify the earlier failure.
- [ ] Add native retained-reference coverage through public ReadArray/StageArray, including callback failure and retryable cleanup.


## 2026-12-10 — Native object ownership in public ReadArray snapshots
- [x] Replace semantic `Variant.Clone()` in public Host `ReadArray` with `runtime.CloneOwnedObjectReferences`, so native object references receive independent leases while ordinary Host object identity remains intact.
- [x] Add a regression proving ReadArray obtains a second native lease and closing the returned snapshot releases only that lease; closing the Host source releases its own lease independently.
- [ ] Obtain an actionable CI run with assigned Go and Windows runners; current pushes still fail before any job step executes.
- [ ] Extend ownership checks to StageArray callback lifetime and callback-error cleanup, including retryable partial release.


## 2026-12-10 — Rejected Host Stage candidate cleanup retry
- [x] Add regression for alias-publication rejection while the candidate native Release fails.
- [x] Verify the previous staged object and aliases remain unchanged after candidate rejection.
- [x] Verify the failed candidate lease remains owned, while original snapshot leases are independently released.
- [x] Verify EvaluationContext retries and releases the outstanding candidate lease exactly once.
- [ ] Run focused interpreter tests, full Go 1.23 tests, race detector, vet, and Windows Automation on an assigned CI runner.


## 2026-12-10 — Successful Host Stage replacement cleanup retry
- [x] Add a regression for multiple successful object-valued Stage replacements and retired-value ownership.
- [x] Verify the latest replacement remains canonical while prior values remain owned until teardown.
- [x] Verify a failed Release from the retired-value queue is retained for EvaluationContext retry.
- [x] Verify already released values remain idempotent during retry and the failed lease is released exactly once.
- [ ] Run focused interpreter tests, full Go 1.23 tests, race detector, vet, and Windows Automation on an assigned runner.



## 2026-12-10 — Host transaction Read snapshot ownership
- [x] Preserve owned native object leases returned by transactional Read/ReadArray instead of dropping them through semantic Variant.Clone.
- [x] Retain transferred source snapshots until the Host ByRef stage has released its own copies.
- [x] Release transferred snapshots on stage initialization failure and pre-stage validation failure, retaining failed cleanup for retry.
- [x] Add a regression proving transferred source and stage-owned leases are each released exactly once.
- [ ] Add full ReadArray integration coverage for object-bearing elements and object-bearing metadata defaults, including validation and cleanup failure.
- [ ] Run focused/full Go tests, race detector, vet, and Windows Automation on an assigned runner.



## 2026-12-10 — Transactional Host ReadArray object ownership
- [x] Add end-to-end coverage for owned Native Object leases in ReadArray array elements and metadata ElementDefault.
- [x] Verify successful transaction teardown releases source snapshots and stage-owned copies exactly once.
- [x] Verify ReadArray metadata mismatch before Stage creation still releases both transferred snapshots.
- [ ] Inject Release failures for ReadArray element/default leases and verify EvaluationContext retry behavior.
- [ ] Cover StageArray callback failure and partial staging with object-bearing arrays and nested UDT values.


- [x] Inject repeated Release failures across Stage copies and the transferred ReadArray metadata default; verify context-close retry reaches zero outstanding leases.


## 2026-12-10 — Concurrent multi-child dependency admission

- [x] Add a high-contention regression racing 48 dependent registrations against shared prerequisite completion.
- [x] Assert the only valid outcomes and drain every admitted dependency before completing the prerequisite.
- [x] Validate the dependency registry and zero-pending invariant after every iteration.
- [ ] Run focused test, full Go 1.23 suite, `go test -race ./...`, and `go vet ./...` on an initialized runner.


## 2026-12-10 — Host-side atomic mutation fencing entry points

- [ ] Execute `TestFencedMutationRejectsStaleOwnerAtAtomicHostBoundary` on an initialized Go 1.23 runner and fix any compile/runtime failures.
- [ ] Run the complete `go test ./...`, `go test -race ./...`, and `go vet ./...` gates; obtain actionable CI logs.
- [x] Add explicit single-mutation and batch reconciliation entry points that require the existing strict Host lease-fenced adapter contract.
- [x] Propagate the acquired fencing epoch through the adapter wrapper so Applying/terminal receipts remain bound to the active recovery epoch.
- [x] Add a deterministic stale-owner test whose Host test adapter performs token/epoch validation and compare/apply in one critical section.
- [ ] Wire production Host adapters to `HostArgumentTransactionLeaseFencedMutationAdapter`; do not route lease-backed recovery through a preflight check followed by legacy ApplyMutation.
- [ ] Persist the Host-side accepted token/epoch and mutation outcome in one Host transaction or equivalent resource-owned atomic commit.
- [ ] Add crash-after-Host-commit-before-receipt-save recovery coverage and prove idempotent outcome lookup.
- [ ] Add separate-process stale-owner tests against the real persistent Host adapter and run the Windows Automation matrix.

- [x] Add current-owner success and repeated-reconciliation coverage proving ExpectedAfter is idempotent and Host Apply runs exactly once.

- [x] Derive the Host mutation fence from the acquired lease object and reject leases that do not expose both token and epoch.

- [ ] Obtain an Actions run with assigned Go and Windows runners and actionable logs; latest run `48563260350` failed both jobs before steps and log retrieval returned BlobNotFound.


## 2026-12-10 — Recovery coordinator fencing consolidation

- [x] Reuse the canonical lease-derived `HostArgumentTransactionMutationFence` in prepared-batch recovery and commit-decision publication.
- [x] Share the fenced adapter wrapper between the manifest-backed coordinator and direct mutation reconciler.
- [x] Assert coordinator-to-Host forwarding of both non-empty ownership token and monotonic epoch.
- [x] Reject a different owner token attempting to write under the same already-accepted epoch.
- [ ] Run the focused coordinator/lease tests and full Go suite on an available runner; latest inspected commits have no returned Actions run.
- [ ] Implement a production Host adapter whose durable accepted token/epoch and mutation outcome commit atomically with the Host side effect.
- [ ] Add crash-after-Host-commit-before-receipt-save recovery test against that production adapter.


## 2026-12-10 — Reusable atomic Host mutation adapter

- [x] Define a resource-owner atomic mutation-store contract carrying request, mutation, stable idempotency key, and lease fence.
- [x] Add a reusable adapter that validates inputs and derives the idempotency key before invoking the Host transaction.
- [x] Test same-key replay across a successor lease without duplicating the Host side effect.
- [x] Test stale-owner rejection, invalid input rejection, and lease-backed coordinator integration.
- [ ] Implement the contract in the concrete Office Host adapter using durable transaction semantics.
- [ ] Persist the accepted owner token/epoch and idempotency outcome in the same transaction as the Host mutation.
- [ ] Add process-crash and separate-process integration tests against the concrete persistent Host implementation.
- [ ] Run focused Go tests, full suite, race detector, vet, and Windows Automation on an initialized runner.


- [x] Reject nil/canceled contexts before entering the atomic Host mutation store.
- [x] Validate the coordinator-forwarded lease token against the active lease store in the integration test model.
- [ ] Obtain actionable Go 1.23 and Windows Automation CI logs; runs `48564981840`, `48565236562`, `48565843957`, and `48565886553` failed before job steps and log blobs are unavailable. A retry of `48565236562` reproduced the infrastructure failure; retry of `48565886553` has been requested.


## 2026-12-11 — WAL pathname removal/replacement

- [x] Treat a missing WAL pathname as a path-identity violation; verify stale handles fail closed after removal and replacement without modifying replacement bytes.
- [ ] Replace path-based WAL operations with directory-handle-relative operations where supported, including append, checkpoint publication/removal, and cleanup; retain explicit platform-specific fallbacks and tests.


- [x] Exercise WAL pathname removal/replacement through the mutating Append entry point and assert that replacement bytes remain untouched.


## 2026-12-11 — WAL checkpoint directory-relative publication

- [x] On Linux, pin checkpoint publication to an opened parent-directory descriptor and verify the active WAL inode through `openat` before publishing.
- [x] Create snapshot temp files, rename the snapshot, clean up failed temps, and sync the directory through the same directory descriptor.
- [x] Keep a clearly scoped portable fallback for non-Linux platforms without claiming equivalent race resistance.
- [x] Add a Linux test proving a replaced WAL directory/entry is rejected without modifying a replacement snapshot.
- [ ] Extend the same directory-handle discipline to snapshot loading/removal and WAL open/recovery paths.
- [ ] Add Linux adversarial race tests around directory rename during publication and verify crash consistency on an initialized CI runner.


## 2026-12-11 — Retained WAL directory handle and snapshot reads

- [x] Open and retain the WAL parent directory descriptor for the lifetime of a Linux WAL handle.
- [x] Open/create the WAL entry relative to that descriptor and reject symlink/non-regular WAL entries.
- [x] Verify the active WAL entry relative to the retained directory before refresh and checkpoint publication.
- [x] Read and stat snapshots relative to the retained directory; reject snapshot symlinks and non-regular entries on Linux.
- [x] Route compact checkpoint publication through the same retained-directory implementation.
- [x] Add Linux tests for directory rename/replacement during snapshot read/publication and snapshot symlink rejection.
- [ ] Convert append, incomplete-tail repair, truncate, and snapshot/temp cleanup to directory-relative operations.
- [ ] Add initialized Linux/Windows CI validation, race tests, and crash-boundary tests for directory replacement.


- [ ] Pin writer-lease marker creation and release to the retained WAL directory so a directory rename cannot split lease coordination from the journal inode.

## 2026-12-11 — Recovery Lease backing-directory identity

- [x] Capture the canonical backing directory identity when opening the Recovery Lease store.
- [x] Enforce the captured identity in Acquire, CurrentFencingEpoch, active-lease validation, stale cleanup, and lease Release; retain it in issued lease objects.
- [x] Add a replacement-directory regression covering all operations and proving replacement contents remain unchanged.
- [ ] Run gofmt, focused tests, go test ./..., go test -race ./..., go vet ./..., and Windows/Linux CI with actionable runner logs.


## 2026-12-11 — Transaction storage directory identity

- [x] Pin Receipt Journal backing-directory identity at open and reject persistent same-path directory replacement.
- [x] Pin Mutation Batch Manifest backing-directory identity at open and reject persistent same-path directory replacement.
- [x] Pin Commit Evidence backing-directory identity at open and reject persistent same-path directory replacement.
- [x] Add Load/Save replacement-by-directory regressions for all three stores; assert replacement sentinels and directory entries remain unchanged.
- [ ] Replace pathname validation/use sequences with retained directory handles and directory-relative operations where supported.
- [ ] Run gofmt, focused tests, go test ./..., go test -race ./..., go vet ./..., and obtain actionable Linux/Windows CI logs.


## 2026-12-11 — Directory-relative transaction store reads

- [x] Add a shared verified directory-handle opener with captured-identity comparison.
- [x] Implement Linux openat reads with O_NOFOLLOW/O_NONBLOCK and regular-file validation for Receipt Journal, Manifest, and Commit Evidence.
- [x] Replace Receipt Journal filepath.Glob enumeration with ReadDir on the opened directory handle.
- [x] Add Linux regressions for symlink/FIFO/replacement rejection and directory enumeration.
- [ ] Implement directory-relative temp creation, no-replace publication, cleanup, and handle-based directory sync.
- [ ] Implement equivalent Windows handle-relative file access; do not claim parity from the pathname fallback.
- [ ] Run gofmt, focused tests, go test ./..., go test -race ./..., go vet ./..., and obtain actionable Linux/Windows CI logs.


## 2026-12-11 — Linux directory-relative publication

- [x] Stage immutable transaction records with openat(O_CREAT|O_EXCL|O_NOFOLLOW) relative to the verified directory descriptor.
- [x] Publish with linkat no-replace semantics and remove staging entries with unlinkat relative to the same descriptor.
- [x] Sync the Linux store directory through the verified directory handle.
- [x] Route Receipt Journal, Manifest, and Commit Evidence Save operations through the Linux helper while preserving fault-injection seams.
- [x] Add regression coverage for no-replace publication, original-byte preservation, temp cleanup, and directory sync.
- [ ] Implement equivalent Windows handle-relative operations; the current non-Linux fallback is weaker and path-based.
- [ ] Add fault-injection and crash/reopen tests for write, file sync, linkat, unlinkat, and directory sync boundaries.
- [ ] Run gofmt, focused tests, go test ./..., go test -race ./..., go vet ./..., and obtain actionable Linux/Windows CI logs.


## 2026-12-11 — Windows directory-relative reads

- [x] Open and validate Windows store roots with directory handles and reject root reparse points.
- [x] Implement child reads through NtCreateFile with OBJECT_ATTRIBUTES.RootDirectory bound to the verified directory handle.
- [x] Reject final-component reparse points and non-regular entries; enumerate through the opened directory handle.
- [x] Add Windows-only tests for ordinary reads, directories, traversal, root replacement, and enumeration.
- [ ] Implement Windows handle-relative temporary creation, no-replace publication, and cleanup.
- [ ] Keep Windows directory-entry sync explicitly unsupported until a verified native durability mechanism exists.
- [ ] Obtain actionable Windows CI logs and run Go 1.23 cross-platform compile/tests plus Linux full/race/vet validation.


## 2026-12-11 — Windows handle-relative publication

- [x] Create staging entries with NtCreateFile / FILE_CREATE relative to the verified directory handle.
- [x] Flush staging file contents before publication.
- [x] Publish immutable record names with NtSetInformationFile / FileLinkInformation and ReplaceIfExists=false.
- [x] Remove staging links through FileDispositionInformation on the opened staging handle.
- [x] Add Windows regression coverage for no-replace behavior, record preservation, and temp cleanup.
- [ ] Validate NT structure layouts and native calls on an actionable Windows amd64 runner.
- [ ] Add failure injection and crash/reopen tests around write, file flush, hard-link publication, and disposition.
- [ ] Establish a verified Windows directory-entry durability strategy, or retain the explicit unsupported capability.
- [ ] Run Linux full/race/vet and Windows compile/test suites with useful logs.


## 2026-12-11 — Select Case evaluation-order regressions

- [x] Verify the selector expression is evaluated exactly once.
- [x] Verify later Case expressions are not evaluated after an earlier clause matches.
- [x] Verify a reversed numeric Case range does not match.
- [ ] Add reference-behavior coverage for Null, Empty, Error, and mixed-subtype range comparisons before changing coercion semantics.
- [ ] Run focused Select Case tests, full Go suite, race detector, vet, and obtain actionable Linux/Windows CI logs.


## 2026-12-11 — With receiver validation regressions

- [x] Cover Null, Nothing, and scalar With receivers as rejected inputs.
- [x] Verify invalid receivers do not leak With receiver or UDT storage-cell scope.
- [x] Verify receiver-expression evaluation failures do not enter or leak a With scope.
- [ ] Confirm exact VBA error numbers/descriptions for Null, Nothing, and non-object receivers against an authoritative VBA host before refining diagnostics.
- [ ] Add receiver evaluation-count and nested member/indexed receiver side-effect tests.
- [ ] Run focused interpreter tests, full suite, race, vet, and actionable Linux/Windows CI.


## 2026-12-11 — With receiver evaluation guarantees

- [x] Assert a member-expression receiver is evaluated exactly once.
- [x] Assert a failing receiver member lookup propagates its error and never enters/leaks With scope.
- [ ] Add side-effect coverage for indexed/default-property receivers and nested receiver chains.
- [ ] Verify exact VBA runtime error mapping for Null/Nothing/scalar receivers using a reference host.
- [ ] Run focused/full/race/vet and obtain actionable CI logs.


## 2026-12-11 — Indexed and nested With receivers

- [x] Cover a With receiver selected from an object array element.
- [x] Cover a With receiver reached through a nested object member chain.
- [ ] Add indexed/default-property receiver side-effect ordering tests.
- [ ] Verify object reference retain/release behavior across nested With scopes.
- [ ] Validate VBA host error mapping and run focused/full/race/vet suites.


## 2026-12-11 — With receiver identity stability

- [x] Add a regression test proving an object-valued With receiver remains bound to the originally evaluated object after its parent member is replaced in the body.
- [ ] Verify the expected behavior against a VBA reference host, especially object-valued property replacement and Set semantics.
- [ ] Add default/parameterized property receiver tests once the host-member invocation fixture is identified.
- [ ] Obtain actionable CI job output; current workflow log endpoint returned BlobNotFound rather than test diagnostics.


## 2026-12-11 — With over real Property Get/Set class members

- [x] Add a class-module integration regression test for `With holder.Child` where `Child` is implemented by Property Get.
- [x] Replace the holder's child through Property Set inside the With body and assert subsequent leading-dot access still mutates the originally captured instance.
- [x] Assert the replacement instance remains unchanged, the holder now exposes the replacement, and With/call/execution stacks are balanced.
- [ ] Execute this focused test and the interpreter suite; no execution result is claimed in this change.
- [ ] Confirm object-retention/lease cleanup semantics for the captured receiver under Property Get/Set replacement and error unwinding.


## 2026-12-11 — Indexed Property Get/Set as With receiver

- [x] Add an integration test for `With holder.Item(1)` where the receiver is returned by an indexed Property Get.
- [x] Replace the indexed property value via Property Set inside the With body and assert leading-dot access remains attached to the captured instance.
- [x] Assert original/replacement/current-property values and execution-scope cleanup.
- [ ] Execute the two new class-module integration tests in a working Go 1.23 environment; current GitHub Actions run fails but exposes no step/log detail.
- [ ] Verify object retention and release behavior for indexed Property Get receivers during normal exit and error unwinding.


## 2026-12-11 — With Property Get temporary lease lifetime

- [x] Add an owner-aware Host object probe whose `RetainObjectReference` and lease `Close` calls are counted.
- [x] Exercise a real class Property Get as the With receiver, mutate the returned Host object, and assert only the source variable and holder field remain owners after `End With`.
- [x] Assert all acquired object references are released after `EvaluationContext.Close`.
- [ ] Run the focused test and confirm the expected lease counts; this session cannot execute Go tests.
- [ ] If the test exposes a leak, repair receiver ownership with the existing cleanup-dependency and retry queues rather than adding a finalizer or silently discarding a failed Release.


## 2026-12-11 — Own and release evaluated With receiver temporaries

- [x] Keep the original evaluated receiver Variant alive separately from the borrowed With-stack snapshot; Variant.Clone intentionally strips ownership metadata.
- [x] Release the original receiver graph when the With scope exits, including when the body returns an error or panics.
- [x] Transfer a failed receiver release to the existing tracked Variant cleanup queue so EvaluationContext.Close can retry it.
- [x] Add a Host lease regression test that injects one Release failure and verifies the With statement reports it, retains exactly one retry obligation, and context teardown successfully retries the same lease.
- [ ] Run focused With tests and the full interpreter suite; GitHub Actions results are not yet available for this change.
- [ ] Extend coverage to nested With receivers and resumable error continuations to ensure receiver ownership is not duplicated or prematurely released.


## 2026-12-11 — Nested With and Resume continuation ownership

- [x] Add a nested Property Get receiver test proving inner and outer With leases are both released at their respective scope exits.
- [x] Detect when executeWith returns a resumeContinuationError that captured the active With stack.
- [x] Transfer the receiver's owned Variant graph to the existing tracked Variant cleanup queue in that case, keeping the borrowed continuation stack valid through Resume replay.
- [x] Add a Resume Next integration test that faults inside a Property Get-backed With, resumes into the remaining leading-dot statement, and verifies the receiver owner remains tracked until Context.Close.
- [ ] Run the focused tests and full interpreter suite; CI job logs are currently unavailable, so no passing result is claimed.
- [ ] Refine the conservative lifetime so the continuation owner can be released immediately when recovery is consumed or abandoned, rather than at context teardown.


## 2026-12-11 — Abandoned Resume continuation cleanup coverage

- [x] Add an integration test for a Property Get-backed With whose nested error continuation is abandoned by an error handler jump rather than consumed by Resume.
- [x] Verify the skipped continuation tail does not execute, the original receiver remains owned while continuation snapshots may still exist, and Context.Close balances all Host leases.
- [ ] Replace context-teardown retention with a reference-counted continuation owner only after all continuation clone/transfer/drop paths have explicit ownership semantics.
- [ ] Execute focused With/Resume tests and the full suite; no passing test result is claimed yet.


## 2026-12-11 — Cleanup dependency ownership handoff races

- [x] Add stale-owner regression coverage proving `TransferFrom` cannot overwrite a newer cleanup owner and that owner indexes remain consistent.
- [x] Add a concurrent edge-registration/prerequisite-completion regression accepting only the two mutex-linearized outcomes; verify the graph drains and validates afterward.
- [ ] Execute the focused cleanup dependency tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and formatting checks on Go 1.23; current workflow has no locally executed result.
- [ ] Extend the reference model with owner transfers, stale-owner attempts, and owner-count assertions after each generated operation.
- [ ] Continue reentrant enqueue, panic recovery, and Context.Close cleanup ownership tracing.


## 2026-12-11 — Cleanup event-history invariants and ownership model

- [x] Validate retained event-history bounds, sequence monotonicity, sequence upper bounds, and exhaustion-state consistency.
- [x] Add corruption regressions and a valid bounded-window regression.
- [x] Extend deterministic ownership reference model to cover registration, transfer, stale-owner rejection, and completion with per-step ledger validation.
- [ ] Run focused/full/race/vet/format checks on a functioning Go 1.23 runner; no local execution result is available.
- [ ] Extend diagnostic sequence boundary tests and continue Context.Close/reentrant callback ownership audit.


## 2026-12-11 — Event sequence exhaustion boundary

- [x] Mark event sequence exhaustion immediately when MaxUint64 is emitted.
- [x] Validate sequence-counter/exhaustion agreement and latest retained-event consistency.
- [x] Add missing-history and MaxUint64 no-wrap regressions.
- [ ] Execute focused, full, race, vet, and format checks on Go 1.23.
- [ ] Audit pending cleanup dependency tokens at the end of retryable Context.Close passes.


## 2026-12-11 — Context.Close final dependency gate

- [x] Add an atomic final registry validation/snapshot before setting the context closed.
- [x] Retain retryable teardown when a dependency token is still pending, with owner/count diagnostics.
- [x] Add an orphaned-token retry regression.
- [ ] Check all existing successful Close paths for legitimately retained tokens and resolve any orphaned cleanup owner.
- [ ] Run focused/full/race/vet/format checks on Go 1.23.


## 2026-12-11 — Concurrent Context.Close serialization

- [x] Add a deterministic two-caller Close regression with the first teardown paused inside a cleanup callback.
- [x] Assert the second caller receives ErrEvaluationContextCloseReentrant and the cleanup callback runs exactly once.
- [ ] Run focused lifecycle tests under Race Detector and full Go 1.23 validation.


## 2026-12-11 — Environment close serialization

- [x] Add a deterministic concurrent Close regression for one Environment, with the first pass paused inside an owned-object release callback.
- [x] Assert the second caller is rejected with ErrEnvironmentClosing and the release callback runs once.
- [ ] Run focused Environment lifecycle tests under `-race` and the complete Go 1.23 suite.


## 2026-12-11 — Direct Environment Release callback concurrency

- [x] Add a same-Environment concurrent Close regression paused inside the ordinary owned-object Close callback.
- [x] Assert the competing caller is rejected and the Release callback is not duplicated.
- [ ] Execute focused Environment lifecycle tests under `-race` and the full Go 1.23 suite.


## 2026-12-11 — Actions runner startup blocker

Run #22860 attempt 2 confirms both jobs failed before execution: runner_id=0, runner_name empty, steps=[], no logs, no artifacts; attempts 1 and 2 both show the same pattern. This is a runner/job startup or service-provisioning failure, not evidence of a Go test result. The workflow is active and points to `.github/workflows/ci.yml`. Go tests, race checks, vet, and Windows native tests remain unverified until GitHub assigns a runner and provides step results. See [CI validation isolation addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_VALIDATION_ISOLATION.md).


## 2026-12-11 — Apartment-bound failed Advise cleanup retry

- [x] Add STA and MTA retry helpers that dispatch failed-Advise cookie cleanup through the originating apartment.
- [x] Route the shared Windows/amd64 failed-Advise regression through the new apartment-bound helper.
- [x] Preserve the cleanup subscription and active-subscription ownership until Unadvise succeeds.
- [ ] Execute focused STA/MTA Windows tests and the complete Go 1.23 format/test/race/vet/native matrix with actionable logs.
- [ ] Add end-to-end `SubscribeAutomationEvent` retry coverage, including cleanup failure and concurrent STA shutdown.
- Evidence: implementation `1eaeda3fc78de87b4fe92d35ddfdf4cc64a4616a`, test `7a542258d73c8d22a86acafcc8f4f62d482249c6`, CI evidence `48723849059`; see [Advise cleanup addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_MTA_ADVISE_FAILURE_CLEANUP.md). Execution remains unverified.


## 2026-12-11 — Failed Advise cleanup failure/retry regression

- [x] Inject an Unadvise HRESULT failure after Advise itself returned a nonzero cookie with a failed HRESULT.
- [x] Assert the cookie and COM sink reference remain owned after the first cleanup retry fails.
- [x] Assert ConnectionPoint.Close refuses to release the point while the failed-Advise subscription remains active.
- [x] Retry through both STA and MTA apartment-bound APIs and assert the second Unadvise succeeds exactly once more.
- [ ] Execute the focused Windows regression and full Go 1.23 format/test/race/vet/native matrix on a runner with actionable logs.
- Evidence: test commit `c9c6336e4774f68050d6eb8a44589508fa941eb8`; execution remains unverified.


## 2026-12-11 — Event-source cleanup retry vs STA shutdown

- [x] Exercise `NativeAutomationEventSourceCleanupError.RetryCleanup` with a retained connection point on a live STA.
- [x] Block the native Release while a concurrent STA.Close publishes shutdown admission closure.
- [x] Verify the accepted cleanup transaction completes before STA shutdown and releases retained ownership exactly once.
- [ ] Execute the focused Windows test and full Go 1.23 format/test/race/vet/native matrix with actionable logs.
- Evidence: test commits `81f10574a59af850642d27250f57dd52a9cfb0b0` and `40a5e2b520bc7bc9840e2a4476bd9aea90ba8ac9`; execution remains unverified.


## 2026-12-11 — Preserve failed Advise cookie through event-source rollback

- [x] Recover `NativeAutomationAdviseError.Subscription` through wrapped/joined errors when `SubscribeAutomationEvent` receives an Advise failure.
- [x] Pass the retained failed-Advise subscription into atomic setup rollback instead of attempting to close the point while its cookie is still active.
- [x] Add regression coverage for typed-cookie extraction from joined errors and negative/nil cases.
- [x] Add a full fake-COM `SubscribeAutomationEvent` integration regression proving failed Advise cookie retention, Unadvise retry, point teardown, sink teardown, and STA shutdown after setup failure.
- [ ] Execute focused Windows tests and full Go 1.23 quality matrix with actionable logs.
- Evidence: implementation `e782c3ad5b20f5c9074cdd902eb38cfbc26d285e`, helper refactor `a3085bd0984fe41962daba2600ace5ee0a402fcf`, regression `2f2a37ed66416a5648148d61a3368d030c70ae1f`; execution unverified.


## 2026-12-11 — Failed Advise cleanup retry regression

- [x] Exercise `NativeAutomationEventSourceCleanupError.RetryCleanup` with a retained failed-Advise cookie and fake connection point.
- [x] Inject first `Unadvise` failure; assert cookie, subscription, connection point, and STA remain retained and no point Release occurs.
- [x] Retry successfully; assert exactly two Unadvise attempts, exactly one point Release, and all retained owners are cleared only after success.
- [ ] Add full fake-COM `SubscribeAutomationEvent` integration covering FindConnectionPoint through setup rollback and sink teardown.
- [ ] Execute focused Windows tests and full Go 1.23 quality matrix with actionable logs.
- Evidence: regression commit `b00534af02b5ae0264ac4589cff64496f8968dda`; execution unverified.


## 2026-12-11 — Public Subscribe failed-Advise integration regression

- [ ] Execute the public `NativeAutomationEventSource.SubscribeAutomationEvent` fake-COM regression and confirm it builds and passes.
- [ ] Verify Advise failure with a nonzero cookie and simulated COM-held event-sink reference.
- [ ] Verify first Unadvise failure retains STA, subscription, point, sink, and cookie without premature release.
- [ ] Verify retry cleanup releases the COM-held sink reference, point, container, and sink owner exactly once and removes the native sink registry entry.
- [ ] Run focused Windows tests and the full Go 1.23 quality matrix with actionable logs; code execution remains unverified.
- Test code commits: `44b0c371cf94349570146f56fb5ceb060f955420`, `f5a2ba47896152989705abc876bd0255bc4910d0`, compile-audit correction `77fe6f6113558356d0332c069690371cc97e931c`. Tests remain unchecked until an actual Windows run passes.


## 2026-12-11 — Recovery Lease root replacement during Release

- [x] Correct stale platform audit: Windows gate, marker, epoch, and temp-cleanup operations already have dedicated NT handle-relative implementations; do not duplicate this migration.
- [x] Add a cross-platform public lifecycle regression: root rename + same-path replacement must make Release fail closed, preserve the original marker, and leave the replacement directory untouched.
- [x] Verify the same lease remains retryable after the original root identity is restored; verify repeated Release is idempotent.
- [ ] Execute the focused regression on Linux and Windows and run the complete Go 1.23 format/test/race/vet/native matrix with actionable logs.
- [ ] Decide whether a retained native root-directory handle should be owned by the store/lease lifecycle to permit Release against the original directory while its configured path is renamed. Before implementation, trace constructor, Acquire, Release, stale cleanup, store lifetime, and all failure/retry paths; define explicit handle Close semantics and preserve compatibility.
- Evidence: regression commit `7c5634dea8501597c8666d7e6c1173703bdf33ce`; audit correction `10e707aebe96b6e7e0cbe0bdcf0c2f941eba9f83`. Run #23074 (`48734656795`) and its failed-job rerun returned no job steps/logs; test execution remains unverified.


## 2026-12-11 — Recovery Lease Release directory-sync retry

- [x] Add `TestFileMutationBatchRecoveryLeaseReleaseRetriesAfterDirectorySyncFailure`.
- [x] Inject a directory-sync failure after the owned marker has been unlinked.
- [x] Verify the first Release reports the durability error and leaves the lease in retryable removal-pending state.
- [x] Verify retry syncs the directory despite the marker already being absent, succeeds, and remains idempotent.
- [ ] Execute the focused regression and full Go 1.23 format/test/race/vet matrix on Linux and Windows runners with actionable logs.
- Evidence: test commit `621cac5e40137b59e08a96a40ffd492519c54bda`. Execution remains unverified.

## 2026-12-11 — Recovery root replacement during directory sync

- [x] Add deterministic regression for root replacement inside the injected directory-sync callback during lease Release.
- [x] Verify Release does not report success when the configured root identity changes across the sync call.
- [x] Verify the failed Release remains retryable after restoring the original directory identity.
- [x] Guard every file-lease store directory sync with identity checks immediately before and after the path-based sync callback.
- [ ] Execute focused regression and full Go 1.23 Linux/Windows validation with actionable runner logs.
- Evidence: test commit `eca6f4ce946c3fbd164bbef3cb398c2b563083f1`; fix commit `16fcec15e0b5ca5b473ac045e06c82015c96aae0`. Execution remains unverified.

- Regression is Linux-only because the Windows recovery gate intentionally denies delete sharing while held, preventing this directory rename during the critical section; Windows has a separate gate-level exclusion guarantee.

## 2026-12-11 — Recovery Lease production directory sync handle anchoring

- [x] Replace the production lease-store path-based directory sync with a platform helper that opens and identity-verifies the captured root, then keeps that handle open through the sync.
- [x] Linux now syncs the verified directory descriptor; a rename/replacement after open cannot redirect the fsync to a same-path replacement directory.
- [x] Non-Linux/non-Windows targets retain the verified directory handle through Sync where directory sync is supported.
- [x] Windows explicitly retains its existing unsupported directory-entry durability capability while verifying the root handle; do not claim power-loss durability there.
- [x] Preserve the injected sync callback for deterministic race/failure tests, with before/after identity validation.
- [ ] Run focused lease tests and full Go 1.23 Linux/Windows format/test/race/vet/native matrix with actionable logs.
- Evidence: production dispatch `7b7ecf5e`; Linux close-error handling `309e451a`; platform helpers `3d1ca1a0`, `49352493`, `f3b21604`. Execution remains unverified.

## 2026-12-11 — Recovery Lease Release gate-close failure

- [x] Propagate the operation-gate file close error from `Release` instead of silently discarding it.
- [x] If gate close fails after marker removal and directory sync, reset the lease's released state so a retry revalidates the root and completes the idempotent removal/durability path.
- [x] Add an injectable close seam and regression coverage for both gate Close error propagation and Release retry after a gate-close failure.
- [ ] Execute focused tests, full Linux tests/race/vet, Windows cross-compilation, and native Windows tests; no execution is claimed yet.
- Evidence: `1eead0dc`, `05d406a2`, `9281c38c`, `53a5b171`, `4bf175ee`.

## 2026-12-11 — Acquire gate-close failure rollback

- [x] Stop silently discarding the operation-gate close error at the end of `Acquire`.
- [x] If the lease marker was published but closing the Acquire gate fails, attempt to release the just-created lease before returning; never return a non-nil lease together with an error.
- [x] Add an injectable gate-close seam on the file-backed store and a regression test proving rollback removes the marker and a later Acquire can proceed.
- [ ] Execute focused and full platform test matrices; this change is committed but not yet runtime-verified.
- Evidence: `582881ed`, `5788bcac`.

## 2026-12-11 — Stale cleanup gate-close failure

- [x] Propagate operation-gate close failures from verified stale-owner cleanup.
- [x] Keep marker removal idempotent: a retry after successful unlink but failed Gate.Close revalidates the marker absence, repeats directory sync, and reports its own Gate.Close result.
- [x] Add injected-close regression coverage for the cleanup retry path.
- [ ] Run focused/full tests on Linux and Windows; code and tests are committed but execution remains unverified.
- Evidence: `33c342e4`, `455f5571`.

## 2026-12-11 — Gate close errors across lease operations

- [x] Propagate Gate.Close errors from active-lease validation and receipt publication.
- [x] Add regression coverage for validation close failure and receipt publication followed by a close failure; the receipt callback's execution is asserted exactly once per invocation.
- [x] Correct the stale-cleanup test fixture to contain valid JSON (raw string, no escaped quote bytes).
- [ ] Execute focused/full tests and inspect actionable Linux/Windows CI diagnostics.
- Evidence: `185e8f0d`, `fdef4c02`, fixture correction `a9beb862`.


## 2026-12-11 — Recovery Lease gate-close error propagation

- [x] Propagate gate-close errors from active lease validation and receipt publication.
- [x] Roll back a newly acquired lease marker when `Acquire` cannot close its gate.
- [x] Add deterministic close-failure regression coverage for validation and post-callback publication.
- [ ] Audit epoch-guarded receipt retry/reconciliation so a post-publication close error cannot replay a non-idempotent Host mutation.
- [ ] Execute focused tests and the full Go 1.23 Linux/Windows format, test, race, vet, and native matrix on functioning runners.
- Evidence: implementation `185e8f0d10a841b82251da7a7710fc2ec2d33726`; test `fdef4c02b9857a8a825e07267fc5d13e86cec583`; Actions Run #23121 (`48738013564`) has no runner steps or logs, so execution remains unverified.


## 2026-12-11 — Receipt publication gate-close ambiguity retry

- [x] Inject a one-shot recovery-gate close error after the receipt publisher callback has successfully persisted an Applying receipt.
- [x] Reload the receipt through the durable journal and verify the first publication is visible despite the wrapper error.
- [x] Retry the identical epoch-guarded receipt and assert the journal remains at exactly version [1], with no duplicate frame.
- [ ] Execute the focused regression, full `go test ./...`, race, vet, Linux, and Windows native matrix on functioning runners.
- Evidence: test commits `35ef984f3e0ab808070f74899bb7b86669da1f20` (regression) and `a09ae811a41ec5bbf1d704c02cf862518ef10e94` (imports). This is committed test code, not an execution result; CI runner diagnostics remain unavailable.

## 2026-12-10 — Durable staging recovery publisher adapter

- [x] Add a reusable bridge from `HostArgumentTransactionStagingStore` to the recovery coordinator publisher contract.
- [x] Reload the payload by the exact validated DomainIdentity, OperationID, and Fingerprint on every recovery invocation; do not capture staged bytes in process-local closure state.
- [x] Delegate mutation and durable receipt creation to an explicit Host callback, returning its opaque result token unchanged.
- [x] Cover successful payload loading/delegation, repeated reload behavior, missing-payload propagation, and invalid constructor dependencies.
- [ ] Execute focused tests, `gofmt`, `go test ./...`, `go test -race ./...`, and `go vet ./...` on Go 1.23 with actionable runner logs.
- [ ] Implement a production Office/COM adapter that atomically deduplicates the Host mutation and receipt by the operation identity; the generic bridge does not provide exactly-once external effects.


## 2026-12-10 — Explicit idempotency key at the fenced Host mutation boundary

- [x] Define a stronger Host adapter contract that receives the stable DomainIdentity, OperationID, Fingerprint, and Sequence idempotency key plus the recovery fencing epoch explicitly.
- [x] Add a compatibility bridge to the existing lease-backed coordinator interface so existing coordinator orchestration can use the stronger Host contract.
- [x] Cover exact key/epoch forwarding, invalid sequence/epoch rejection before Host mutation, nil adapter rejection, and Host receipt error propagation.
- [ ] Implement a concrete Office/COM or database Host adapter whose own transaction atomically validates epoch, deduplicates the key, compares state, applies the mutation, and persists its receipt.
- [ ] Run focused tests, gofmt, go test ./..., race, vet, and Windows Automation validation with actionable CI logs.


## 2026-12-10 — Atomic fenced adapter boundary validation

- [x] Reject nil/cancelled contexts, invalid operation requests, and incomplete before/after mutation descriptions before Host observation or mutation.
- [x] Validate Host-observed state conditions before exposing them to the coordinator.
- [x] Propagate cancellation that races with a completed Host apply call so the operation remains eligible for fresh-context reconciliation via its stable idempotency key.
- [x] Cover invalid observation, invalid input, cancellation, and Host error propagation.
- [ ] Run gofmt, focused tests, full test suite, race, vet, and Windows Automation validation on a Go 1.23 runner.


## 2026-12-10 — Atomic fenced Host adapter conformance

- [x] Add a test-only Host ledger model that commits fencing high-water, idempotency receipt, expected-state comparison, and state mutation under one critical section.
- [x] Verify same-key replay does not repeat the modeled effect.
- [x] Reject same-key/different-mutation reuse.
- [x] Reconcile an already-ExpectedAfter state without a repeated effect; fail closed on a third state.
- [x] Verify stale fencing epochs cannot overwrite a newer owner's state.
- [x] Exercise 24 concurrent retries and assert one modeled effect/receipt.
- [ ] Replace the in-memory model with adapter-specific database/Office integration tests that exercise the real Host transaction boundary and crash durability.
- [ ] Run gofmt, focused/full tests, race, vet, and Windows Automation validation on a Go 1.23 runner.


## 2026-12-10 — Host atomic adapter implementation contract

- [x] Specify the separation between GoVBA recovery receipts and authoritative Host idempotency receipts.
- [x] Document the database transaction algorithm: epoch high-water, unique idempotency key, mutation digest, expected-state compare, mutation, and receipt in one commit.
- [x] Define ambiguous cancellation/commit retry semantics and fail-closed third-state behavior.
- [x] Document why GoVBA journals, leases, and preflight fencing cannot make arbitrary Office/COM effects atomic.
- [ ] Implement and run conformance tests against a concrete transactional database or Office Host adapter, including crash-before/after-commit and multi-process races.


## 2026-12-10 — Atomic fixture rollback semantics

- [x] Defer fencing high-water advancement until the modeled Host transaction succeeds.
- [x] Preserve high-water on same-key/different-content and third-state rejection.
- [x] Add regression tests for rejected operations not partially committing fencing metadata.
- [ ] Run focused/full tests, race, vet, gofmt, and Windows Automation on a functioning Go 1.23 runner.


## 2026-12-10 — Atomic bridge lease integration

- [x] Make the atomic bridge implement both coordinator adapter interfaces without exposing an unfenced mutation path.
- [x] Fail closed when callers invoke the bridge through ordinary unfenced `ApplyMutation`.
- [x] Add an end-to-end recovery test using file-backed manifest, receipt, and lease stores.
- [x] Simulate Host commit followed by caller-visible cancellation before GoVBA terminal receipt publication.
- [x] Verify successor epoch recovery recognizes ExpectedAfter and does not repeat the Host effect.
- [ ] Validate with Go 1.23 CI, race detector, vet, gofmt, and Windows Automation when a runner is available.
- [ ] Replace the in-memory Host fixture with a concrete transactional database/Office Host implementation test.


## 2026-12-10 — Explicit Host fencing barrier

- [x] Add an optional Host-side epoch advancement capability to the atomic adapter bridge.
- [x] Invoke the Host barrier after lease validation during batch recovery and commit-decision processing.
- [x] Ensure successor leases fence delayed owners even when every mutation receipt is already terminal.
- [x] Test monotonic epoch advancement, same-epoch retry, stale epoch rejection, and no business side effects.
- [ ] Run Go 1.23 tests, race, vet, formatting, and Windows Automation on a functioning runner.


- [x] Make the Host fencing barrier mandatory for lease-backed coordinator construction; reject adapters that cannot publish the lease epoch independently of mutation application.


---

## 2026-12-14 — Main-branch development plan refresh

> Scope: this is a forward-looking execution plan based on the repository state inspected on 2026-12-14. It does not mark implementation or validation tasks complete merely because code has been merged. Work directly on `main`; do not create development branches or pull requests.

### P0 — Restore trustworthy validation first

**Latest observed CI blocker (2026-12-17):** Push run `50054489577` for `main` commit `d462fd5e0276bf74a6063f580cfda68d38230715` completed both jobs as failures in approximately two seconds. The Jobs API reports empty `runner_name`, empty `runner_group_name`, no steps, and no runner timestamps for either the Go 1.23 test job or Windows native Automation job. The log download endpoint returns `BlobNotFound`. This is evidence of failure before runner job steps were assigned, not evidence of a Go compilation or test assertion failure. Re-run attempts have the same symptom; source correctness remains unverified until a runner executes the workflow. The follow-up push run `50054919786` for this plan update reproduced the same pre-runner failure: both jobs ended in about two seconds with no runner identity and zero steps. The workflow definition itself declares ordinary `ubuntu-latest` and `windows-latest` runners and explicit diagnostic/artifact steps; none of those steps ran, so changing test commands or source code would not address the observed failure.

- [ ] Inspect the latest push-triggered Actions runs for the current `main` HEAD; record runner assignment, actual step execution, and downloadable logs rather than relying on the overall conclusion alone.
- [ ] Reproduce the current validation locally where Go 1.23 and the target platform are available; otherwise preserve the CI blocker explicitly and do not claim execution.
- [ ] Obtain actionable Linux and Windows runner results for formatting, `go test ./...`, `go test -race ./...`, `go vet ./...`, Windows native Automation tests, and supported Windows amd64/arm64 cross-compilation.
- [ ] Fix only evidenced workflow or source failures; keep infrastructure startup failures distinct from compiler/test failures.
- [ ] Record validation against the exact tested commit and rerun after any source change.

**Exit criteria:** the current main HEAD has inspectable step-level results for every required stage, or a narrowly documented external runner blocker with no false pass claims.

### P1 — Finish the Host atomic mutation boundary with a real adapter

- [ ] Turn the existing fenced adapter contract into a concrete adapter conformance suite that can be reused by database- or Office-backed implementations.
- [ ] Verify that the Host's own transaction atomically checks the fencing epoch, enforces the stable idempotency key and mutation fingerprint, compares expected state, applies the mutation, and persists the authoritative receipt.
- [ ] Add restart and crash-boundary tests for failure before Host commit, after Host commit but before GoVBA receipt publication, and during recovery retry.
- [ ] Add multi-process/concurrent-owner tests proving stale epochs cannot mutate state and same-key retries cannot repeat the external effect.
- [ ] Preserve fail-closed behavior for key/content conflicts, third-state observations, missing receipts, invalid epochs, and ambiguous outcomes.
- [ ] Keep the in-memory ledger explicitly classified as a test model; do not describe it as proof of a production Office/COM transaction.
- [ ] Document the concrete adapter's durability, isolation, receipt retention, and recovery guarantees before claiming production readiness.

**Exit criteria:** a real transactional Host implementation passes the shared conformance suite, including restart, ambiguous-commit, stale-owner, and concurrent-retry cases. If no concrete Host is available, leave this workstream open and document the integration boundary.

### P2 — Close durable staging and recovery lifecycle gaps

- [ ] Audit staging-store payload identity, root identity, manifest/WAL consistency, receipt lookup, and recovery-lease ownership as one end-to-end state machine.
- [ ] Add corruption, truncation, replacement, permission, disk-full, and interrupted-write tests where the platform permits deterministic injection.
- [ ] Verify that recovery reloads payload bytes by validated stable identity and never relies on process-local captured payload state.
- [ ] Exercise recovery across process restart and competing recovery owners, including lease expiry and successor fencing.
- [ ] Verify cleanup/retry behavior after partial resource release and ensure Close cannot report success while owned cleanup obligations remain.
- [ ] Keep path-identity checks documented as preflight diagnostics unless the implementation actually provides directory-handle-relative sandboxing.

**Exit criteria:** durable recovery tests demonstrate correct behavior across restart, corrupted/missing storage, ambiguous Host completion, and competing owners, with no duplicate Host effect.

### P3 — Complete native Automation lifecycle acceptance

- [ ] Run the public Subscribe → native Invoke → callback → Unsubscribe path on a functioning Windows runner, including ByRef write-back.
- [ ] Cover in-flight Invoke while Unadvise/Close begins, callback-initiated reentrant Unsubscribe, concurrent Close, and exactly-once COM owner release.
- [ ] Cover partial SAFEARRAY/interface decode failure followed by cleanup failure, source-STA-bound retry, and teardown ordering.
- [ ] Verify STA/MTA startup failure, message-pump failure, worker panic, queued waiter completion, and COM uninitialization error propagation.
- [ ] Audit every native test seam for package-global mutation; keep tests non-parallel until injection is instance-scoped.
- [ ] Run Windows amd64 native tests and supported architecture cross-compilation, alongside Linux full/race/vet checks.

**Exit criteria:** all public-path lifecycle and failure/retry tests execute on Windows with actual logs; cross-compilation and non-Windows suites are independently evidenced.

### P4 — Advance VBA language compatibility by complete semantic slices

**Stateful nested branch handoff:** `findStatefulBranchTarget` currently provides only lexical metadata (`owner`, top-level index, ancestor path, containing body, and label index). It is not an executable continuation. The next implementation must preserve each stateful ancestor as a runtime frame: entering a For/For Each body externally must bypass initialization, while reaching that construct's boundary must consult per-procedure-activation initialization state and raise VBA error 92 when required. Nested stateful ancestors must be entered from the innermost target outward without flattening loop bodies; For Each must retain the exact enumerator and cleanup obligation when already initialized. Do not wire the resolver into `jumpSignal`/`goSubSignal` until these boundary and unwind semantics are implemented and tested.

- [ ] Implement and test plain `Resume` retry semantics at the exact failed statement, distinct from already-covered `Resume Next` continuation paths.
- [ ] Complete the `Err` object lifecycle and error-number/source/description behavior across nested procedures, handlers, reset, and propagation.
- [ ] Close implicit default-member coercion gaps for expressions, assignments, argument binding, and object/value contexts without bypassing explicit default-member identity.
- [ ] Complete module-level Property and UDT/Enum member qualification, including visibility and ambiguity diagnostics.
- [ ] Continue cross-project reference import/export integration with `Option Private Module` filtering, multi-hop identity preservation, and transactional type-graph publication.
- [ ] Expand array/SAFEARRAY compatibility around bounds, omitted dimensions, ParamArray, Erase/ReDim Preserve, Variant-held arrays, and ByRef/ByVal edge cases.
- [ ] For each slice, add source-level interpreter tests, negative/diagnostic cases, and Windows Office VBA differential fixtures where reference behavior is required.

**Exit criteria:** each semantic slice has a bounded compatibility statement and end-to-end regression evidence; unsupported VBA behavior remains explicitly listed rather than implied compatible.

### P5 — Release and compatibility evidence

- [ ] Maintain a feature-by-feature VBA compatibility matrix separating implemented, tested, reference-differentially verified, partially implemented, and unsupported behavior.
- [ ] Add stable representative programs covering lexer/parser recovery, module resolution, procedure calls, arrays, classes/events, error handling, standard library, and Host Adapter boundaries.
- [ ] Establish reproducible benchmarks for parser, interpreter hot paths, Variant/array operations, and Host bridge overhead; use them to justify optimization.
- [ ] Define release gates for API compatibility, Go 1.23 support, platform builds, test/race/vet, documentation, and known semantic deviations.
- [ ] Publish no overall VBA/Office compatibility percentage unless it is derived from a defined and reproducible conformance corpus.

**Execution order:** P0 is a gate for trusting all subsequent changes. P1/P2 and P3 proceed as separate integration workstreams; P4 advances in bounded semantic slices; P5 consolidates evidence and release readiness. Each implementation batch should update status and handoff records on `main`.


## 2026-12-18 — Variant Put/Get record-boundary regression

- [x] Add a consolidated interpreter codec regression proving sequential Variant String then Variant Long records decode at the exact byte boundary in Binary and Random modes. Reuse `internal/interpreter/vba_variant_file_codec_test.go`; do not create a per-case test file.
- [ ] Execute focused codec tests, `go test ./...`, race, `go vet ./...`, and gofmt on a functioning Go 1.23 runner; record actual CI evidence.
- [ ] Continue the MS-VBAL §5.4.5.11–§5.4.5.12 audit across UDT members, fixed/dynamic arrays, Random record padding/length overflow, Binary positioning, and Get/Put coercion/error paths. Add tests to the existing file-I/O module test files.
- Evidence: regression commit `810693e1b2bb7aca34b59b11cf1cd1f465bbc89f`; status note commit `b9644af0acd507d0d7f661a70a7d25e0b0491984`. No test pass is claimed.


## 2026-12-18 — Random dynamic String array cases

- [x] Cover Random dynamic String array serialization with empty and non-empty elements, negative lower bounds, bound preservation, and record padding in the existing `vba_binary_codec_test.go`.
- [x] Reject truncated Random String length descriptors and the reserved 0xFFFF extended-length sentinel in dynamic arrays.
- [ ] Execute focused codec tests, `go test ./...`, race, `go vet ./...`, and gofmt on a functioning Go 1.23 runner; record actual CI evidence.
- [ ] Continue auditing MS-VBAL §5.4.5.11–§5.4.5.12 dynamic-array descriptors, multidimensional ordering, UDT serialization, and Get/Put coercion/error paths.
- Evidence: test commit `efd816adc874e015d88821c92d342eece9168947`; status commit `df3a507ac8b7fd3848b79d4eb935c9f138be8e7e`. No test pass is claimed.


## 2026-12-18 — Random dynamic-array encoder rejection boundaries

- [x] Extend the existing `internal/interpreter/vba_binary_codec_test.go` with negative cases for lower/upper bounds outside VBA Long, unsupported Object element subtype, and declared element subtype mismatch.
- [ ] Run focused codec tests, `go test ./...`, race, `go vet ./...`, and gofmt on a functioning Go 1.23 runner.
- [ ] Continue the MS-VBAL §5.4.5.11 Put / Get descriptor audit, including UDT-contained dynamic arrays and exact variable-length payload consumption.
- Evidence: test commit `8c185e168f08ac2b28e1473fc4e458d568412bdf`. No test pass is claimed.


## 2026-12-18 — consumed-byte-aware Random dynamic-array decoding

- [x] Added `decodeVBAFileDynamicArrayWithConsumed`, preserving the existing padding-tolerant decoder wrapper while exposing the exact end offset of the descriptor and variable-length element payload.
- [x] Added focused tests for fixed-width Long, variable-width String, and variable-width Variant elements, with a sentinel following field to prove that the returned offset does not consume subsequent bytes.
- [ ] Integrate the consumed-byte API into a containing-record decoder only after the actual MS-VBAL UDT/Put record grammar is verified; do not assume dynamic arrays are legal UDT members.
- [ ] Run focused codec tests, full Go tests, race, vet, and Windows Office differential checks on an available runner. No test pass is claimed while Actions has no assigned runner.
- Evidence commits: `4e795dc6c6cf398a243d7f78e7aa783c66199e70`, `b973d52969a0c3dd88005252edec21a399fcb7a0`.


## 2026-12-18 — Variant-array descriptor edge cases and UDT protocol confirmation

- [x] Added Random dynamic Variant-array coverage for Empty and Null elements, whose elements consist only of their two-byte VarType descriptors.
- [x] Added rejection coverage for an unsupported VarType descriptor inside a dynamic Variant array.
- [x] Confirmed from MS-VBAL Put/Get semantics that UDT members are serialized in declaration order, with no padding between members, and a dynamic array member carries its own descriptor (2 + 8 × rank). Binary mode applies the corresponding UDT-member rules while omitting the outer record framing.
- [ ] Implement a declaration-order streaming UDT codec for variable-width members without weakening the existing fixed-offset layout API. It must account for fixed strings, Variant members, nested UDTs, fixed arrays, and dynamic arrays, and report exact bytes consumed.
- [ ] Add protocol tests in the existing UDT test file; verify record-length overflow/underflow and malformed dynamic-array descriptors.
- [ ] Execute focused/full tests on a functioning runner. No CI pass is claimed.


## 2026-12-18 — dynamic-array descriptor boundary coverage

- [x] Added malformed descriptor tests: missing/zero rank, rank above 60, truncated dimension metadata, zero element count, and upper-bound overflow beyond VBA Long.
- [x] Added a positive boundary test for the protocol maximum of 60 dimensions, including non-zero/negative lower bounds and exact consumed-byte accounting.
- [ ] Next: implement a separate declaration-order UDT stream codec. Preserve the fixed-offset API; support dynamic-array members with descriptors, variable-length strings/Variant members, nested UDTs, and exact consumed lengths.
- [ ] Run focused/full Go tests and Windows Office differential tests on a runner. No CI pass is claimed.


## 2026-12-18 — declaration-order UDT streaming codec (initial subset)

- [x] Added independent `VBAUDTStreamLayout` / `VBAUDTStreamField`; fixed-offset `VBAUDTLayout` remains unchanged.
- [x] Added Random-mode sequential encoding/decoding for scalar fields, variable-length String fields, Variant fields, and nested UDT fields.
- [x] Decoder reports exact consumed bytes; sequential members are emitted without alignment gaps.
- [x] Added focused tests in the existing `vba_udt_layout_test.go` for exact wire bytes, declaration order, nested declaration identity, trailing bytes, and malformed values.
- [ ] Remaining stream protocol surface: dynamic/fixed array members, full UDT field matrix, Binary-mode behavior, extended-length strings, and broader Microsoft conformance fixtures.
- [ ] Validate with `gofmt`, focused/full Go tests, and Windows Office differential tests when a runner is available.


## 2026-12-18 — UDT stream dynamic-array members

- [x] Added dynamic-array members to the independent UDT Random stream layout.
- [x] Dynamic-array element support reuses the validated descriptor codec for scalar values, variable-length Strings, and Variant elements.
- [x] Preserves rank, lower bounds, element order, and exact consumed-byte accounting when followed by another UDT field.
- [x] Added coverage for multidimensional Long arrays, String arrays, Variant arrays, malformed descriptors, and wrong member values in the existing UDT layout test file.
- [ ] Still outstanding: fixed arrays in stream layout, nested UDT array elements, arrays of fixed-length strings, Binary-mode UDT stream, extended-length String forms, and full protocol conformance.
- [ ] CI jobs still require an available runner before test execution can be confirmed.


## 2026-12-18 — fixed arrays in UDT stream layout

- [x] Added explicit fixed-array metadata to the independent declaration-order UDT stream field.
- [x] Fixed arrays encode/decode without a runtime descriptor; bounds are part of the declared layout, and values must match them.
- [x] Supports fixed-width scalar elements and fixed-width ASCII String elements; uses the established fixed-array codec for row-major ordering and element validation.
- [x] Added round-trip tests for non-zero/negative bounds, Long elements, fixed-width String padding, following fields, exact consumed bytes, and malformed/truncated layouts.
- [x] Snapshot array-bound metadata when constructing the stream layout.
- [ ] Still outstanding: nested UDT array elements, dynamic UDT arrays, Binary-mode stream codec, extended-length String representations, and broader protocol conformance.
- [ ] CI runner is still unavailable; formatting, compilation, and tests need execution on a runner.


## 2026-12-18 — nested UDT elements in fixed stream arrays

- [x] Added ElementNested metadata for fixed arrays whose element type is a UDT stream layout.
- [x] Encode validates allocated array shape, exact declared bounds, element UDT type identity, and serializes each element in row-major order.
- [x] Decode processes each nested element sequentially, preserving variable-length child members and exact total consumed bytes.
- [x] Added tests in the existing UDT layout test file for multidimensional bounds, nested scalar/String members, trailing data, following fields, and invalid element declarations/types.
- [ ] Remaining: dynamic arrays of UDT elements, Binary-mode UDT stream, extended-length String descriptors, and broad Microsoft conformance coverage.
- [ ] Go formatting/compilation/tests and Windows Office differential tests remain unverified until Actions runners are available.


## 2026-12-18 — dynamic arrays of nested UDT values

- [x] Dynamic UDT array fields can declare an ElementNested stream layout.
- [x] Encoder writes the standard Random dynamic-array rank/count/lower-bound descriptor, followed by each nested UDT in declaration order.
- [x] Decoder restores multidimensional bounds and advances by each child UDT's exact consumed length.
- [x] Added round-trip and invalid-input coverage in the existing vba_udt_layout_test.go.
- [ ] Remaining: Binary-mode UDT stream codec, extended-length String descriptors, full field-type compatibility matrix, and Microsoft differential conformance tests.
- [ ] CI runner availability and actual Go test execution remain unresolved.


## 2026-12-18 — Nested UDT stream metadata validation

- [x] Revalidate nested stream UDT declarations after snapshotting when used as direct members or nested-array element layouts.
- [x] Add both regression cases to the existing `internal/interpreter/vba_udt_layout_test.go`; keep UDT stream tests grouped in this file.
- [ ] Execute focused UDT stream tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner.
- [ ] Continue the MS-VBAL UDT/Put/Get field-matrix audit and validate against Microsoft-compatible fixtures. This focused correction is not full protocol coverage.
- Evidence commits: `d42004a74892f167e0675d247693f8af41085f18`, `26525f994bdb5a4c976f08aa6f0f2d9d509b1bac`. No test pass is claimed.


## 2026-12-18 — nested UDT leaf-field validation follow-up

- [x] Validate leaf member declarations while snapshotting nested UDT stream layouts, including members of nested array-element layouts.
- [x] Reuse the existing UDT test file for mutation regression coverage.
- [ ] Run focused UDT tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner; no test pass is claimed.
- Evidence commit: `86b85851914b0cb1d2ac93866fef0fee96147ae8`.


## 2026-12-18 — Bare Resume in While/Wend body

- [x] Added the body-retry regression to the consolidated `internal/interpreter/on_error_test.go`, asserting exact-statement retry, preserved While continuation, non-replayed prefix effects, per-iteration tail effects, Err.Number, and frame cleanup.
- [ ] Execute focused interpreter tests, `go test ./...`, `go vet ./...`, race tests, and gofmt on a functioning Go 1.23 runner.
- [ ] Differentially verify While/Wend Resume behavior against MS-VBAL §5.4.4.2 and extend the matrix to nested loop/GoSub interactions where normative behavior requires it.
- This is a targeted coverage addition, not a claim of complete On Error or 100% VBA protocol conformance.


## 2026-12-18 — Resume Next in While/Wend body

- [x] Added a consolidated interpreter regression for Resume Next after a fault inside an active While body; asserts exact statement skipping, subsequent body execution, retained loop continuation, per-iteration side effects, Err.Number, and frame cleanup.
- [ ] Run focused interpreter tests and the full Go 1.23 suite, vet, race, and gofmt on a functioning runner.
- [ ] Continue cross-product checks for Resume/Resume Next with nested loops, GoSub, and handler re-entry, based on MS-VBAL normative behavior.
- This is a targeted test-matrix increment, not a claim of 100% VBA protocol coverage.


## 2026-12-18 — Variant and UDT failed-Get atomicity

- [x] Add partial-read regressions for Random Variant String and Binary/Random UDT destinations in the existing `internal/interpreter/get_put_file_test.go`; assert the original destination remains unchanged after `io.ErrUnexpectedEOF`.
- [ ] Execute focused Get tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner; do not infer a pass from a queued/missing workflow run.
- [ ] Continue the Get shape matrix with Binary dynamic arrays and complete-record malformed Variant/UDT payloads; preserve same-module test consolidation.
- Evidence: test commit `29db45da69049d20ff18c7a6d13dd718c5b40250`; no push workflow run was returned immediately after the code commit.


## 2026-12-18 — Binary dynamic Variant array partial-Get atomicity

- [x] Add a Binary dynamic Variant-array regression with a complete first element and truncated second element payload; assert `io.ErrUnexpectedEOF` and verify all destination elements remain unchanged.
- [x] Keep the test in the existing `internal/interpreter/get_put_file_test.go`; do not create another test file for the same module.
- [ ] Run focused Get tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner; no passing result is claimed before execution.
- [ ] Continue with malformed complete-element Variant descriptors/payloads, homogeneous dynamic array shapes, and nested UDT/array commit-boundary audit.
- Evidence: test commit `a0dd49dc178d3677fc04dffa2fa0acfadf0e55e9`.

## 2026-12-18 — top-level Binary Variant array subtype matrix

- [x] Add a consolidated codec-level test covering all 13 scalar Variant file descriptors in one Binary-mode array.
- [x] Assert exact wire concatenation, decoded value equality, subtype identity, negative lower-bound retention, and every truncated-prefix rejection.
- [x] Keep Binary and Random Variant array codec cases together in `internal/interpreter/vba_binary_codec_test.go`.
- [ ] Execute focused codec tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner; do not mark verification complete based on Actions scheduling failures.
- [ ] Remaining protocol work: audit all MS-VBAL §5.4.5.11 descriptor cases against authoritative byte fixtures, including invalid/reserved descriptors, destination-shape constraints, and exact Get record boundaries.
- Evidence commit: `b689d43297c0ce4659fb19d990e28bb920bbcaa2`; no test pass is claimed.


## 2026-12-18 implementation increment — Random malformed Variant descriptor record boundary

- [x] Extend the existing malformed Random Variant-array Get atomicity regression to assert that the stream position advances to the next fixed-record boundary after a complete record is read and its Variant descriptor is rejected.
- [x] Keep the assertion in `internal/interpreter/get_put_file_test.go`; no additional test file is introduced.
- [ ] Execute focused Get tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner. CI failures without assigned runners/step logs remain non-blocking and are not test-pass evidence.
- LP-03/LP-05/LP-06: closes one record-pointer observation gap for malformed complete Random Variant-array records. It does not establish full Get/Put protocol coverage.


## Validation log — Random malformed Variant descriptor record boundary

- Test commit: `28ec673e529e3a0039bf9e07950229fa0996b98a`.
- Push workflow #24628 (run ID `50280487286`) completed with both Go 1.23 jobs failed. GitHub returned `steps: null` and `logs_url: null` for both jobs; this does not establish a source-level test failure or a passing test result.
- Plan commits: `99a76168b12b17b8592769d9cbaf387404753bcf` and `309a1877565f394a0c3b6575e4bcd3c984399bc0`.
- CI remains non-blocking. Next: extend Random Get record-boundary checks to nested UDT/dynamic-array fields and continue the MS-VBAL §5.4.5.11 descriptor matrix audit. Keep all related Get/Put regressions in `internal/interpreter/get_put_file_test.go`.


## 2026-12-18 implementation increment — nested UDT Random Get decode failure

- [x] Add a Random Get regression for a parent UDT containing a nested UDT with a fixed ANSI String whose bytes fail the configured default ASCII codec.
- [x] Assert the nested String, nested scalar sibling, and parent trailing field all remain unchanged after decode failure.
- [x] Assert the complete fixed-length record has been consumed and the stream remains at the next record boundary.
- [x] Keep the regression in `internal/interpreter/get_put_file_test.go`; do not add another test file.
- [ ] Execute focused Get tests, `go test ./...`, race, vet, and gofmt on a functioning Go 1.23 runner; no passing result is claimed until execution is observed.
- LP-03/LP-05/LP-06: adds nested-UDT malformed text/atomicity/record-pointer evidence. This is one targeted matrix case, not complete UDT or VBA protocol coverage.


## 2026-12-18 implementation increment — Random dynamic UDT array decode failure

- [x] Add an integration regression for a Random dynamic UDT array whose first element contains an invalid fixed-String byte.
- [x] Assert descriptor-derived bounds, all existing element fields, and UDT declaration identity remain unchanged after decode failure.
- [x] Assert the complete descriptor-plus-payload record is consumed and the stream reaches the next record boundary.
- [x] Keep the case in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Run focused test, full Go suite, race, vet, and gofmt on a functioning Go 1.23 runner; do not claim a pass without execution evidence.
- LP-03/LP-05/LP-06: adds one dynamic UDT-array malformed-element atomicity and pointer case. Descriptor rank/bounds matrix and nested dynamic UDT array combinations remain open.


## Validation log — Random dynamic UDT array decode failure

- Test commit: `9efd8843127b289687c946378cc449d26bd5c8d7`.
- Push workflow #24636 (run ID `50280938536`) completed with both Go 1.23 jobs failed. GitHub again returned `steps: null` and `logs_url: null`; the failure cause is unavailable and must not be attributed to the source change without logs.
- Plan commits: `25c4485ed9088bca644f6576b06354b5938f558a` and `da2a20ef526db03470e169c31588dda23f40a11c`.
- CI remains non-blocking; no test pass is claimed. Next: add malformed/truncated descriptor and multi-dimensional bounds cases for dynamic UDT arrays, then cover Binary UDT array behavior where supported.


## 2026-12-18 implementation increment — dynamic UDT array descriptor matrix

- [x] Add malformed descriptor cases for short rank, zero rank, rank above the supported limit, truncated dimension metadata, zero-sized dimensions, VBA Long upper-bound overflow, and truncated element payload.
- [x] Add a two-dimensional dynamic UDT array decode case with non-zero/negative lower bounds and verify all decoded element values and both dimensions.
- [x] Keep descriptor and Random Get regressions consolidated in `internal/interpreter/get_put_file_test.go`.
- [ ] Execute focused tests, full Go suite, race, vet, and gofmt on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05: strengthens descriptor validation and multidimensional dynamic UDT array evidence. It does not close Binary UDT array parity or the complete VBA protocol matrix.


## Validation log — dynamic UDT array descriptor matrix

- Test commit: `826cf68b2b36d9ceda5d1c9b4d542e47b1d5ff58`.
- Push workflow #24641 (run ID `50281106009`) completed with both Go 1.23 jobs failed; GitHub returned `steps: null` and `logs_url: null` for both jobs. The cause remains unavailable. No test pass is claimed.
- Plan commits: `75ce428ce31bed7eb6f54ebbc5f0fa0b90eb0efd` and `de1ca28dd8e52cd770d1252e7ead585f95b91f31`.
- CI remains non-blocking. Next: audit Binary-mode UDT arrays and test malformed descriptor behavior through the public Get path, then revisit whether the current descriptor representation is a documented compatibility behavior or an implementation-specific extension.


## 2026-12-18 implementation increment — Binary/Random fixed UDT array partial-read atomicity

- [x] Add a shared-mode integration regression for Binary and Random Get of a fixed UDT array with a stream that returns a partial payload and then EOF.
- [x] Assert the destination array retains its original negative lower bound and every field of every element after the failed read.
- [x] Keep the test in `internal/interpreter/get_put_file_test.go`, beside the existing UDT Get/Put protocol cases.
- [ ] Execute the focused test and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: adds fixed UDT array short-read atomicity evidence for both Binary and Random. Malformed value decoding after a complete array payload and public dynamic UDT descriptor Get cases remain open.


## Validation log — Binary/Random fixed UDT array partial-read atomicity

- Test commit: `ece00c38aa851da43eaf5d9d8742b5b906e1f71e`.
- Push workflow #24646 (run ID `50281342763`) completed with both Go 1.23 jobs failed. GitHub returned `steps: null` and `logs_url: null` for both; cause unavailable, no test pass claimed.
- Plan commits: `57759aa4d3ae0a8b833ed959698d4d2f16836491` and `ff82b47873f87b4e7b2c5f80d23ab5d9bb455d07`.
- CI remains non-blocking. Next: verify Binary and Random dynamic UDT-array error behavior through public Get statements, including malformed descriptors and complete-payload field decode errors.


## 2026-12-18 implementation increment — public Random Get malformed dynamic UDT descriptor

- [x] Exercise a zero-rank dynamic UDT-array descriptor through the public Random `Get` statement, not only the decoder helper.
- [x] Assert malformed input leaves existing array bounds, element values, and UDT declaration identities unchanged.
- [x] Assert the complete fixed-length Random record is consumed and the stream reaches the next record boundary despite decode failure.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: closes one public Random malformed-descriptor case. Binary dynamic UDT-array support/semantics and the remaining malformed descriptor matrix through public Get remain open.


## Validation log — public Random malformed dynamic UDT descriptor

- Test commit: `34162966c8a692412e09d0fa23c2dfe20903436b`.
- Push workflow #24651 (run ID `50281602811`) completed with both Go 1.23 jobs failed. GitHub returned `steps: null` and `logs_url: null`; failure cause unavailable and no test pass is claimed.
- Plan commits: `6b27b9806f9874a2d7a481fe7e594514f18ba30c` and `50bb915d4983a8ddf1f139d3475f41cccdb03401`.
- CI remains non-blocking. Next: public Get coverage for additional descriptor corruption (rank truncation, excessive rank, dimension overflow/truncation), then investigate Binary dynamic-array protocol semantics before asserting parity.


## 2026-12-18 implementation increment — public Random dynamic UDT descriptor corruption matrix

- [x] Cover truncated rank, rank above 60, truncated dimension descriptor, zero dimension count, and VBA Long upper-bound overflow through the public Random `Get` statement.
- [x] For each malformed descriptor, assert the pre-existing dynamic array bounds, element values, and UDT identities remain unchanged.
- [x] For each malformed descriptor, assert the fixed-length Random record is consumed to its record boundary.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: extends public Random descriptor failure coverage. Other dimension/product overflow cases, Binary dynamic UDT array semantics, and normative specification confirmation remain open.


## Validation note — descriptor overflow fixture correction

- Test commit: `06f00c3552c32a34f796b3f3cfed885f30e4e1e1`; follow-up fixture correction: `387287a00decc4b2bb826906193af6ae7394e6ab`.
- Corrected the upper-bound overflow fixture to use a dimension count of 2 with lower bound `INT32_MAX`; count 1 would end exactly at `INT32_MAX` and would not exercise overflow.
- Workflow #24656 (run ID `50281808581`) for the initial matrix commit failed in both Go 1.23 jobs; GitHub exposed no steps/logs. The fixture correction commit has no associated workflow run in the returned push runs, so validation remains unverified.


## 2026-12-18 implementation increment — public Random multidimensional UDT element-count overflow

- [x] Add a public Random `Get` malformed descriptor case with two individually valid dimensions whose product exceeds the host slice capacity.
- [x] Keep the declared destination array intact and verify original bounds, values, UDT identities, and record-boundary advancement on failure.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: adds public-path coverage for descriptor-derived element-count overflow. Binary dynamic UDT member semantics are now covered in both modes; full normative clause-by-clause mapping remains open.


## 2026-12-18 implementation increment — public multidimensional dynamic UDT Random round trip

- [x] Exercise a two-dimensional dynamic UDT array through public Random `Put` and `Get` statements.
- [x] Assert the serialized rank/count/lower-bound descriptor bytes, including non-zero and negative lower bounds.
- [x] Verify reconstructed bounds, all four element values, and each element's UDT declaration identity.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: extends public protocol-path coverage from one-dimensional to multidimensional dynamic UDT arrays.

## Binary versus Random dynamic UDT array audit

- [x] Confirm existing public-path coverage for fixed-layout UDT arrays in both Binary and Random modes.
- [x] Confirm the specialized dynamic UDT rank/bounds descriptor encoder/decoder is documented and exercised as a UDT-member representation in both Random and Binary modes.
- [ ] [x] Determine and document normative Binary-mode dynamic UDT array behavior; UDT-contained dynamic arrays retain their descriptor in Binary mode, unlike top-level arrays.
- [ ] Map these behaviors to authoritative VBA/VBA file-I/O protocol clauses; implementation tests alone do not establish normative 100% coverage.

## Validation log — multidimensional dynamic UDT descriptor overflow

- Test commit: `dd56393b2b3f742b07f43acfe5b6795807f13102`; Workflow #24662 (run ID `50282050070`) completed with both Go 1.23 jobs failed. GitHub returned no job steps or logs; failure cause is unknown.
- The follow-up multidimensional round-trip test commits are `af72e08c3b7878a15e2ab399f2979903ddc91a2c` and `0ba43fc31afd39619b5121b225e983907586d4fe`. No push workflow was returned for the latest test commit; validation remains unverified.
- CI failures remain non-blocking; no passing test run is claimed.


## 2026-12-18 implementation increment — nested UDT fields in dynamic Random arrays

- [x] Add a public Random `Put`/`Get` round trip for a dynamic array whose UDT element contains a nested UDT field and a trailing scalar field.
- [x] Assert descriptor bytes and negative lower-bound reconstruction.
- [x] Verify nested child values, parent scalar values, and parent UDT identity for every element.
- [ ] Run focused and broader Go validation on a functioning Go 1.23 runner; no pass is claimed until observed.
- LP-03/LP-05/LP-06: extends dynamic UDT record coverage to nested UDT fields. Nested dynamic-array fields and authoritative clause mapping remain open.


## 2026-12-18 implementation increment — Binary dynamic nested-UDT array member parity

- [x] Extend the existing nested dynamic UDT array stream-layout test to cover Binary as well as Random mode.
- [x] Assert Binary/Random member-byte parity, multidimensional bounds, nested values, exact consumption, trailing-byte preservation, and every truncated Binary prefix.
- [x] Keep the test in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Runtime validation pending an assigned Go 1.23 runner; no test pass is claimed.
- Evidence: test commit `94e47730867a4c16fcc5f18ccff60f2a9c844da8`; plan/addendum commit `80101dd72646a5c82d2e320000834b5a7da31877`.
- Protocol basis: MS-VBAL §5.4.5.11 UDT declaration-order member serialization; see the linked normative references in `DEVELOPMENT_PLAN_ADDENDUM_2026-12-18_LANGUAGE_PROTOCOL_COVERAGE.md`.


## 2026-12-18 implementation increment — malformed dynamic nested-UDT descriptor parity

- [x] Extend the existing malformed descriptor matrix to exercise both Random and Binary decoders.
- [x] Cover rank, dimension metadata, VBA Long bounds, allocation-limit, and truncated nested payload failures.
- [x] Keep tests consolidated in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Runtime verification pending: current Actions jobs fail before runner allocation; do not interpret this as a test pass or as a source regression.
- Evidence: test commit `40a27cd662e35c69f3e48492238696b2a84410da`; addendum commit `1a67e302a3edc1bbfa6bc10e8cc1b74d74b2393c`.


## 2026-12-18 implementation increment — Binary dynamic Variant arrays inside UDT members

- [x] Decode the dynamic Variant-array UDT member through Binary mode as well as Random mode.
- [x] Verify all supported scalar Variant subtypes and values, bounds, following member, exact consumed extent, and trailing sentinel.
- [x] Exercise malformed Variant element descriptors through both mode decoders.
- [x] Keep coverage in the existing `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Runtime validation pending a functioning Go 1.23 runner; no pass is claimed.
- Evidence: test commit `ae7482ff189b8c1480a77fc5955b1677745cee23`; addendum commit `e880ef793c42d25ee571f8582c2ba1bedc23e5f2`.


## 2026-12-18 implementation increment — multidimensional Binary dynamic Variant UDT arrays

- [x] Extend the existing multidimensional dynamic Variant-array UDT test to execute a successful Binary decode, not only Binary truncation rejection.
- [x] Verify two-dimensional bounds, row-major element values and subtypes, following UDT member, exact consumed byte count, and trailing sentinel preservation.
- [x] Retain exhaustive truncated-prefix checks for both Binary and Random decoders in the same test.
- [x] Keep all related cases in `internal/interpreter/vba_udt_layout_test.go`; no new test file.
- [ ] Runtime validation remains unverified; recent Actions jobs fail before runner allocation. No passing test result is claimed.
- Protocol basis: MS-VBAL Put Statement specifies the Binary exceptions for top-level arrays and strings, while explicitly retaining the descriptor for a dynamic array inside a UDT. See <https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement> and <https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69>.
- Test commit: `16d13b9b9be4f03ccb12a51965b7ff0fa616c4c4`.


## 2026-12-18 implementation increment — dynamic String arrays in UDTs, Binary and Random

- [x] Extend the existing dynamic String-array UDT boundary test to round-trip the maximum supported ordinary 16-bit length through Binary mode, verifying the following UDT field and exact stream consumption.
- [x] Extend dynamic String-array parity/truncation coverage to both Random and Binary decoders, checking every truncated prefix is rejected without reporting partial consumption.
- [x] Verify successful Random decoding, array bounds, element values, and trailing sentinel preservation alongside the existing Binary decode.
- [x] Keep the cases consolidated in `internal/interpreter/vba_udt_layout_test.go`.
- [ ] Runtime test execution remains unverified; CI runner failures do not block further protocol work.
- Normative basis: Microsoft VBA Put/Get documentation states that Binary mode inherits Random rules for strings that are elements of UDTs; the no-length-prefix exception applies only to variable-length strings that are not UDT elements. The UDT string array's element-level 16-bit length prefixes therefore remain in Binary mode. See https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement.
- Test commit: `dfca161bab641ed5ddf5c5ee8ef5919d16bc30ae`.


## 2026-12-18 implementation increment — Binary Variant String length descriptor correction

- [x] Correct Variant String serialization so the two-byte string-length descriptor is retained in both Random and Binary modes, after the two-byte VarType descriptor.
- [x] Correct Variant String decoding to consume the length-prefixed payload in both modes; keep the no-length Binary exception scoped to standalone variable-length String variables.
- [x] Add codec-level Binary/Random wire-format, round-trip, exact-consumption, and trailing-sentinel coverage.
- [x] Update public source-level Binary Put/Get expectations, including a pre-sized destination and Windows-1252 payload; preserve the distinct top-level String Binary test that has no length prefix.
- [x] Remove a duplicate Go test function declaration in the same public file while retaining both destination initialization scenarios under distinct test names.
- [ ] Runtime validation remains unverified. GitHub Actions jobs have been failing before runner allocation; CI failure does not block continued implementation.
- Normative basis: Microsoft VBA Put/Get documentation separately specifies the Variant VarType descriptor and the two-byte String length for a Variant of VarType 8. The Binary exception removes the length descriptor for a variable-length String variable that is not a UDT element; it does not remove the Variant String payload's own length field. References: https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement.
- Implementation commits: `d06f0f4b865efdc6e1d283a36a7ed065999ca2c7`, `41f636c741e45052ec46098177aad02af65681c4`, `878966b9769eb780a411ef47bcb5c759954a46f9`, `623ff6d94b3d4b7f7fe03f4814bde7e918d7f844`, `a31cfad24e98f4afe8e4243646c20f4aee3df87f`.


## 2026-12-18 protocol clarification — Variant String mode-specific framing (supersedes prior increment)

- [x] Reconcile the Office VBA Put/Get help text with the normative MS-VBAL §5.4.5.11 Variant Data File Type Descriptors and Binary File Data Formats table.
- [x] Apply the normative mode-specific rule: Variant String emits/consumes the two-byte VarType descriptor in both modes; its String payload has a 16-bit length prefix in Random mode and no length prefix in Binary mode.
- [x] Restore the Binary Variant String codec behavior; retain Random length-prefixed behavior.
- [x] Add a focused codec test asserting both exact wire layouts, round-trip values, exact consumption, and trailing sentinel preservation.
- [x] Align public Binary Put/Get and Windows-1252 fixtures with the normative Binary layout; keep the Random Windows-1252 fixture length-prefixed.
- [x] Rename a duplicate public test function so both destination initialization cases remain covered without duplicate Go declarations.
- [ ] Runtime validation is still pending; CI jobs fail before runner allocation. No passing test result is claimed.
- Normative authority: MS-VBAL §5.4.5.11 explicitly tables the Variant String payload as length-prefixed in Random and unprefixed in Binary. The earlier increment's claim that Binary Variant String retains the length prefix is superseded and must not be used as protocol guidance. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.
- Corrective commits: `b13dc259c7d78836640324285c354be25c7aeb54`, `85ef5118ad2a4a0018353e9a85437dfbe09f168f`, `85d75a5cad3a4505b0aef72526f69c43dfa52a4a`, `e949e6a81461a7ef831311f742c805b82c4144d8`.


## 2026-12-18 test refinement — Binary Variant String destination sizing

- [x] Ensure the public Binary Variant String Get test initializes a String-valued Variant destination with the known payload width before reading, because Binary framing has no payload length descriptor.
- [x] Preserve the separate Random Variant String case that can initialize from Empty because Random framing carries the 16-bit length.
- [x] Keep the public test in `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Runtime execution remains pending a functioning CI runner.
- Follow-up commit: `bb13111a3c9b031fd06c956743be5021a5c407b8`.


## 2026-12-18 implementation increment — Variant String truncation matrix

- [x] Extend the existing `TestVBAFileVariantStringUsesModeSpecificLengthDescriptor` to exhaust every strict prefix of the exact Binary and Random wire records.
- [x] Verify all truncated prefixes fail without reporting partial byte consumption.
- [x] Retain exact mode-specific wire bytes, successful round-trip, exact consumed length, and trailing sentinel checks.
- [x] Keep tests consolidated in `internal/interpreter/vba_variant_file_codec_test.go`; no new test file.
- [ ] Runtime test execution remains unverified because Actions jobs fail before runner allocation.
- Normative basis: MS-VBAL §5.4.5.11 Variant String file representation and the Binary/Random exceptions. See https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.
- Test commits: `a5e8ca8274f27975b2a740cd8a734dedea1d06fa`, `671a2dc5318b6997086b5fdc8d9477a7fa80eeaf`.


## 2026-12-18 implementation increment — Variant String array mode framing

- [x] Add a two-element Variant-array fixture with non-zero lower bound and unequal String lengths.
- [x] Assert exact Binary element records: each element has its own two-byte VarType descriptor and no String length prefix.
- [x] Assert exact Random element records: each element has its own two-byte VarType descriptor and 16-bit String length prefix.
- [x] Decode both modes and verify row-major element values and preserved destination bounds via non-zero lower bound lookups.
- [x] Exercise every strict prefix of each encoded array and require decode failure.
- [x] Consolidate coverage in `internal/interpreter/vba_variant_file_codec_test.go`; no new test file and no runtime behavior change.
- [ ] Runtime test execution remains unverified; previous Actions jobs failed before runner allocation.
- Normative basis: MS-VBAL §5.4.5.11 Variant String payload framing differs between Random and Binary; array elements use per-element Variant descriptors. https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca.
- Test commit: `c2de146e88e5ca01d8d2daa485b124a6dc0fddb0`.


## 2026-12-18 implementation increment — Multidimensional Variant String arrays

- [x] Add 2-D Variant String array fixtures with mixed lower/upper bounds and four unequal String lengths.
- [x] Verify Binary and Random round trips at every coordinate, exercising row-major traversal and destination-bound preservation.
- [x] Truncate the final element in each mode after an earlier prefix has decoded; require the decoder to return an error.
- [x] Verify the caller's destination array remains unchanged after a late-element failure (no partial result is published).
- [x] Keep tests in `internal/interpreter/vba_variant_file_codec_test.go`; no new test file and no runtime code change.
- [ ] Runtime execution remains unverified; recent Actions jobs have failed before runner allocation.
- Test commit: `d1caa09f903316d24d17a4dc1ee0128b3caded77`.


## 2026-12-18 implementation increment — Adjacent Variant String array records

- [x] Add adjacent, differently sized Variant String array records in a single byte stream.
- [x] Exercise Binary and Random framing with distinct lower bounds and unequal String lengths.
- [x] Decode each record from its exact byte range and verify the following record remains independently decodable.
- [x] Verify the encoded byte ranges are unchanged; this is a codec-level boundary test, not a claim about stream cursor behavior in the public Get statement.
- [x] Reuse `internal/interpreter/vba_variant_file_codec_test.go`; no additional test file or runtime change.
- [ ] Runtime test execution remains unverified pending a functioning Actions runner.
- Test commit: `542e8cfe5fee8992d87a6470c130f0db7a3f4014`.


## 2026-12-18 implementation increment — Successful Random Get cursor boundary

- [x] Add a successful Random Get cursor test for out-of-order explicit record reads (2, 1, 3).
- [x] Verify each read returns exactly the selected fixed-length record.
- [x] Verify the stream cursor after each successful read is the byte offset immediately following that record, i.e. the next record boundary.
- [x] Reuse `internal/interpreter/binary_file_io_test.go`; no new test file and no runtime behavior change.
- [ ] Runtime execution remains unverified until a GitHub Actions runner executes the test jobs.
- Test commit: `52c52a82bf57b807e24586357a1841df1de9576b`.


## 2026-12-18 — Random Put explicit-to-implicit record progression

- [x] Add an interpreter-level regression proving `Put #file, 3, value` positions the next omitted-record `Put #file,, value` at record 4, not record 1 or record 3.
- [x] Assert sparse preceding records remain zero-filled, both payloads land at their exact fixed-record offsets, and the final cursor is at the start of record 5.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute the focused Random Get/Put tests and full Go suite on a functioning runner; current Actions runner-startup failures remain non-blocking.
- LP-03/LP-05: closes a statement-level explicit-Put → implicit-Put pointer progression case. It does not claim complete Random file protocol coverage; record padding, all coercion/type combinations, and reference-runtime validation remain open.


## 2026-12-18 — Exhaustive Variant file descriptor domain

- [x] Add an exhaustive test over all 65,536 possible 16-bit Variant file descriptors.
- [x] Assert every descriptor in the implementation's MS-VBAL descriptor table is recognized, and every other bit pattern is classified as an unknown descriptor (including non-zero high bytes).
- [x] Reuse `internal/interpreter/vba_variant_file_codec_test.go`; no new test file.
- [ ] Execute the focused Variant file codec tests and full Go suite on a functioning runner; source is committed but execution remains unverified until real runner steps/logs are available.
- LP-03/LP-06: closes exhaustive descriptor-domain recognition coverage. It does not independently validate every recognized subtype's payload layout or claim complete Variant serialization protocol coverage.

## 2026-12-18 — Variant array malformed-element atomicity

- [x] Add Binary/Random regression for a complete valid first Variant element followed by an undefined second descriptor; assert the existing destination array remains unchanged on decode failure. Test stays in `internal/interpreter/vba_variant_file_codec_test.go`.
- [ ] Extend atomicity coverage to recognized-but-malformed Boolean/Decimal/Date payloads and nested Variant arrays; verify Get assignment boundaries.
- [ ] Execute focused codec tests and `go test ./...` on an actionable Go runner; CI failures with no steps/logs do not block implementation and do not count as test results.
- Evidence: test commit `f3782549ea0189950cf809f6f52556ef4fdfa6eb`; plan detail in `docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-18_LANGUAGE_PROTOCOL_COVERAGE.md` (LP-03/LP-06).

## 2026-12-18 — Recognized malformed Variant payload atomicity

- [x] Add Boolean/Decimal/Date malformed payload atomicity coverage for Binary and Random Variant arrays, grouped in the existing `vba_variant_file_codec_test.go`.
- [ ] Inspect nested Variant array staging and add failure-atomicity regression.
- [ ] Verify Get statement destination and file cursor commit boundaries on malformed later elements.
- [ ] Run focused codec tests and `go test ./...` when a functioning runner is available; no pass claimed.
- Test commit: `0adf5504fa2c745becf2e5958af24d93be7458b0`.



## 2026-12-19 continuation checkpoint — language protocol coverage

- [x] Re-synchronized the plan against the current `main` head `019a7215c0ae58559a8426004abf71e13b7baf1c`; the previous session checkpoint was stale.
- [x] Confirmed the current UDT stream codec has declaration-order support for scalar, nested UDT, fixed/dynamic arrays, and Variant array members, with consumed-byte-aware decoding and existing consolidated coverage in `internal/interpreter/vba_udt_layout_test.go`.
- [x] Confirmed explicit host-selected Windows single-byte adapters currently include Windows-1250/1251/1252/1253/1254/1257; ASCII remains the safe default and code-page selection is not inferred.
- [ ] LP-03/LP-06: audit and implement the normative extended-length String representation (the current UDT stream String decoder explicitly rejects the 0xFFFF extended-length marker); cover Random/Binary framing, malformed/truncated lengths, overflow limits, and adjacent members. First verify the exact grammar against MS-VBAL §5.4.5.11 before changing wire behavior.
- [ ] LP-03/LP-06: complete UDT stream conformance matrix for every legal field/array subtype and exact byte consumption; specifically audit Binary versus Random equivalence rather than assuming parity from shared implementation.
- [ ] LP-02: continue host ANSI code-page coverage only where the mapping table can be validated against authoritative code-page data; keep selection explicit and reject undefined/unmappable values.
- [ ] LP-03/LP-05: continue statement-level Get/Put cursor, record padding/length, coercion, and error-precedence conformance.
- [ ] Execute focused tests and `go test ./...` on a functioning runner. Latest push workflow for this head failed before runner allocation: both jobs had empty runner names and zero executed steps; this is infrastructure failure, not a test result, and does not block implementation.
- Test organization: add cases to the existing module files (`vba_udt_layout_test.go`, `vba_binary_codec_test.go`, `vba_variant_file_codec_test.go`, and `get_put_file_test.go`); do not create one-off test files.
- No 100% coverage claim is made. Protocol conformance remains the release gate, with Office/VBA reference validation required for behavior not fully specified by the available tests.


## 2026-12-19 — Random String extended-length sentinel audit

- [x] Verified MS-VBAL §5.4.5.11: Random String uses a two-byte length; values over 64 KiB use the `FF FF` marker. Binary String has no two-byte prefix. The normative table does not define an additional extended-length payload grammar.
- [x] Applied the MS-VBAL data-value recommendation that an implementation-defined variable String limit SHOULD be no more than `2^16 - 10 = 65526` characters. The current implementation's `maxVBAFileStringLength=65526` is below the extended-marker threshold, so accepted strings cannot emit `FF FF`.
- [x] Added an encoder boundary regression for exactly 65526 bytes and rejection at 65527, in the existing `internal/interpreter/vba_variant_file_codec_test.go`.
- [x] Retained explicit rejection of incoming `FF FF` extended-length payloads: the published table identifies the sentinel but does not specify a portable follow-on length encoding. Do not invent one.
- [ ] Confirm interoperability of over-64-KiB Random Strings against a reference VBA runtime before considering a higher implementation limit or extended-length support.
- [ ] Run focused codec tests and `go test ./...` on an assigned runner; no local/CI pass claimed in this checkpoint.
- This supersedes the earlier open item phrased as unconditional implementation of extended-length Strings. Protocol correctness takes precedence over implementing an undocumented wire grammar.


## 2026-12-19 — UDT dynamic String array maximum-length boundary

- [x] Add a maximum-supported-length UDT dynamic String array element fixture (65,526 characters) with a following Long member, in the existing `internal/interpreter/vba_udt_layout_test.go`.
- [x] Assert Random and Binary UDT member streams are byte-identical and retain the per-element 16-bit String length descriptor; verify the descriptor is `0xFFF6`, not the reserved `0xFFFF` sentinel.
- [x] Decode the maximum-length element in both modes and verify exact byte consumption plus preservation of the following Long member.
- [x] Assert the next length (65,527) is rejected by the implementation limit.
- [ ] Execute the focused UDT layout tests and `go test ./...` on an assigned runner. The previous head's Actions jobs failed before runner allocation (runner ID 0, empty runner name, zero steps); this is infrastructure failure and is not counted as a test result.
- Protocol note: this closes an encoder/decoder boundary regression for the currently supported UDT String array format; it does not claim support for the underspecified `0xFFFF` extended-length representation or establish Office runtime interoperability.
- Test commit: `cebe8fac7473d5a91c1fb612879442a9f2bcbbe0`.


## 2026-12-19 — UDT decode failure publication boundary

- [x] Add a focused regression for a dynamic String array followed by a scalar member in the same UDT record.
- [x] Truncate the trailing scalar after the array has decoded successfully; assert both Random and Binary decoders return an error with zero committed bytes and a nil field map.
- [x] Keep the case in the existing `internal/interpreter/vba_udt_layout_test.go`; no new test file and no runtime behavior change.
- [ ] Execute the focused UDT tests and full `go test ./...` on a functioning runner. The latest observed Actions jobs continue to fail before runner allocation (runner ID 0, no steps); this is not evidence of a code test failure or pass.
- Protocol scope: validates record-level publication atomicity for a late scalar truncation after a dynamic String array. It does not replace the broader per-kind malformed-payload matrix or Office runtime interoperability.
- Test commit: `38a0ef597219ec0d15696a6ccab7ed81c9b95d0f`.


## 2026-12-19 — Random Get malformed-record cursor semantics

- [x] Extend the existing malformed dynamic Variant-array Random Get regression rather than creating another test file.
- [x] After the complete fixed-length record is read but its array descriptor is rejected, assert the stream is at the next record boundary, `Loc` reports one completed record, and `Seek` reports the next implicit record number (2).
- [x] Preserve the existing assertion that the destination array remains unchanged after decode failure.
- [ ] Execute the focused Get/Put test and `go test ./...` on a functioning runner. The most recent Actions runs fail before runner allocation; no test pass is inferred.
- Protocol distinction: a complete record with malformed payload advances the Random file position; a partial physical read is separately covered and does not claim a complete record. Keep those cases distinct.
- Test commit: `3fd00f26cc47f4323935be0bbb304d9c98bfa341`.


## 2026-12-19 — Random Seek beyond-EOF access-mode boundary

- [x] Add writable and read-only Random Seek beyond-EOF cases to the existing `internal/interpreter/binary_file_io_test.go`.
- [x] Verify writable Seek extends the file through the full target record, places the cursor at that record's start, and reports the correct implicit record.
- [x] Verify read-only Seek moves the cursor without extending the file; a subsequent Get at the beyond-EOF record returns EOF and leaves file size unchanged.
- [ ] Execute focused Binary/Random file I/O tests and `go test ./...` on a functioning runner. Current Actions failures remain runner-allocation failures (runner ID 0, no steps); they are not test results.
- Protocol scope: distinguishes positioning from write-capable file extension; does not infer that a read-only Seek creates physical records.
- Test commit: `05faf06f05e292c6332d31917b422e1e3a3b7b5c`.


## 2026-12-19 — Binary partial-I/O Loc publication

- [x] Extend the existing Binary partial-write test to assert `Loc` reflects the consumed prefix after a provider reports a partial write plus error.
- [x] Extend the existing Binary partial-read test to assert `Loc` reflects the bytes actually consumed when Get ends with an incomplete read.
- [x] Keep assertions in the existing Binary/Random file I/O test file; no new test file.
- [ ] Run focused tests and `go test ./...` on a functioning runner. Latest Actions jobs have failed before runner allocation, so execution remains unverified.
- Protocol intent: distinguish physical stream cursor from the Binary `Loc` value after partial I/O; an error does not erase bytes already consumed by the provider.
- Test commit: `fcf756b04f0e4da645b6fc16620dc4a07542cafe`.


## 2026-12-19 — Random Put full-count provider-error publication

- [x] Align Random `Put` with Binary `Put`: when the stream accepts the complete payload (`n == len(data)`) but also returns an error, preserve the operation error while publishing the physically completed Random record to `Loc`.
- [x] Add one consolidated Binary/Random regression in the existing `internal/interpreter/binary_file_io_test.go`, asserting the provider error is preserved, written bytes remain committed, and `Loc` reflects the fully accepted write.
- [x] Keep tests grouped in the existing Binary/Random file I/O test file.
- [x] Assert complementary short-write and truncated-read cases do not publish a completed Random record to `Loc`.
- [ ] Run focused tests and `go test ./...` on a functioning runner; current Actions jobs fail before runner allocation, so execution remains unverified.
- Semantics: distinguish an error returned by the provider from the number of bytes it actually accepted. A full byte count is a committed write even when the call reports an ancillary error; a short count remains an incomplete write and does not publish a completed Random record.
- Implementation commit: `cd8fa7cfd8ca2e04cc9673097fca6f8cc505122e`.
- Test commits: `9979490d27d1e9e6f1247aceffb7df015663d56a`, `ba052d429777114d27e049ec402d4d291020e9ea`.


## 2026-12-19 — Binary zero-byte Get and EOF state

- [x] Correct Binary `Get` with a zero-byte request to clear the prior incomplete-Get EOF flag. The operation succeeds without consuming bytes; `Loc` and the stream cursor remain unchanged.
- [x] Add a regression that first establishes EOF with an incomplete Binary Get, then performs a zero-byte Get and verifies EOF becomes False while Loc/cursor remain unchanged.
- [x] Keep the case in the existing `internal/interpreter/binary_file_io_test.go`; no new test file.
- [ ] Run focused file I/O tests and `go test ./...` on a functioning runner. Actions jobs have repeatedly failed before allocating runners, so execution remains unverified.
- Normative basis: MS-VBAL §6.1.2.5.1.3 states that for Binary/Random, EOF remains False until the last executed Get is unable to read an entire record; a zero-byte request completes without attempting to consume a record. Reference: https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf (EOF function, p. 197).
- Implementation commit: `e064c6079aeafed7cbe50b7a4ecb24966eed435d`.
- Test commit: `4d6b060d2d26de7bc9124a41d6101e42a7e8eb90`.


## 2026-12-19 — FileAttr standard file-mode query

- [x] Register the VBA `FileAttr` built-in with its optional `ReturnType` argument (default 1).
- [x] Implement the MS-VBAL-defined mode values for `ReturnType = 1`: Input=1, Output=2, Random=4, Append=8, Binary=32.
- [x] Let-coerce the optional return type to Integer; reject unsupported return types rather than inventing implementation-defined values.
- [x] Add tests for every file mode, omitted/explicit ReturnType, Integer coercion, invalid arity/file numbers, closed handles, and unsupported ReturnType in the existing `builtin_file_io_functions_test.go`.
- [ ] Run focused file-I/O built-in tests and `go test ./...` on a functioning runner; Actions runner allocation failures remain an infrastructure blocker, not a test result.
- Normative basis: MS-VBAL §6.1.2.5.1.4, FileAttr (pp. 197–198): https://download.microsoft.com/download/0/a/6/0a6f7755-9af5-448b-907d-13985accf53e/%5Bms-vbal%5D.pdf
- Implementation commit: `0f56ff82bacc045b8c34024c76250031067a12eb`.
- Test commit: `a702bb20ed7b50c06b007c6a452ef96bfb90989e`.


## 2026-12-19 — FileLen pre-open size semantics

- [x] Capture the filesystem size before opening a VBA file number, without changing the provider-owned open/truncate behavior.
- [x] Make `FileLen(path)` return that captured size when the same file is already open, including after `Open ... For Output` truncates the stream.
- [x] Keep `LOF(fileNumber)` as the current open-stream size; regression verifies FileLen reports the original bytes while LOF reports zero after Output truncation.
- [x] Add the regression to the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Run focused filesystem/file-I/O tests and `go test ./...` on a functioning runner. Current Actions runner allocation failures remain infrastructure-only; do not treat them as test results.
- Normative basis: Microsoft VBA FileLen documentation explicitly says that for an open file it returns the size immediately before the file was opened; LOF is the current size of an open file. https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/filelen-function and https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/lof-function
- Implementation commits: `9d7c5b5c716416f99fe0361aa1f53ff1fc41edff`, `0bc2ce67cdba71ebdae54a4364711b2c542d0329`.
- Test commit: `085980b12a834dc7acc1d6c1dcb39eeb7bbfbb75`.


## 2026-12-19 — MacID intrinsic coverage

- [x] Register the VBA `MacID(constant)` intrinsic and return the four-byte Macintosh OSType as a VBA Long using big-endian byte order.
- [x] Validate required arity and the four-single-byte-character boundary; preserve the full byte range rather than imposing an undocumented printable-character restriction.
- [x] Add representative TEXT/OBIN/XLS8 signatures and malformed arity/length cases to the existing `internal/interpreter/builtin_functions_test.go`; no new test file.
- [ ] Confirm the exact byte/code-page mapping and error behavior against a Macintosh VBA reference runtime; current implementation covers four-byte constants and does not claim non-ASCII MacRoman conversion.
- [ ] Execute focused built-in tests and `go test ./...` on a functioning runner. Latest observed Actions run #25086 failed at workflow level; this is non-blocking and is not a test result.


## 2026-12-19 — MacID byte-domain and signed Long boundaries

- [x] Extend the existing MacID test module with four-byte values containing NUL, DEL, and high-bit bytes; verify byte-preserving big-endian packing.
- [x] Verify signatures with the high bit set are returned as signed VBA Long values (two's-complement interpretation), not widened unsigned integers.
- [x] Keep all cases in `internal/interpreter/builtin_functions_test.go`; no new test file.
- [ ] Execute focused MacID and built-in tests on a functioning Go runner. CI remains non-blocking; no pass is claimed before execution.
- Remaining MacID protocol work: verify Macintosh-specific character/code-page mapping against a reference runtime rather than assuming UTF-8 or Windows ANSI.
- Test commits: `1b409fdc`, `6148f7d0`.


## 2026-12-19 — Main-branch continuation checkpoint (language protocol first)

- Baseline reviewed: `main` HEAD `ebf39b37948e6f527cb67f22c1dd4648f604503c` (latest recorded change: MacID byte-domain and signed Long test progress).
- [x] Reconcile the current main-branch state with the prior language-protocol plan and latest status/handoff notes.
- [x] Confirm the existing test ownership rule is still followed for MacID: implementation tests remain in `internal/interpreter/builtin_functions_test.go`; no new test file.
- [x] Inspect the latest push Actions run #25096 (`50466208508`): both Go 1.23 and Windows native Automation jobs concluded failure with `steps: null` and no job logs. This is not evidence of a source-level failure or a test pass; continue development.
- [ ] LP-03/LP-06: extend Variant array protocol coverage beyond scalar malformed payloads; audit nested array rejection/acceptance against the normative Variant descriptor grammar, then verify Get assignment and stream-cursor commit boundaries. Keep all cases in `internal/interpreter/vba_variant_file_codec_test.go` or the existing file-I/O module test file according to ownership.
- [ ] LP-05: continue Binary/Random Get/Put error precedence, partial-consumption, Loc/EOF and destination mutation atomicity in `internal/interpreter/binary_file_io_test.go`.
- [ ] LP-08: complete a revision-specific audit of MS-VBAL 3.0 change entries before treating any feature list as authoritative; record exact revision and clause mapping rather than assuming older 2.x text is current.
- [ ] MacID: obtain Macintosh reference-runtime evidence for character-to-byte mapping and platform-specific errors before implementing any MacRoman conversion; current byte-preserving OSType packing is intentionally not a claim of complete character encoding support.
- [ ] Execute focused tests and `go test ./...` when a functioning runner is available. CI runner startup failures remain non-blocking and never count as passing validation.

Progress rule: implementation + same-module regression + normative mapping + available execution evidence are required to mark a protocol task complete. Keep unexecuted tests explicitly marked unverified. The 100% target is measured only after a clause-by-clause matrix exists; registered checkbox completion ratios are not protocol coverage.


## 2026-12-19 — MacID exhaustive byte-position matrix

- [x] Extend the existing `TestVBAMacIDPreservesAllFourByteValues` coverage with an exhaustive 256-value sweep at each of the four OSType byte positions (1,024 cases total).
- [x] Assert raw-byte preservation, big-endian position weighting, VBA Long result kind, and signed two's-complement interpretation for high-bit-leading signatures.
- [x] Keep the regression in `internal/interpreter/builtin_functions_test.go`; no new test file.
- [ ] Execute the focused MacID test and full Go suite on a functioning runner. The commit has no Actions run associated yet; do not claim a test pass.
- Test commit: `e9e9a9951aa6cb538a6854d9da8aa8911b566d7b`.


## 2026-12-19 — Variant Empty/Null adjacent-value boundaries

- [x] Add `TestVBAFileVariantEmptyAndNullDescriptorsDoNotConsumeFollowingValues` to the existing `internal/interpreter/vba_variant_file_codec_test.go`.
- [x] Verify Binary and Random Variant streams serialize Empty and Null as descriptor-only values (exactly two bytes) and preserve the following Long value in an adjacent stream.
- [x] Assert each decoder consumption count, decoded value, and complete stream exhaustion; no new test file.
- [ ] Execute focused Variant codec tests and `go test ./...` on a functioning runner. Commit has no associated push workflow run yet; no passing result is claimed.
- Test commit: `5e84a701923fcd8f29f8dd81a81bf3179d0ae8d8`.
- [ ] Continue LP-03/LP-06 with normative evidence for nested Variant array descriptors and the Get assignment/cursor commit boundary; do not infer nested-array wire behavior from the scalar codec.


## 2026-12-19 — Variant scalar/array descriptor boundary increment

- [x] Add a Binary/Random regression proving a scalar Variant encoder rejects an Array-kind value instead of assigning an undefined scalar descriptor. Test ownership remains in `internal/interpreter/vba_variant_file_codec_test.go`.
- [x] Record the implementation boundary and unverified status in the language-protocol addendum and development status.
- [ ] LP-03/LP-06: establish nested Variant-array legality from MS-VBAL revision 3.0 and/or reference VBA behavior; do not infer it from the scalar descriptor table.
- [ ] LP-03/LP-06: cover dedicated Variant-array wire encoding/decoding and transactional Get assignment/cursor behavior.
- [ ] LP-08: obtain and audit the complete published MS-VBAL 3.0 text, mapping each clause to implementation and regression evidence.
- Validation: Actions #25097 failed before runner assignment (no steps, runner ID 0); no Go test pass is claimed. Continue implementation independently of CI availability.


## 2026-12-19 — Nested Variant-array descriptor boundary

- [x] Cross-check MS-VBAL 5.4.5.11 Put Statement's Variant Data File Type Descriptors table: it defines scalar descriptors (Empty through LongLong) and has no Array descriptor; Object and UDT are explicit errors.
- [x] Add `TestVBAFileVariantArrayRejectsNestedArrayElement` to the existing `internal/interpreter/vba_variant_file_codec_test.go`; Binary and Random array-element paths reject an Array-valued Variant element instead of inventing a wire descriptor.
- [x] Confirm the existing Get integration regressions already cover destination atomicity after a valid prefix followed by a malformed Variant element in both Binary and Random modes; keep them in `internal/interpreter/get_put_file_test.go`.
- [ ] Do not claim all nested array cases covered: verify exact MS-VBAL array value restrictions and reference-runtime behavior, then add any normative layouts still missing.
- [ ] Execute focused codec/Get-Put tests and full suite when a runner is available; latest observed Actions runs have runner-allocation failures, not source-level test evidence.
- Test commit: `fafc60541951d29fa849f652b3767fcd3e6adf83`.


## 2026-12-19 — LP-05 dynamic UDT member integration bridge

- [x] Add a codec regression for a dynamic-array member followed by a scalar member; verify Random/Binary parity, exact consumed length, and every truncated prefix fails atomically. Keep it in `vba_udt_layout_test.go`.
- [x] Audit the live source-level Get/Put dispatch and identify that it still routes UDTs through the fixed `VBAUDTLayout` codec; `VBAUDTStreamLayout` is not currently integrated with source-level execution.
- [ ] P0: introduce stream-layout registration and identity-safe lookup without silently changing existing fixed-layout semantics.
- [ ] P0: route source-level Random and Binary UDT Get/Put through the stream codec when a matching stream layout is registered; preserve fixed-layout compatibility and enforce Random Len before writing.
- [ ] P0: add source-level round-trip, following-scalar alignment, malformed/truncated descriptor, destination atomicity, and implicit/explicit cursor tests to the existing `get_put_file_test.go`.
- [ ] Confirm record-boundary and cursor semantics against the applicable MS-VBAL Get/Put clauses and reference behavior before changing partial-read cursor policy.
- Validation: commits `ab8d58f7b053f0e9e167e90b08e0bc9ae15f6632` and `ffe0d00efd67eb7b5e031ab1f51e35f4ab6bd9ba` contain tests only; no local Go execution or successful Actions result is available. CI failure/queue does not block this plan.


## 2026-12-19 — Binary UDT nonzero-position integration boundary

- [x] Extend the existing `TestBinaryGetPutUDTStreamLayoutFromSource` in `internal/interpreter/get_put_file_test.go` to Put and Get a declaration-identity stream-layout UDT at explicit Binary byte position 3 rather than only at the beginning of the file.
- [x] Preserve and assert the two-byte prefix and trailing sentinel around the five-byte UDT payload; this verifies explicit-position addressing, exact member width, and that the following byte is not overwritten.
- [x] Keep the regression in the existing file-I/O integration test file; no new test file.
- [ ] Execute the focused Binary UDT source test and full Go suite on a functioning runner. No test pass is claimed until execution evidence is available.
- [ ] Continue LP-05/LP-06 with nonzero-position coverage for variable-width UDT members, malformed/truncated descriptors at nonzero offsets, and cursor behavior after successful/failed staged Get.
- Normative basis: MS-VBAL §5.4.5.11 defines Binary Put's record-number as a byte position; §5.4.5.12 defines Binary Get's record-number as a byte position. https://learn.microsoft.com/th-th/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca
- Test commit: `15cadb2a668993d8fecd2ed1bfaa018e8e0e7475`.
- Status: LP-05/LP-06 remain **In progress**; this adds a targeted explicit-offset regression but does not establish complete Binary UDT protocol coverage.


## 2026-12-19 progress update — Binary UDT explicit offsets

- **LP-05 (UDT): In progress.** Added source-level nonzero Binary byte-position round trips for both fixed-width scalar UDTs and variable-width UDTs containing Variant/dynamic-array members. Prefix/sentinel preservation is asserted.
- **LP-06 (Get/Put): In progress.** Explicit Binary position handling now has regression coverage across simple and variable-width UDT payloads. Nonzero-offset malformed/truncated rollback and broader cursor semantics remain open.
- **Test organization:** all additions remain in `internal/interpreter/get_put_file_test.go`; no test file proliferation.
- **Validation:** CI failures without actionable step logs remain non-blocking. No local test pass or 100% protocol coverage is claimed.
- **Next:** test nonzero-offset malformed/truncated Binary UDT Get; then audit Binary cursor and Random record semantics against MS-VBAL §§5.4.5.10–5.4.5.12.

- **LP-05/LP-06 follow-up:** Added nonzero-offset Binary UDT truncation regression (explicit byte position 3); failed Get must preserve destination, original cursor, and source bytes. Tracked in the protocol-coverage addendum. Test commit `6c75a9123b6b384dd732dae9abcdcdc29ae08f49`. Validation remains pending actionable runner output.

- **LP-05/LP-06:** Extended malformed Binary UDT dynamic-array descriptor cases to explicit byte position 3, preserving destination, cursor, and source bytes across invalid rank/dimension/overflow/truncation. Test commit `002e327ac2bad6a519fe3115a11b56c0d535657c`; malformed Variant-element descriptors at nonzero offsets remain next.

- **LP-05/LP-06:** Added nonzero Binary byte-position 3 coverage for UDT dynamic Variant arrays with an unknown later element descriptor and a truncated later Long payload; assertions retain full destination, array-bound, source-byte, and cursor rollback checks. Test commit `6edabe87d1c8d74bc078cabe5dc2ce5f5b5f64b6`. Focused/full runner evidence remains pending.

- **LP-05/LP-06:** Extended the existing fixed-array + nested-UDT Binary round-trip to byte position 3, with prefix/sentinel preservation and unchanged member/bound assertions. Test commit `1131b1b00763fbee85e4a22cc8145d8dc379c0d3`; malformed nested-member nonzero-offset rollback remains open.

- **LP-05/LP-06:** Extended the existing malformed nested fixed-String UDT Binary Get regression to explicit byte position 3; it asserts parent/nested destination atomicity, payload-consumed cursor position, and preservation of prefix/payload/sentinel bytes. Commits `b48aa0ac88f8005962885545d43faa4a5b14606c` and `150adba292a0f48a278973d8ce9b5d1f03171bc1`. Truncated nested payload at nonzero offset remains open.

- **LP-05/LP-06:** Added nonzero-offset Binary Get EOF tests for truncation inside a nested child and inside the parent tail; assertions cover parent/nested destination atomicity, cursor after physically available bytes, and unchanged source bytes. Test commit `a21247f583f22f6e651acf9d26369ce963883a87`. Runtime/spec cursor comparison and next-Get recovery audit remain open.

- **LP-05/LP-06:** Extended Binary nested UDT failure tests to distinguish incomplete physical reads from complete-but-undecodable payloads. Incomplete Get must set EOF=True; a subsequent successful explicit-position Get resets EOF=False and positions the cursor after its byte; a complete malformed payload consumes all bytes (Loc=10) but leaves EOF=False. Tests remain consolidated in `internal/interpreter/get_put_file_test.go`. Commits `da15cc31a675d79797e524b29b43273b25ccdfa1`, `cd8b1e9c9af0d30f3c8db699c9bb823d578111ef`. Runtime verification and broader §5.4.5.12 audit remain open.

- **LP-06 fixture correction:** The nested UDT truncation fixture now ends exactly at the partial payload boundary, ensuring EOF occurs before any trailing byte can be consumed as part of the requested fixed-size payload. Commit `bd57673fc8777e7c2d4674d70d999fa1b7a0d835`.

- **LP-06:** Added zero-byte Binary Get coverage after an incomplete nested UDT read: empty success clears the previous incomplete-Get EOF state without moving the physical cursor. Kept in `get_put_file_test.go`; commit `1aaf3914840fd2ee62071afb9c1886135f469a2d`. Confirm the zero-byte rule against MS-VBAL and execute tests when a functioning runner is available.

- **Protocol audit qualification:** MS-VBAL §5.4.5.12 defines Binary Get positioning and descriptor/value read lengths but does not specify a zero-byte Get statement; its grammar requires a variable. The zero-byte `GetFileBytes` test is retained as an internal primitive regression and is excluded from language-protocol coverage until a reachable source-level case is demonstrated. Normative reference: https://learn.microsoft.com/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca. Documentation commit `695b7659f8248f16ef9cff42e1878642a93f0f6f`.

- **LP-06:** Added language-level Binary Get tests for truncated Variant descriptor (1 byte), unknown complete descriptor (2 bytes), and truncated Long payload. They assert Variant destination atomicity, EOF state distinction, and unchanged source bytes. Consolidated in `internal/interpreter/get_put_file_test.go`; test commit `7a83eea2bb23e3389e234655c1a88e8f3968881b`. Full Variant descriptor table audit and runtime test evidence remain open.


## 2026-12-19 — Source-level Random Variant extended-length marker boundary

- [x] Add a language-level Get regression for a declared Variant whose descriptor is String and whose Random length field is the reserved 0xFFFF marker.
- [x] Verify the marker is rejected rather than interpreted as a 65,535-byte ordinary payload.
- [x] Verify the destination Variant remains unchanged, the complete physical Random record is consumed, and the read is not classified as a physically incomplete record.
- [x] Keep the test in the existing internal/interpreter/get_put_file_test.go file; no new test file.
- [ ] Execute the focused test, broader Get/Put tests, and full Go suite on a runner with actionable logs.
- [ ] Revisit extended-length support only if MS-VBAL or a VBA reference runtime supplies the continuation payload grammar; do not invent an extension format.
- Status: implementation/test added; execution remains unverified. LP-04 and LP-05 remain **In progress**.


## 2026-12-19 — Random Put oversized-record atomicity

- [x] Strengthen the existing source-level homogeneous-array Random Put test: after error 59 (Bad record length), assert the backing file bytes are unchanged.
- [x] Assert the failed Put does not move the stream cursor from its pre-write position.
- [x] Keep the regression in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [x] Normative basis: MS-VBAL §5.4.5.11 states that a Random Put payload larger than `<rec-length>` raises error 59; write must not partially alter the target record.
- [ ] Execute focused test and full suite when a runner provides actionable logs.
- Status: regression added; execution unverified. LP-05/LP-06 remain **In progress**.

### Extended-length Variant String audit qualification

- MS-VBAL §5.4.5.11 specifies `FF FF` as the Random String length prefix when the value exceeds 64 kilobytes. §5.4.5.12 describes the subsequent read width as type/format-dependent but does not define an unambiguous continuation length for this sentinel in the accessible text.
- The implementation deliberately caps variable-length strings at 65,526 characters, consistent with the MS-VBAL data-value recommendation; consequently it does not emit the sentinel. Do not label `FF FF` an invalid descriptor in normative terms, and do not invent a continuation format. Keep support status explicit as an implementation-limit/interop question pending authoritative clarification or reference-runtime evidence.
- The prior language-level test verifies deterministic rejection under the current implementation cap, not that the sentinel is universally malformed.


## 2026-12-19 — Random UDT Put record-length preflight regression

- [x] Add source-level Random Put coverage for a registered UDT whose encoded fixed layout is larger than the Open Len value.
- [x] Assert VBA error 59 (Bad record length).
- [x] Assert existing destination bytes remain unchanged and the Random stream cursor remains at its original position.
- [x] Keep coverage in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused and full Go tests when CI provides an actual runner.
- Status: regression added; execution unverified. LP-05/LP-06 remain **In progress**.
- Normative cross-check: MS-VBAL §5.4.5.11 says Random Put emits error 59 when written data exceeds `rec-length`; Microsoft VBA Error 59 guidance also identifies a UDT whose fixed member sizes do not match the Open Len clause.


## 2026-12-19 — Random stream-layout UDT truncation cursor assertion

- [x] Extend the existing source-level Random stream-layout UDT truncation regression to assert the underlying stream cursor advances by exactly the physically available bytes (3), not the configured 16-byte record length.
- [x] Retain destination atomicity, incomplete-Get state, and source-byte preservation assertions.
- [x] Keep the test in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused and full Go tests when CI provides actionable runner steps.
- Status: assertion added; execution unverified. LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Random malformed UDT Get Loc semantics

- [x] Extend the existing Binary/Random late-malformed Variant-array UDT comparison test: after a physically complete but logically malformed Random record, assert `Loc` reports the consumed record number (1).
- [x] Retain assertions for full Random record cursor advancement, destination atomicity, unchanged source bytes, and `EOF` remaining false for a complete physical read.
- [x] Keep coverage in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused and full Go tests when CI provides actionable runner steps.
- Status: assertion added; execution unverified. LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Random UDT physical truncation EOF/Loc assertions

- [x] Extend the existing `TestRandomGetUDTStreamTruncationPreservesDestination` case to assert `EOF=True` after a physically short Random UDT Get.
- [x] Assert `Loc` still identifies the attempted Random record (record 1), while the byte cursor advances only across the three physically available bytes.
- [x] Preserve destination-atomicity and source-byte immutability checks; keep all coverage in the existing Get/Put test file.
- [ ] Execute focused/full Go tests when a CI runner reaches test steps.
- Status: regression assertions added; runtime execution unverified. LP-05 and LP-06 remain **In progress**.


## 2026-12-19 — Random UDT Get recovery after physical truncation

- [x] Extend `TestRandomGetUDTStreamTruncationPreservesDestination`: after asserting the short first record sets `EOF=True`, retains `Loc=1`, and consumes only available bytes, explicitly `Seek` to writable record 2.
- [x] Read the zero-filled extended record successfully and assert `EOF=False`, `lastGetIncomplete=false`, `Loc=2`, and the cursor at byte 21 after decoding the 5-byte UDT.
- [x] Keep recovery coverage in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused and full Go tests when CI reaches test steps; current runner has not executed jobs.
- Status: regression coverage authored; execution unverified. LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Random Seek preserves last-Get EOF state

- [x] Split the truncation-recovery sequence into an explicit `Seek #203, 2` followed by a separate `Get`.
- [x] Assert Seek extends/repositions to byte 16 but does not itself supersede the previous incomplete Get: `EOF=True`, `lastGetIncomplete=true`, and `Loc=1` remain observable until another Get executes.
- [x] Then assert the complete record-2 Get clears incomplete state, reports `EOF=False` and `Loc=2`, and leaves the cursor at byte 21.
- [x] Keep all regression cases in `internal/interpreter/get_put_file_test.go`.
- [ ] Execute focused/full Go tests once a runner reaches test steps; execution remains unverified.
- Status: test assertions authored; LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Random Put does not supersede the previous Get for EOF

- [x] Extend `TestRandomGetUDTStreamTruncationPreservesDestination`: after a physically incomplete record-1 Get, write a zero-valued UDT to record 2 with `Put`.
- [x] Assert the write updates `Loc=2` and leaves the stream at byte 32, while `EOF=True` and `lastGetIncomplete=true` remain associated with the preceding incomplete Get.
- [x] Continue the existing recovery path with an explicit Seek and complete Get; verify the subsequent Get clears EOF state and decodes the written zero-valued record.
- [x] Keep coverage in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused/full Go tests when CI reaches test steps; execution remains unverified.
- Status: regression assertions authored; LP-05/LP-06 remain **In progress**.


## 2026-12-19 — Rejected Random Put preserves prior Get state

- [x] Extend the existing Random UDT truncation regression test with an oversized 17-byte payload against `Len=16`.
- [x] Assert the rejected write returns `ErrBadRecordLength` before seeking, leaves file bytes/cursor untouched, retains `Loc=1`, and preserves `EOF=True` from the preceding incomplete Get.
- [x] Retain the successful source-level UDT Put follow-up, which advances `Loc` to record 2 without clearing the prior Get EOF state.
- [x] Keep related assertions in `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Runtime execution pending CI runner availability; do not treat zero-step jobs as test results.
- Status: regression coverage authored; LP-05 and LP-06 remain **In progress**.

## 2026-12-19 — Successful Put preserves EOF from the last Get

- [x] Extend the existing `internal/interpreter/binary_file_io_test.go` with Binary and Random cases that first perform a physically incomplete Get and then a successful Put.
- [x] Assert successful Put does not clear EOF, because EOF describes the last executed Get; independently assert the expected Put cursor and Loc updates.
- [x] Keep both mode cases in the existing file-I/O module test file; no new test file.
- [ ] Execute focused `TestSuccessfulPutPreservesEOFFromLastGet`, related EOF/Put tests, and `go test ./...` on a runner with actionable logs.
- [ ] Continue the LP-05 state-transition audit for failed Put, Lock/Unlock, failed Seek, and other non-Get operations.
- Implementation/test commit: `ea4cd7a48c40b6847bc6c8005880baa7005c9313`. Runtime test execution is pending; no pass is claimed.
- Protocol scope: verifies only that successful Binary/Random Put does not supersede the last-Get EOF result. It does not establish complete EOF, Put, or file-I/O clause coverage.

## 2026-12-19 — Partial Put failure preserves last-Get EOF

- [x] Extend the existing `internal/interpreter/binary_file_io_test.go` with Binary and Random partial-write provider failures after an incomplete Get.
- [x] Assert the provider error remains observable and EOF continues to describe the preceding incomplete Get.
- [x] Assert Binary Loc tracks the accepted byte prefix; Random Loc remains at the last completed record when the current record write is incomplete.
- [x] Assert actual accepted bytes and stream cursor are retained rather than falsely rolled back.
- [x] Reuse the existing file-I/O module test file; no new test file.
- [ ] Execute focused `TestPartialPutFailurePreservesLastGetEOF`, related Put/EOF tests, and full `go test ./...` on a runner with actionable logs.
- [ ] Continue LP-05 audit for provider failures during positioning, file extension, and close/lock operations.
- Test commit: `c2c842ea6e064e7f6089b9a565746067126740fe`. Runtime execution remains unverified; no passing test is claimed.
- Protocol scope: checks state publication for partial Binary/Random writes after incomplete Get; does not establish all Put error or file I/O clause coverage.


## 2026-12-19 — LP-05 Binary Seek extension failure

- [x] Add provider-failure regression for writable Binary Seek when extending beyond current EOF.
- [x] Establish prior incomplete-Get state, inject a Truncate failure, and assert EOF/Loc/cursor/file bytes remain unchanged by the rejected Seek.
- [x] Keep the case in the existing `internal/interpreter/binary_file_io_test.go` module test file.
- [ ] Execute focused Binary Seek tests and the full Go suite on a runner with actionable logs.
- [ ] Add equivalent Random Seek extension failure coverage and post-write Random record-advance failure coverage.
- [ ] Audit Lock/Unlock provider errors for lock-map consistency and retry semantics.
- Status: regression committed in `cc5308e149c682bcbf1a261e4bc0e5c88e57df95`; runtime execution unverified. LP-05 remains **In progress**; CI failure is non-blocking.


## 2026-12-19 — LP-05 Lock/Unlock provider-failure bookkeeping

- [x] Add a failing range-lock provider wrapper to the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Verify failed Lock does not publish local bookkeeping and a retry succeeds after provider recovery.
- [x] Verify failed single-range Unlock retains both local and provider lock state and can be retried.
- [x] Verify failed Unlock-all retains every lock and can be retried after provider recovery.
- [x] Keep all cases with existing file-I/O statement tests; no new test file.
- [ ] Execute focused Lock/Unlock tests and full `go test ./...` when an actionable runner is available.
- Status: test committed as `01f12c930e2090131d3a834cd680d3427817f4aa`; runtime execution remains unverified. LP-05 remains **In progress**.


## 2026-12-19 — CloseAllFiles retry preserves failed stream locks

- [x] Add TestCloseAllFilesRetriesFailedCloseWithoutLosingLocks to the existing internal/interpreter/builtin_file_io_test.go.
- [x] Verify bulk close continues after one provider Close failure and closes unaffected handles.
- [x] Verify the failed handle remains registered with both interpreter lock bookkeeping and provider locks intact.
- [x] Verify a later CloseAllFiles retry closes the stream, releases provider locks, and unregisters the file number.
- [x] Keep the regression in the existing file-I/O module test file; no new test file.
- [ ] Execute the focused CloseAllFiles tests and full go test ./... when a runner exposes actionable steps/logs.
- Test commit: 8e56b969d858e08948c8fa6605a1165ad4aa77ea. Runtime execution remains unverified; no test pass is claimed.
- Protocol scope: strengthens file-handle/lock cleanup failure semantics; does not claim additional MS-VBAL language coverage by itself.

- CI evidence for test commit 8e56b969: push run 50477059486 failed in both “Test (Go 1.23)” and “Windows native Automation (Go 1.23)” jobs; both jobs expose steps=null. This is not an executable test result and does not block continued development.


## 2026-12-19 — CloseAllFiles aggregates every provider failure

- [x] Add TestCloseAllFilesJoinsEveryProviderCloseFailure to the existing internal/interpreter/builtin_file_io_test.go.
- [x] Verify all registered streams are attempted in deterministic numeric file-number order when multiple Close calls fail.
- [x] Verify errors.Join exposes every provider failure and all failed handles remain registered for retry.
- [x] Reuse existing close-tracking filesystem/helper; no new test file.
- [ ] Execute focused CloseAllFiles tests and full go test ./... on an actionable runner.
- Test commit: 38ee28b9f0ff6af753b8fd6752c2ebfa4ce9945d. Runtime execution remains unverified; no test pass is claimed.
- Protocol scope: covers bulk-close multi-error aggregation and retry bookkeeping, not the entirety of the VBA file-I/O protocol.

- CI evidence for test commit 38ee28b9: push run 50477187038 failed in both “Test (Go 1.23)” and “Windows native Automation (Go 1.23)” jobs; both report steps=null, so no test execution result is available. CI failure remains non-blocking.



## 2026-12-19 — Random file-pointer failure matrix and plan reconciliation

- [x] Reconcile the already committed Random Seek extension-failure regression in `internal/interpreter/binary_file_io_test.go`: commit `20feb50db6cfdcd5b4119de44f152feaf3d6bb74`. It asserts a failed provider Truncate preserves the preceding incomplete-Get EOF, Loc, cursor, and bytes.
- [x] Record the Random Put post-write implicit record-advance failure regression in the same file: commit `3ed2fd758686a8e223f85b53edb5b212d354e199`. A fully written record remains committed, Loc reflects that record, and the provider positioning error remains observable.
- [x] Record the last-Get EOF transition across successful Random Seek in the same file: commit `4533a6f5bc912ce06a684be60507d16a521ea346`; the duplicate standalone test was removed in `4e67009abb5ae60ab4e97bc65994a88c3d3cdf89`.
- [x] Preserve the test-file consolidation rule; these cases remain in `internal/interpreter/binary_file_io_test.go`.
- [ ] Run the focused Random Get/Put/Seek/EOF matrix and full `go test ./...` on a runner with actionable step logs.
- [ ] Continue the normative crosswalk for MS-VBAL §§5.4.5.3, 5.4.5.11–5.4.5.12 and EOF §6.1.2.5.1.3; map each grammar/semantic clause to implementation and source-level tests, and mark unsupported/ambiguous behavior separately rather than counting it as covered.
- Status: test cases are present in main; execution remains unverified. LP-05/LP-06 remain **In progress** and protocol coverage is not yet 100%.

- CI evidence for current main HEAD `2704d84b7840b947be4104e84a1f60df4cef9a78`: push run `50477252222` completed with failure in both “Test (Go 1.23)” and “Windows native Automation (Go 1.23)”; both jobs returned `steps=null`. This is an infrastructure/no-actionable-runner result, not evidence that tests passed or that source code failed. Per project instruction, it does not block further development.


## 2026-12-19 — Random Seek final-position provider failure after successful extension

- [x] Add `TestRandomSeekPositionFailureAfterExtensionRestoresCursorAndLastGetState` to the existing `internal/interpreter/binary_file_io_test.go`.
- [x] Inject a one-shot failure at the final absolute Seek after the writable Random file has been successfully extended to the requested record boundary.
- [x] Assert the provider error is returned, the extension remains committed, and the original cursor is restored to byte 6.
- [x] Assert EOF=True and Loc=0 remain associated with the preceding physically incomplete Random Get.
- [x] Reuse the existing one-shot seek adapter and file-I/O test file; no new test file.
- [ ] Execute the focused regression, the Random Seek/Get/Put/EOF matrix, and full `go test ./...` on a runner with actionable logs.
- [ ] Compare partial-side-effect behavior (successful extension followed by failed positioning) with MS-VBAL §5.4.5.3 and reference VBA behavior; keep provider-failure semantics distinguished from normative successful Seek semantics.
- Test commit: `5b5093531ad18a19124041c9687077136b6d051b`. Runtime execution is pending; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Preserve both seek and cursor-restoration provider errors

- [x] Fix `seekVBAStreamStart` so an error returned by the target absolute Seek and a second error while restoring the original cursor are both wrapped and discoverable with `errors.Is` (multiple `%w` wrapping).
- [x] Add `TestRandomSeekReportsBothPositionAndRestoreFailures` to the existing `internal/interpreter/binary_file_io_test.go`.
- [x] Simulate a provider that moves the cursor to the requested offset before returning the target-seek error, then refuses restoration.
- [x] Assert both provider causes remain discoverable, last-Get EOF/Loc state is unchanged, and the observed cursor reflects the provider's actual position when restoration is impossible.
- [x] Keep all related seek failure cases in the existing Binary/Random file-I/O test file; no new test file.
- [ ] Execute focused seek regressions and full `go test ./...` on a runner with actionable logs.
- [ ] Audit all other multi-stage provider failures for lost secondary causes (Truncate/Size/Seek, Close/UnlockAll) without changing protocol-defined VBA error precedence.
- Implementation commit: `75b7b18ab82345d689fe9aece430c95f69699920`; regression test commit: `7064b984a755526ed966287ef0d52b7a6f7a9e3c`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Binary Seek post-extension size-verification failure

- [x] Add `TestBinarySeekReportsSizeVerificationFailureAfterExtension` to the existing `internal/interpreter/binary_file_io_test.go`.
- [x] Inject a provider Size error specifically on the post-Truncate verification call (initial Size succeeds, extension succeeds, verification fails).
- [x] Assert the verification provider error is preserved with `errors.Is`.
- [x] Assert the successful file extension remains visible, while the stream cursor, Loc, and preceding incomplete-Get EOF state are not published as a successful Seek.
- [x] Keep the regression alongside existing Binary/Random Seek failure cases; no new test file.
- [ ] Execute focused Binary Seek failure tests, the full Get/Put/Seek/EOF matrix, and `go test ./...` on a runner with actionable logs.
- [ ] Decide rollback policy for post-Truncate verification failures only after confirming MS-VBAL/provider contract and reference-runtime behavior; current test explicitly documents the existing partial side effect instead of assuming rollback.
- Test commit: `3a58775be25850d23e7b29239500a55f5cbba0c6`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Random Seek post-extension size-verification failure

- [x] Add `TestRandomSeekReportsSizeVerificationFailureAfterExtension` to the existing `internal/interpreter/binary_file_io_test.go`.
- [x] Exercise Random record 2 partial Get (record length 4, physical file length 6), then Seek record 3; the provider permits extension but fails the post-Truncate Size verification.
- [x] Assert the provider error is discoverable, the extension side effect remains explicit, and the actual cursor stays at byte 6.
- [x] Assert the prior incomplete-Get EOF state remains true and Random Loc remains at its prior value; failed Seek does not publish the requested record position.
- [x] Keep Binary and Random Seek extension/verification failures together in the existing file-I/O test file.
- [ ] Execute focused Binary/Random Seek regressions and full `go test ./...` on a runner with actionable logs.
- [ ] Continue comparing provider-failure side effects with MS-VBAL §5.4.5.3 and reference VBA behavior; do not infer rollback requirements from successful-operation semantics.
- Normative cross-reference: MS-VBAL §5.4.5.3 defines Seek behavior; §5.4.5.11–§5.4.5.12 define Random record data operations. This regression covers provider failure handling, not a new claim of full clause coverage.
- Test commit: `300b4a50e0fd9be4d681dec08ffdd146389d6895`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Binary read-only Seek beyond EOF

- [x] Add `TestBinarySeekBeyondEOFReadOnlyDoesNotExtend` to `internal/interpreter/binary_file_io_test.go`.
- [x] Verify Binary Seek on a Read-access file can move the file pointer beyond EOF while preserving the original file bytes and size.
- [x] Verify a subsequent Get reports EOF and does not extend or mutate the read-only file.
- [x] Keep this test adjacent in concept to the existing `TestRandomSeekBeyondEOFRespectsFileAccess`; both modes now have explicit Read-access Seek coverage.
- [x] Reconfirm normative wording against the published MS-VBAL §5.4.5.3: the extension rule is conditional on access not being Read, while the file-pointer-position is still set to the requested valid position.
- [ ] Run focused Binary/Random Seek tests and `go test ./...` with actionable runner logs.
- [ ] Audit project clause mapping against the currently published MS-VBAL revision 3.0 (published 2026-08-18); existing older revision references must not be treated as proof of current-revision coverage.
- Test commit: `6423bdaca0096cb54dca510bae6b43b838afe1d3`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Read-only Seek query and Loc invariants

- [x] Extend the existing Random read-only Seek test to assert `Seek(fileNumber)` reports the new record position after an explicit reposition beyond EOF.
- [x] Extend the Binary read-only Seek test to assert `Seek(fileNumber)` reports the new 1-based byte position after repositioning beyond EOF.
- [x] In both modes, assert `Loc(fileNumber)` remains unchanged by positioning alone; Loc tracks the last read/written location, whereas Seek reports the next-operation position.
- [x] Keep all related assertions in `internal/interpreter/binary_file_io_test.go`, alongside the existing mode-specific Seek tests.
- [ ] Execute focused tests and full suite on a runner with actionable logs.
- Normative references: MS-VBAL §5.4.5.3 (Seek statement) and §6.1.2.5.1.8–§6.1.2.5.1.10 (Loc, LOF, Seek function); Microsoft's public VBA reference also distinguishes the next-operation position returned by Seek from Loc's last-read/written position. Current accessible MS-VBAL PDF is Release 2014-04-30; no unsupported claim is made here that this is a newly published 2026 revision.
- Test commit: `3dea8beb8686fae8399f295f2fd8e0385d69e55b`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Random Open default record length

- [x] Add `TestRandomOpenDefaultsRecordLengthTo128` to the existing `internal/interpreter/binary_file_io_test.go` module test file.
- [x] Verify Random Open without an explicit Len clause selects the protocol default record length of 128 bytes.
- [x] Verify the initial Random file-pointer position reports record 1.
- [x] Verify seeking to record 2 uses a 128-byte boundary and extends a writable file to the complete 256-byte target record.
- [x] Confirmed against MS-VBAL §5.4.5.1 Open Statement: absent Random Len defaults to 128; Random file-pointer-position initially points at the first record.
- [ ] Execute focused tests and full suite with actionable runner logs.
- Test commit: `708c23bf79156a84d786055eb2b7fc64a157916b`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Random Put short-payload record extent

- [x] Rechecked MS-VBAL §5.4.5.11: Random Put writes at `record-number * record-length`; a payload longer than Len raises error 59; bytes beyond a shorter payload up to the record boundary have unspecified contents.
- [x] Fix Random Put so a successful short payload extends the file to the complete fixed-length record boundary before advancing the stream cursor.
- [x] Add `TestRandomPutShortPayloadExtendsFileToRecordBoundary` to the existing `internal/interpreter/binary_file_io_test.go`; assert file extent, next-record cursor, and Loc without asserting unspecified padding bytes.
- [ ] Execute focused tests and full suite with actionable runner logs.
- Normative reference: MS-VBAL §5.4.5.11, PDF page 113 (Microsoft, Release 2014-04-30). Microsoft VBA Put reference independently describes record-boundary padding and the error for payloads larger than Len.
- Implementation commit: `497e2a8a3a256e49c636c4d37cc35273f7d2de1d`.
- Test commit: `37969a10d47e492c6db62c22ce181cba2bd69ada`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Random Get implicit record progression

- [x] Add `TestRandomGetImplicitRecordAdvancesByConfiguredRecordLength` to the existing `internal/interpreter/get_put_file_test.go` file-I/O statement test module.
- [x] Exercise a Long value occupying fewer bytes than Len=8, with four trailing bytes in each record.
- [x] Verify explicit Get #14, 1 consumes the full 8-byte record even though the destination Long uses four bytes.
- [x] Verify omitted record number on the next Get starts at record 2, with cursor at byte 16 and Loc=2.
- [x] Cross-check MS-VBAL §5.4.5.12: omitted record number uses the current file-pointer-position; Random Get positions the stream at the selected record boundary. Microsoft Learn's Get remarks independently document progression on record-length boundaries when the value is shorter than Len.
- [ ] Execute focused tests and full suite with actionable runner logs.
- Normative references: MS-VBAL §5.4.5.12, PDF page 114; Microsoft Learn Get statement.
- Test commit: `dced2e3d89f53008b9d9b9c4cdcc0ad1147595c8`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Truncated Random Get and EOF state

- [x] Add `TestRandomGetTruncatedRecordSetsEOFWithoutCommittingDestination` to the existing `internal/interpreter/get_put_file_test.go` file-I/O statement test module.
- [x] Verify a complete first record leaves EOF False and updates the destination.
- [x] Verify a partial second record makes Get fail, sets EOF True, preserves the previous destination value, and leaves Loc at the last fully completed record.
- [x] Verify the partial bytes are consumed; explicit Seek does not erase the last-Get EOF condition, while a subsequent complete Get clears it.
- [x] Cross-check Microsoft VBA EOF documentation: for Random/Binary, EOF remains False until the last executed Get cannot read a whole record. Cross-check MS-VBAL §5.4.5.12 for Get's record selection and whole-record read semantics.
- [ ] Execute focused tests and full suite with actionable runner logs.
- Normative references: Microsoft Learn EOF Function; MS-VBAL §5.4.5.12 Get Statement.
- Test commit: `c6f7ae68df3b0f09adb1c082858cf28c4084d1c5`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.

- Correction commit: `097b275a75b871c71fc89397fa7d0b165b769c1d`. The EOF condition tracks the last executed Get, not the current cursor position; Seek alone must not clear it.


## 2026-12-19 — Binary/Random Get EOF and Loc recovery matrix

- [x] Add `TestBinaryAndRandomGetPartialReadEOFAndLocRecovery` to the existing `internal/interpreter/get_put_file_test.go` module.
- [x] Binary partial Get: verify EOF=True and Loc reports the last byte actually read.
- [x] Random partial Get: verify EOF=True while Loc remains the last fully completed record.
- [x] For both modes, restore a readable provider, complete a later Get, and verify EOF=False plus the mode-specific Loc update.
- [x] Cross-check Microsoft Learn EOF, Get, and Loc semantics. EOF is based on whether the last Get could read an entire record; Binary Loc is the last byte read, while Random Loc is the last record read/written.
- [ ] Execute focused tests and full suite with actionable runner logs.
- Normative references: Microsoft Learn EOF Function, Get Statement, Loc Function; MS-VBAL §5.4.5.12 Get Statement.
- Test commit: `f7dae469d50761785b647a225044ac2b8f3cb655`. Runtime execution remains unverified; no pass is claimed. LP-05 remains **In progress**.


## 2026-12-19 — Random Put preserves the last-Get EOF state

- [x] Add `TestRandomPutDoesNotClearLastGetEOF` to the existing `internal/interpreter/binary_file_io_test.go` module test file.
- [x] Create a physically incomplete Random Get and verify EOF=True.
- [x] Perform a complete Random Put to an earlier record and verify EOF remains True while Loc publishes the written record.
- [x] Perform a subsequent complete Random Get and verify EOF becomes False and Loc reflects the read record.
- [x] Keep the regression with the existing Binary/Random file-pointer tests; no new test file.
- [ ] Execute the focused Random Get/Put/EOF tests and full `go test ./...` on a runner with actionable logs.
- [ ] Continue the LP-05 state-transition matrix for Lock/Unlock, Print/Write, and failed provider operations; distinguish last-Get EOF from pointer and write side effects.
- Test commit: `e751837f0d50cc5a5531e57b5d3de9b2f667f583`. Runtime execution remains unverified; no test pass is claimed.
- Protocol scope: isolates successful Random Put from the last-Get EOF state; does not claim complete EOF/Loc or file-I/O conformance.


## 2026-12-19 — Binary/Random Lock and Unlock preserve last-Get EOF

- [x] Add Binary and Random regressions in the existing `internal/interpreter/binary_file_io_test.go` after an incomplete Get establishes EOF=True.
- [x] Verify successful Lock and Unlock do not replace the last-Get EOF result, change Loc, or move the stream cursor.
- [x] Reuse the existing Binary/Random file-I/O module test file; no new test file.
- [ ] Execute the focused lock/EOF regression and full `go test ./...` on a runner with actionable logs; commit creation is not a test pass.
- [ ] Continue LP-05 provider-failure audit for failed Lock/UnlockAll and CloseAllFiles retry semantics, distinguishing VBA-visible protocol behavior from provider-specific partial-failure contracts.
- Test commit: `7de2bae0e1acfb56d6c5d102b7ad5b2217635ee1`. Runtime execution remains unverified.
- Protocol scope: verifies that Lock/Unlock do not supersede the most recent Get result used by EOF; it does not establish all lock-range conflict, provider failure, or cross-process locking behavior.


## 2026-12-19 — failed and retried UnlockAll preserves last-Get EOF

- [x] Add a Random-mode regression in the existing `internal/interpreter/builtin_file_io_test.go` after an incomplete Get establishes EOF=True.
- [x] Verify provider-rejected UnlockAll retains both provider locks and interpreter bookkeeping, and does not alter EOF.
- [x] Restore the provider, retry UnlockAll successfully, verify all locks are released and EOF still reflects the prior incomplete Get.
- [x] Keep the test with existing Lock/Unlock provider-failure cases; no new test file.
- [ ] Run the focused test and full Go suite on an available runner; no test pass is claimed without execution output.
- [ ] Extend LP-05 with lock conflict semantics, provider partial-side-effect behavior, and sequential-mode whole-file locking against the normative contract.
- Test commit: `25228bc33b64b9afa6e8dbb409cb9b2e361554f7`. Runtime verification remains pending.


## 2026-12-19 — Sequential Input/Output/Append whole-file lock normalization

- [x] Add table-driven coverage for Input, Output, and Append in the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Verify supplied range arguments normalize to provider whole-file range `(0, 0)` for all sequential modes.
- [x] Verify interpreter bookkeeping records the same whole-file key.
- [x] Verify Unlock with different valid range arguments releases the sequential whole-file lock, matching the mode's whole-file normalization.
- [x] Keep the cases in the existing file-I/O module test file; no new test file.
- [ ] Execute focused and full Go tests on a runner with actionable logs; commit creation is not a test pass.
- [ ] Continue LP-05 protocol audit for Random/Binary range lock boundaries, overlapping ranges, provider partial-side-effect failures, and the normative VBA distinction between Lock/Unlock forms.
- Test commit: `04599ef419aefe3dcb8fea4ea64bbc1b190c51b3`. Runtime verification remains pending.
- Protocol scope: verifies interpreter/provider normalization for sequential modes; does not establish OS-level inter-process lock enforcement.


## 2026-12-19 — Provider-defined overlapping Lock range behavior

- [x] Add a provider fixture that rejects overlapping byte ranges while accepting disjoint ranges.
- [x] Verify the interpreter delegates overlap decisions to the provider rather than imposing an undocumented universal overlap rule.
- [x] Verify a provider-rejected overlapping Lock does not publish or erase interpreter bookkeeping or mutate the provider's existing lock set.
- [x] Verify a disjoint second range can coexist and both exact ranges can be unlocked independently.
- [x] Keep the regression with existing Lock/Unlock tests in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Execute focused and full Go tests; no pass is claimed without runtime output.
- [ ] Continue LP-05 audit for provider error atomicity and external-agent enforcement; MS-VBAL explicitly leaves concrete lock mechanisms and applicability implementation-defined.
- Test commit: `8da1e2a3ebdb278d06ddbf668798193e219f041c`. Runtime verification remains pending.
- Normative source: [MS-VBAL §5.4.5.4 Lock Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/5ff8a0e5-4e44-45a3-92a6-3c77cea3e3c5).
- Protocol scope: validates interpreter delegation and bookkeeping under one provider conflict policy; it does not claim that all providers must reject overlapping ranges.


## 2026-12-19 — Omitted-range whole-file Lock in Binary and Random modes

- [x] Add source-level VBA statement coverage for `Lock #n` / `Unlock #n` with no range in Binary mode.
- [x] Add the same omitted-range coverage in Random mode, separately from the one-record `Lock #n, record` form.
- [x] Assert provider state and interpreter bookkeeping both publish the explicit whole-file key `(0, 0)`, then both clear after Unlock.
- [x] Keep the cases alongside the existing file lock module tests in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Run focused and full Go tests; runtime verification remains pending.
- [ ] Continue LP-05: clarify provider lock method error atomicity and test the exact VBA grammar/semantics for omitted range, single position, and inclusive ranges.
- Test commit: `e042cabfa95286ebbf79007fc4e985e201ab756a`.
- Status: explicit whole-file Lock/Unlock source-level cases now cover Binary and Random; protocol and runtime verification remain in progress.


## 2026-12-19 — File range-lock Provider failure atomicity contract

- [x] Define `VBAFileRangeLocking` operations as failure-atomic: a non-nil error must leave the provider lock set unchanged.
- [x] Explain why the contract is required: interpreter bookkeeping is committed only after provider success, and callers rely on retry after errors.
- [x] State the adapter requirement for non-atomic host APIs: adapt/compensate internally rather than implementing this interface with partial mutation on error.
- [x] Audit existing `TestLockUnlockProviderFailuresPreserveBookkeeping`: Lock, exact Unlock, and UnlockAll failure paths each assert provider state and interpreter bookkeeping remain unchanged, then verify successful retry.
- [ ] Add provider-specific conformance tests for every concrete external lock adapter as those adapters are introduced; the interface contract alone cannot prove third-party implementations comply.
- [ ] Run focused and full Go tests; runtime verification remains pending.
- Status: interface contract clarified; implementation behavior unchanged. A provider that cannot guarantee failure atomicity is not conformant to this interface.
- Contract commit: `73de34f73f71e31bccd71e22cee16a248955f8f2`.


## 2026-12-19 — Random record and Binary byte Lock range boundaries

- [x] Add source-level VBA tests for single-position `Lock #n, value` and inclusive `Lock #n, start To end` in Random mode.
- [x] Add the same forms in Binary mode.
- [x] Assert the provider and interpreter bookkeeping preserve the exact 1-based inclusive endpoints: single value becomes `value..value`, and ranges remain `start..end`.
- [x] Verify exact matching Unlock clears both states.
- [x] Keep all cases in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Run focused and full Go tests; runtime verification remains pending.
- [ ] Continue protocol audit for Lock/Unlock error conditions, omitted-start grammar, and provider conformance.
- Status: source-level endpoint/unit regression coverage added; this asserts the interpreter passes Random record indices and Binary byte positions unchanged to the provider.
- Test commit: `ec50c1ac8f537b55d8f5aa68ec104936a972d57a`.


## 2026-12-19 — Omitted start in Unlock record-range

- [x] Extend the existing omitted-start range test to use `Unlock #55, To 6` after `Lock #55, To 6`.
- [x] Assert both provider lock state and interpreter bookkeeping are cleared.
- [x] Keep the regression case in the existing file-I/O lock test module.
- [ ] Run focused and full Go tests; runtime verification remains pending.
- Status: verifies the MS-VBAL static semantic default (omitted start is integer 1) symmetrically for Lock and Unlock, and ensures their evaluated inclusive ranges match.
- Test commit: `6bbd45306666d2b7fa656ab5f7a7f9b91dc37b3a`.
- Specification: MS-VBAL §5.4.5.4–§5.4.5.5; Microsoft Learn Lock/Unlock reference.


## 2026-12-19 — Lock/Unlock validation failure state preservation

- [x] Strengthen the reversed-range Lock regression to assert that neither provider locks nor interpreter bookkeeping are changed.
- [x] Strengthen duplicate Lock coverage to assert that the original lock remains exactly once in both states after the second Lock fails.
- [x] Strengthen mismatched-range Unlock coverage to assert that the previously acquired provider lock and interpreter bookkeeping remain intact after rejection.
- [x] Keep all cases in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Run focused and full Go tests; runtime verification remains pending.
- Status: expanded error-path state assertions; no runtime behavior change. Confirms rejected invalid/duplicate Lock and non-matching Unlock operations do not silently publish or discard lock state.
- Test commit: `3d9a417554f44a6dc37b86a22bab0a5a9b1a36cc`.


## 2026-12-19 — Lock/Unlock range Long coercion and boundaries

- [x] Audit `executeLockUnlockFile`: start/end expressions are evaluated and passed through `runtime.CLng`, matching MS-VBAL Let-coercion to declared type Long.
- [x] Add source-level Lock coverage for floating-point range expressions and banker's rounding (`2.5 To 4.5` => `2 To 4`).
- [x] Add source-level Unlock coverage confirming the same Long coercion is applied before exact-range matching.
- [x] Add rejection/state-preservation cases for zero, negative, and values above the VBA Long maximum in both range endpoints.
- [x] Keep all cases in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Run focused and full Go tests; runtime verification remains pending.
- Status: audit confirms the implementation already uses `runtime.CLng`; this increment locks down rounding, overflow, positive lower bound, and no-state-publication behavior with regression tests.
- Test commit: `dc106dc71d96a7b343c815e95b0d25c306f01143`.
- Specification: MS-VBAL §5.4.5.4–§5.4.5.5 and §5.5.1.2.1 (numeric Let-coercion); Long is signed 32-bit.


## 2026-12-19 — Failure-atomic VBA file stream Close contract

- [x] Make the `VBAFileStream.Close` provider contract explicit: an error must leave the stream open and provider resources/locks intact; success releases them.
- [x] Reuse existing fail-once Close and CloseAllFiles retry regressions in `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [x] Add source-level `Close #` retry coverage with an injected fail-once provider in the existing `builtin_file_io_test.go`.
- [ ] Run focused Close/Lock/Unlock tests and `go test ./...` with actionable runner output.
- [ ] Audit concrete providers for the failure-atomic Close guarantee.
- Status: **In progress**; interface contract committed in `d96000d5006f6c95ea48941ebb1e4f8a2be8d910`, source-level retry regression in `109ee39a8b4c5b07532618de9d8376c553aef511`; detailed progress: [Close failure-atomicity addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-19_CLOSE_FAILURE_ATOMICITY.md). No test pass is claimed.


## 2026-12-19 — Random Seek provider resize failure atomicity

- [x] Add a Random-mode regression using a 4-byte record length and a provider that rejects extension when seeking to record 3.
- [x] Assert the provider error is preserved with `errors.Is`.
- [x] Assert the underlying cursor remains at its original byte offset and `LOF` remains unchanged.
- [x] Assert `EOF` retains its pre-failure state; seeking to a record beyond the current end must not itself mark an incomplete Get.
- [x] Keep the case in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Run focused Random Seek and full Go tests with actionable runner output.
- Status: regression committed; runtime execution remains pending.
- Test commits: `ec2c6418c0bbacef7a8992e4dbd8bc9abed62e6a`, `01012768f8288f7ed4bcb902a18a76d23ec11e4a`.


## 2026-12-19 — Runtime error mapping and Automation dispatch-reference test ownership

- [x] Consolidate the five runtime error-mapping test files into `internal/runtime/errors_test.go`; preserve every test and helper declaration.
- [x] Consolidate the four dispatch-reference lifecycle/lease/expiry/borrowed-object cleanup files into `internal/runtime/automation_dispatch_reference_lifecycle_test.go`; keep the core binding/writeback contract tests separate.
- [x] Preserve source-file provenance comments and merge imports without changing test bodies or assertions.
- [ ] Execute focused runtime tests and full `go test ./...` on a runner with actionable output; no test pass is claimed by source consolidation.
- [ ] Resume P0 language-protocol work: finish LP-01 clause matrix and continue LP-02/LP-03/LP-05/LP-06 with normative clause, implementation, test, and validation evidence. Test-file consolidation is not protocol coverage.


## 2026-12-19 — Random Put existing record-buffer remainder

- [x] Audit short Random-mode Put: existing suffix bytes are preserved; only the supplied serialized prefix is overwritten.
- [x] Add a two-record regression to the existing `internal/interpreter/get_put_file_test.go`, asserting untouched suffix bytes and next-record cursor positions.
- [x] Record the focused scope and remaining provider-failure work in [Random Put buffer remainder addendum](DEVELOPMENT_PLAN_ADDENDUM_2026-12-19_RANDOM_PUT_BUFFER_REMAINDER.md).
- [ ] Execute the focused regression and full `go test ./...` with actionable runner output; commit creation is not a test pass.
- [ ] Extend LP-05 with partial provider write/resize failure semantics and distinguish normative record-boundary behavior from host stream guarantees.
- Status: regression added; implementation behavior unchanged; runtime verification pending.
- Test commit: `3232a82a8278b67aba8b635745c4d6154f0bbb55`.
- Plan commit: `4985ff29066bb7a3ce933f6f9f776c013921f726`.


## 2026-12-19 — Random Put variable-length String buffer preservation

- [x] Add a source-level Random Put regression for a variable-length String written into a pre-existing fixed-length record.
- [x] Assert the two-byte little-endian String length descriptor, payload bytes, and exact preservation of the unused pre-existing record suffix.
- [x] Correct the `PutFileRecord` implementation comment: MS-VBAL explicitly specifies existing file-buffer contents as the Random-mode padding source; newly allocated bytes remain provider-owned.
- [x] Keep the case in the existing `internal/interpreter/get_put_file_test.go`; no test file added.
- [ ] Execute focused Get/Put tests and `go test ./...`; no passing result is claimed.
- Status: regression and protocol-comment correction committed; runtime verification pending.
- Test commit: `9fe1cc2d6d41e7e50eb7136d91c5924853d2b8bf`.
- Comment commit: `8233190e77f7f87304ac97864c6cbf4246d21929`.
- Specification: [Microsoft VBA Put statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement), Random-mode short-record padding and variable-length String descriptor.


## 2026-12-19 — Random Put Variant String existing-buffer suffix

- [x] Add a source-level Random Put Variant String regression to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Assert the two-byte VarType 8 descriptor, two-byte string-length descriptor, payload, and exact preservation of the three unused bytes in a pre-existing 8-byte record.
- [x] Verify the same value can be read back by Random Get.
- [x] Keep ordinary String and Variant String serialization cases together in the existing Get/Put module test file.
- [ ] Execute focused Get/Put tests and `go test ./...`; runtime verification remains pending.
- Status: regression committed; implementation behavior unchanged; no test pass is claimed.
- Test commit: `c9dc466506fd12695247a5c5815760ccd86a55a5`.
- Specification: [Microsoft VBA Put statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement) and [Get statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/get-statement).


## 2026-12-19 — Binary Put ordinary String explicit byte position

- [x] Add source-level Binary Put coverage for an ordinary variable-length String at explicit byte position 3.
- [x] Assert Binary mode writes only the raw three character bytes (no two-byte length descriptor), overwrites only the addressed range, and preserves the trailing file bytes.
- [x] Assert the underlying stream cursor advances to byte offset 5 after writing three bytes from 1-based position 3.
- [x] Keep this case in `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Get/Put tests and `go test ./...`; runtime verification remains pending.
- Status: regression committed; implementation behavior unchanged; no test pass is claimed.
- Test commits: `ae465215beb0fd2601bb5b5684fdcef5dd888a23`, `17e3cbb953e132e00be1cdc3d63a2ffb0ac109e1`, `a0fe2571e03db37c0ceacee1047202f858a16ac8`.
- Specification: [Microsoft VBA Put statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/put-statement).


## 2026-12-19 — Random dynamic-array maximum-rank encoder boundary

- [x] Compare encoder and decoder rank boundaries: decoder already had a 60-dimension acceptance regression; encoder lacked a matching maximum-rank boundary case.
- [x] Add `TestRandomDynamicArrayEncoderAcceptsMaximumProtocolRank` to the existing `internal/interpreter/vba_binary_codec_test.go`.
- [x] Assert all 60 dimension count/lower-bound fields, scalar payload placement, exact consumed byte count, and decode round-trip bounds.
- [x] Keep codec-level serialization tests together; no new test file.
- [ ] Execute focused codec tests and full `go test ./...`; runtime verification remains pending.
- Status: encoder boundary regression committed; implementation unchanged; no test pass is claimed.
- Test commit: `3dbcbc1f0667267121d46685f83e4acb9726246c`.


## 2026-12-19 — Random dynamic-array rank upper rejection boundary

- [x] Pair the existing 60-dimension encoder acceptance case with a one-over-limit rejection case.
- [x] Add `TestRandomDynamicArrayEncoderRejectsRankAboveProtocolMaximum` to the existing `internal/interpreter/vba_binary_codec_test.go`.
- [x] Construct a 61-dimensional array with one element per dimension so the test isolates rank validation rather than payload size.
- [x] Keep array codec boundary tests in the existing codec test file.
- [ ] Execute focused codec tests and full `go test ./...`; runtime verification remains pending.
- Status: encoder rank rejection regression committed; implementation unchanged; no test pass is claimed.
- Test commit: `1a1acb310481cd5cafc3cb8199145708bb6d55fe`.


## 2026-12-19 — MS-VBAL Variant descriptor-domain audit

- [x] Audit all 13 declared-Variant type descriptors against MS-VBAL §5.4.5.11 and reconcile the exact 16-bit accepted domain with existing exhaustive decoder tests.
- [x] Confirm Binary and Random round-trip coverage for every supported scalar subtype; unsupported Object/UDT/unknown kinds remain rejected.
- [x] Record the detailed normative audit in `docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-18_LANGUAGE_PROTOCOL_COVERAGE.md`.
- [ ] Execute focused Variant codec tests and full `go test ./...`; runtime verification remains pending.
- Status: descriptor table/domain audit complete at source/test level; broader LP-05/LP-06 coverage remains **In progress**.
- Documentation commit: `15efd586592ccebd4655ee644d063e02a2fd46e0`.
- Normative source: [MS-VBAL §5.4.5.11](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/46eeacb8-7a06-4ec8-9736-eea42de4eeca).


## 2026-12-19 — LOF VBA Long result boundary

- [x] Audit `LOF`'s language-visible result type: MS-VBAL exposes file length as a VBA Long, so values above signed 32-bit maximum must not wrap when surfaced to VBA.
- [x] Add `TestLOFEnforcesVBALongLengthBoundary` to the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Cover exactly `math.MaxInt32` as accepted and `math.MaxInt32+1` as rejected through both the context primitive and the language builtin.
- [x] Keep the regression in the existing file-I/O builtins test module; no new test file and no implementation change (the existing guard was correct).
- [ ] Execute focused file-I/O tests and full `go test ./...`; runtime verification remains pending.
- Status: LOF Long-boundary regression committed; implementation unchanged; no test pass is claimed.
- Test commit: `50738b479c2c1e71ed330914678e86194b83302d`.
- Normative reference: [MS-VBAL File Statements](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/2fd9c1be-0d9a-4b29-b5ac-c9d51ce483cf).


## 2026-12-19 — Loc and Seek VBA Long result boundaries

- [x] Audit the language-visible `Loc` and `Seek` builtins: both return VBA Long even though internal stream positions are represented as int64.
- [x] Add `TestLocAndSeekEnforceVBALongResultBoundary` to the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Cover `Loc` at `math.MaxInt32` and one above, checking both the internal position primitive and the VBA builtin.
- [x] Cover `Seek`'s one-based current position at `math.MaxInt32` and one above, checking both the internal primitive and VBA builtin.
- [x] Keep tests in the existing file-I/O builtins test file; no implementation change because builtin guards already reject overflow.
- [ ] Execute focused file-I/O tests and full `go test ./...`; runtime verification remains pending.
- Status: Loc/Seek Long-boundary regressions committed; implementation unchanged; no test pass is claimed.
- Test commit: `865f7e4b314bd81fefb488cad21afd4b40d3d081`.


## 2026-12-19 — VBA file-number domain and FreeFile upper boundary

- [x] Audit the file-number domain enforced by the interpreter against the VBA file I/O protocol: valid numbers are 1 through 511.
- [x] Add `TestVBAFileNumberDomainAndFreeFileUpperBoundary` to the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Verify file number 1 and 511 are accepted, while 0 and 512 are rejected.
- [x] Fill the high FreeFile range except its final slot and verify `FreeFile(1)` returns 511; then occupy 511 and verify exhaustion is reported.
- [x] Keep coverage in the existing file-I/O builtins test file; no implementation change because current validation and allocation logic already enforce the domain.
- [ ] Execute focused file-I/O tests and full `go test ./...`; runtime verification remains pending.
- Status: file-number domain boundary regression committed; implementation unchanged; no test pass is claimed.
- Test commit: `8c3c7d3ad37161ebf05fbf92fb9f5aaa3239ae65`.


## 2026-12-19 — Open Random Len Integer boundary coverage

- [x] Audit the Random-mode `Open ... Len` record-length boundary: the VBA Integer domain is 1 through 32767; zero is invalid.
- [x] Add `TestOpenRandomLenAcceptsBothVBAIntegerBoundaries` to the existing `internal/interpreter/builtin_file_io_test.go`.
- [x] Verify source-level `Open` accepts `Len = 1` and `Len = 32767`, configures the exact record length, and rejects `Len = 0` before registering/opening the file.
- [x] Keep the regression in the existing file-I/O test module; no implementation change because existing validation already enforces the lower and upper bounds.
- [ ] Execute focused file-I/O tests and full `go test ./...`; runtime verification remains pending.
- Status: Random Open Len minimum/maximum regression committed; implementation unchanged; no test pass is claimed.
- Test commit: `5c0bbb9e705841ebc5469fe6c260a4ae63e7b05e`.


## 2026-12-19 — Random Get source-level retry after every truncated prefix

- [x] Extend `TestRandomGetTruncatedRecordPreservesDestinationAtEveryPrefixLength` in the existing `internal/interpreter/get_put_file_test.go`.
- [x] For every truncated prefix length (0–3 bytes), repair the same open stream after the failed source-level Get and retry the same record through a second VBA Get statement.
- [x] Assert the retry publishes the complete Long destination, clears EOF, updates Random Loc to record 2, and advances the cursor to the next record boundary.
- [x] Record detailed scope and validation state in [Random Get retry status addendum](DEVELOPMENT_STATUS_ADDENDUM_2026-12-19_RANDOM_GET_RETRY.md).
- [ ] Execute the focused regression and full `go test ./...` with actionable runner output; commit creation is not a test pass.
- Status: source-level recovery coverage committed; runtime verification pending. LP-05/LP-06 remain **In progress**.
- Test commit: `3b684bc506d8f526cb51e959942730b079ed3fdb`.
- Status addendum commit: `a6e69a5aaad400d0960bb65a0d63d5a9395d4459`.

## 2026-12-19 — Random Get provider I/O failure remains distinct from physical EOF

- [x] Add a direct Random Get regression for a provider that returns a partial record together with a non-EOF I/O error.
- [x] Verify the provider error is not classified as `io.EOF`/`io.ErrUnexpectedEOF` and does not overwrite the previous EOF state.
- [x] Verify Loc remains the last completed record after the failed read.
- [x] Restore the provider and retry the same explicit record; verify the complete payload, Loc, EOF, and byte cursor.
- [x] Cover both prior EOF states (false and true) to prove a non-EOF provider error preserves the previous last-Get state.
- [x] Keep coverage in the existing `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Random Get tests and `go test ./...` with actionable Linux/Windows runner output.
- [ ] Extend the provider-failure matrix to seek failures before read, zero-progress reads, and provider errors after a full byte count; keep host-provider behavior separate from MS-VBAL EOF semantics.
- Test commit: `5bf4230fcb50aa08a96ae5df5376b1ed40d0efc2`. Execution is pending; no test pass is claimed.
- Protocol scope: distinguishes non-EOF provider failure from physically incomplete Random Get; does not claim complete Random Get or file-I/O conformance.

## 2026-12-19 — Complete Get payload with deferred provider error

- [x] Add `TestBinaryAndRandomGetCompleteReadWinsOverDeferredProviderError` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Cover Binary byte reads and Random record reads when the provider returns the entire requested byte count together with a non-nil error.
- [x] Assert a complete payload is accepted, EOF remains false, Loc reflects the completed read, and the cursor reaches the requested end.
- [x] Reuse the existing provider fault-injection helper; no new test file and no runtime behavior change.
- [ ] Execute focused and full tests; CI runner execution is still pending, so no pass is claimed.
- Test commit: `19c94f3225a5afa2e8fa52f5b57d54fd829b1cc9`.
- Protocol boundary: exercises Go stream-provider read semantics at the VBA Get boundary; does not by itself establish a new MS-VBAL rule.

## 2026-12-19 — Random Get provider seek failure

- [x] Add `TestRandomGetSeekFailurePreservesLastGetState` in the existing `internal/interpreter/get_put_file_test.go`.
- [x] Inject a seek error without moving the backing stream; verify no bytes are read and Loc remains the last completed record.
- [x] Verify both prior EOF states are preserved, then restore the provider and retry the same record successfully.
- [x] Keep this as provider-contract regression coverage; no runtime change or additional test file.
- [ ] Execute focused and full tests; CI is still queued and no pass is claimed.
- Test commit: `5092baa1fb78027e3616cd92858d6a0ff7f3f3ae`.

## 2026-12-19 — Random Put provider seek failure before write

- [x] Add `TestRandomPutSeekFailureDoesNotModifyFileOrAdvanceLoc` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Inject a provider seek failure before the write and verify file bytes remain unchanged.
- [x] Verify Loc and the underlying stream cursor remain at their prior values.
- [x] Restore the provider and retry the same record; verify bytes, next-record cursor, and Loc.
- [x] Keep all Random/Binary Get/Put provider-boundary tests together; no new test file and no runtime implementation change.
- [ ] Execute focused Put tests and full `go test ./...`; no pass is claimed until runner output is available.
- Test commit: `787277f05007cde469a88534f50f81dbe080ca73`.
- Protocol boundary: this is a host stream-provider failure regression, not a standalone MS-VBAL conformance claim.

## 2026-12-19 — Random Put zero-progress provider write

- [x] Add `TestRandomPutZeroProgressWriteCanBeRetried` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Inject a `(0, nil)` write result for a non-empty Random record and verify it is normalized to `io.ErrShortWrite`.
- [x] Verify file bytes and the last completed Loc are unchanged; confirm the cursor remains at the requested record start.
- [x] Restore the provider and retry the same record; verify the complete payload, Loc, and next-record cursor.
- [x] Keep the regression in the existing Get/Put test module; no new test file and no runtime implementation change.
- [ ] Execute focused Random Put tests and full `go test ./...`; no pass is claimed until CI provides runner output.
- Test commit: `94d45f013110e938da6692a5ed6f886bb5a76b4b`.
- Protocol boundary: covers the host stream Writer zero-progress contract and VBA Random Put error propagation; it is not an independent MS-VBAL rule claim.

## 2026-12-19 — Random Put post-write next-record seek failure

- [x] Add `TestRandomPutAdvanceSeekFailureRetainsWrittenRecordAndCanRetry` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Inject a one-shot failure only when positioning at the next record boundary, after the record payload has been accepted.
- [x] Verify accepted bytes and Loc are retained, while the failed positioning attempt restores the immediate post-write cursor.
- [x] Retry the same record after provider recovery and verify the record contents, Loc, and next-record cursor.
- [x] Keep the regression in the existing Get/Put test module; no new test file and no runtime implementation change.
- [ ] Execute focused Random Put tests and full `go test ./...`; no pass is claimed until CI provides runner output.
- Test commit: `55ba5230620b2129de402f3e5106dcc0e5df2d87`.
- Protocol boundary: covers a host stream-provider positioning failure after successful payload acceptance; does not independently establish a new MS-VBAL rule.

## 2026-12-19 — Binary Put zero-progress provider write

- [x] Add `TestBinaryPutZeroProgressWriteCanBeRetried` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Inject a `(0, nil)` write for a non-empty Binary Put with an explicit 1-based position and verify `io.ErrShortWrite`.
- [x] Verify bytes and prior byte Loc remain unchanged, and the stream stays at the explicit target offset.
- [x] Restore the provider and retry; verify only the requested byte range changes and Loc/cursor reflect accepted bytes.
- [x] Keep Binary and Random Put provider-boundary tests in the same test file; no runtime change.
- [ ] Execute focused Binary/Random Put tests and full `go test ./...`; CI runner output is pending.
- Test commit: `8369fa81b2837e5670c3fa1e88686c7fd7fb5d55`.
- Protocol boundary: covers Go stream Writer zero-progress behavior and Binary Put error propagation, not an independent MS-VBAL clause.

## 2026-12-19 — Random Put record-extent failure and retry

- [x] Add `TestRandomPutExtentFailureRetainsWrittenPrefixAndCanRetry` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Inject a one-shot provider Truncate failure after a short Random record payload has been accepted.
- [x] Verify accepted prefix bytes, record Loc, and stream cursor remain observable after extension fails.
- [x] Retry the same record after provider recovery; verify the record extent is completed, provider-created extension bytes are retained, and cursor advances to the next record.
- [x] Keep the regression in the shared Get/Put test file; no runtime implementation change or new test file.
- [ ] Execute focused Random Put tests and full `go test ./...`; no pass is claimed until CI provides runner output.
- Test commit: `5a604d9e20f06d5fd7bf7ca5c516ee150ed489a0`.
- Protocol boundary: tests provider failure/recovery around the existing MS-VBAL file-size extension path; it does not establish a new language rule.

## 2026-12-19 — Random Seek record-extent failure and retry

- [x] Add `TestRandomSeekExtentFailurePreservesCursorAndCanRetry` to the shared `internal/interpreter/get_put_file_test.go`.
- [x] Inject a one-shot Truncate failure while Random Seek attempts to extend the file to the requested record's full extent.
- [x] Verify failed extension leaves file bytes and stream cursor unchanged, and preserves the last completed-record Loc.
- [x] Retry after provider recovery; verify file extension, requested record cursor, and unchanged last-completed-record Loc semantics.
- [x] Keep Random Seek and Get/Put provider-boundary tests consolidated; no new test file and no runtime implementation change.
- [ ] Execute focused Random Seek/Get/Put tests and full `go test ./...`; no pass is claimed until CI provides runner output.
- Test commits: `759effb916deb7fddb85d6b50482b3bf4cb682ee`, `afbda34fed6a0eb30b409766cf4ca214ea079134`.
- Protocol boundary: exercises the existing MS-VBAL §5.4.5.3 file-size extension path and Loc's last-completed-record semantics under provider failure.

## 2026-12-19 — Random Seek positioning failure after extension

- [x] Add `TestRandomSeekPositionFailureRetainsExtendedFileAndCanRetry` to the shared `internal/interpreter/get_put_file_test.go`.
- [x] Inject a one-shot failure at the final absolute seek after the target record extent has been extended successfully.
- [x] Verify the extension remains committed, the original stream cursor is restored, and Loc remains the last completed record.
- [x] Retry after provider recovery and verify the requested record position is reached without changing Loc.
- [x] Keep the regression in the existing Get/Put file; no runtime change or additional test file.
- [ ] Execute focused Random Seek/Get/Put tests and full `go test ./...`; CI runner output remains pending.
- Test commit: `faf6e01dc56069014df13c4619c54379c2a29f4a`.
- Protocol boundary: distinguishes successful file-size extension from the subsequent positioning operation; this is provider-failure resilience coverage, not a new language rule.

## 2026-12-19 — Binary Get explicit-position seek failure and retry

- [x] Add `TestBinaryGetPositionSeekFailurePreservesStateAndCanRetry` to the shared `internal/interpreter/get_put_file_test.go`.
- [x] Inject a one-shot failure when Binary Get seeks to an explicit 1-based byte position.
- [x] Verify the failed operation returns no data and preserves the original stream cursor, byte Loc, and prior EOF state.
- [x] Retry the same explicit-position Get after provider recovery; verify returned bytes, final cursor, Loc, and EOF.
- [x] Keep the regression with the existing Binary/Random Get/Put tests; no new test file and no runtime implementation change.
- [ ] Execute focused Binary Get tests and full `go test ./...`; CI runner output is pending.
- Test commit: `03e049acc14a15251024f4ae2fe236c545a53bcb`.
- Protocol boundary: covers provider positioning failure and retry around Binary Get's explicit byte-position semantics; this is robustness coverage, not a new language rule.

## 2026-12-19 — Binary Put explicit-position seek failure and retry

- [x] Add `TestBinaryPutPositionSeekFailurePreservesStateAndCanRetry` to `internal/interpreter/get_put_file_test.go`, alongside the Binary Get/Put provider-boundary cases.
- [x] Inject a one-shot failure at the explicit 1-based Binary Put target offset.
- [x] Verify failed positioning leaves file bytes unchanged, restores the prior cursor, and preserves Loc and EOF state.
- [x] Retry after provider recovery; verify overwritten bytes, final cursor, Loc, and EOF.
- [x] No runtime implementation change and no additional test file.
- [ ] Execute focused Binary Get/Put tests and full `go test ./...`; CI runner output remains pending.
- Test commit: `197ad142aaf545189ce1b11a0d6fc7b31274efa4`.
- Protocol boundary: provider resilience around Binary Put explicit byte-position semantics; this is robustness coverage rather than a new VBA language rule.


## 2026-12-19 — Binary/Random positioning failure recovery continuation

- [x] Review the latest `main` history through `db2c22b182cb4f4d995a0cf1fafa79d4dabb8643`.
- [x] Confirm Random Seek extension failure and post-extension positioning failure regressions are in the existing `internal/interpreter/get_put_file_test.go`.
- [x] Confirm Binary Get and Binary Put explicit-position seek failure/retry regressions are in that same existing module test file.
- [x] Preserve the consolidation rule: no new test file for these Binary/Random Get/Put/Seek cases.
- [x] Re-audit the current `context.go` integration: source-level Get/Put has a registered `VBAUDTStreamLayout` path for UDT scalar values, including codec-aware Binary/Random encode/decode; the earlier status note saying this bridge was not wired is stale and must not be used as the current implementation description. Dynamic UDT array paths still use fixed byte layouts and need a separate protocol audit.
- [ ] Execute focused Binary/Random Get/Put/Seek tests, full `go test ./...`, race, vet, formatting, and Windows native Automation with actionable runner output.
- [ ] Continue LP-05 by auditing Random record length/padding and error precedence at the source statement boundary; add only specification-backed cases to the existing file-I/O test files.
- [ ] Continue LP-03/LP-06 by comparing stream-layout UDT scalar and dynamic UDT array source paths against MS-VBAL tables, with exact consumed-byte and destination-atomicity assertions.
- CI: push run #25596 (run ID `50502005198`) for this HEAD is queued. Both Go 1.23 and Windows native Automation jobs are queued with no steps/logs yet. No test execution or pass is claimed.
- Current plan status: LP-01, LP-02, LP-03, LP-05, LP-06, and LP-08 remain in progress; LP-04 remains evidence-deferred; LP-07 remains CI-degraded/non-blocking. No 100% protocol-coverage claim is made.


## 2026-12-19 — Random stream-layout UDT record-length boundary

- [x] Add `TestRandomPutStreamLayoutUDTRejectsRecordOverflowWithoutMutation` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Exercise the declaration-identity-aware `VBAUDTStreamLayout` source-level Put path with an encoded UDT wider than the configured Random record length.
- [x] Assert VBA error 59 (Bad record length), unchanged existing file bytes, unchanged stream cursor, and unchanged Loc.
- [x] Keep this regression in the existing Get/Put module test file; no extra test file.
- [ ] Run focused Random UDT tests and full Go/Windows CI; no pass is claimed before executable runner results.
- Test commit: `28af4ae3f397e2b6c45d0bc52a750c1b23d824fd`.
- Protocol boundary: verifies Random record-length rejection for the stream-layout UDT serialization route; does not claim all UDT/Random clauses are covered.


## 2026-12-19 — Reject malformed provider read counts

- [x] Extend the existing `internal/interpreter/get_put_file_test.go` module test file with negative and oversized `Read` byte-count cases.
- [x] Verify `readFullVBAStream` rejects both counts before publishing consumed bytes or modifying the destination buffer.
- [x] Reuse the existing file-I/O test module; do not create another test file.
- [ ] Execute the focused Get/Put tests, full `go test ./...`, race, vet, formatting, and Windows native Automation with actionable runner output.
- [ ] Continue LP-05 provider-boundary audit for invalid seek results, partial writes, and file-state preservation, keeping host-provider contract separate from normative VBA semantics.
- Test commit: `444a8d4680233bbe5d26b94bb817219e19e69b48`.
- CI run #25599 (`50502733203`) is queued; no test execution or pass is claimed.
- Protocol boundary: this is defensive validation of the Go stream-provider contract, not an additional MS-VBAL language feature or evidence of complete file-I/O conformance.


## 2026-12-19 — Isolate untrusted provider reads before buffer commit

- [x] Harden `readFullVBAStream` to read into a reusable scratch buffer and copy only the validated byte count into caller storage.
- [x] Extend `invalidReadCountVBAStream` so it deliberately mutates the supplied read slice before returning an invalid negative or oversized count.
- [x] Assert invalid provider counts leave caller storage unchanged and report zero consumed bytes.
- [x] Reuse the existing `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Run focused Get/Put tests, full `go test ./...`, race, vet, formatting, and Windows native Automation; wait for actionable runner output.
- [ ] Audit provider Seek contract violations and partial Write behavior with equivalent state-preservation assertions.
- Implementation commits: `6fc3e394bcbd40b76a9c41cd43e250ec1924db49`, `24b33d6eb2bdc55b47a1381665fe872b60be2b61`.
- Test commit: `a4f2ae34651fef0c04f5d950e1637d0254e76f84`.
- CI run #25606 (`50502919618`) was queued for the test commit; subsequent implementation commits are newer than that run. No passing result is claimed.
- Protocol boundary: defensive host-provider isolation only; does not increase the claimed MS-VBAL language-feature coverage by itself.


## 2026-12-20 — Source-level Open mode/access conformance

- [x] Add source-level integration coverage for the MS-VBAL Open mode/access constraints: Input requires Read, Output requires Write, and Append permits Write or Read Write but rejects Read-only.
- [x] Assert invalid combinations fail before file-number registration and before the filesystem provider is called.
- [x] Keep the cases in the existing `internal/interpreter/builtin_file_io_test.go`; no new test file.
- [ ] Execute focused and full tests; GitHub Actions is queued and no pass is claimed.
- [ ] Extend the same source-level matrix to positive accepted combinations and validate exact VBA error mapping against the normative/runtime evidence.
- Test commit: `c7308e26f1f1337e893114e4781a574b8fcb65cc`.
- Normative basis: MS-VBAL 5.4.5.1 Open Statement, Static Semantics.


## 2026-12-20 — Open mode/access matrix audit

- [x] Confirm source-level acceptance for all ten explicit valid Open mode/access pairs, all five implicit access defaults, and omitted-mode Random/Read Write.
- [x] Confirm source-level rejection/error-54 coverage for invalid Input/Output/Append access combinations before provider/file-number side effects.
- [x] Confirm centralized operation/mode/access matrix coverage for Get, Put, Input, Line Input, Print, Write, Seek, Width, Lock, and Unlock, with Binary Input/Line Input integration.
- [ ] Obtain actionable focused/full Go and Windows CI execution; run #25778 is queued with no job steps/logs.
- [ ] Continue LP-05 with Open Lock default/capability/error precedence, then FileLen/LOF/EOF/Loc/FreeFile/Close.
- Status: static semantics covered at source/test level; runtime validation and complete LP-05/100% protocol coverage remain open.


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


## 2026-12-20 — Sequential-mode Seek extension matrix

- [x] Add source-level Seek #n, 4 coverage for Input/Read, Output/Write, and Append/Write in the existing internal/interpreter/builtin_file_io_test.go.
- [x] Assert all three modes reposition to the requested 1-based byte position (zero-based stream offset 3).
- [x] Assert read-only Input does not extend the existing file, while writable Output and Append extend to the requested byte extent.
- [x] Keep related Open/Seek file-I/O tests consolidated; no new test file.
- [ ] Execute focused file-I/O tests, full go test ./..., race, vet, gofmt, and Windows native Automation; no pass is claimed before runner execution.
- Protocol mapping: MS-VBAL §5.4.5.3 Seek statement; sequential mode/access behavior only. This does not close all Seek clauses or establish 100% language-protocol coverage.
- Test commit: 4af009c81665c7ce94f9887a607e42ad984f1361.

## 2026-12-20 — Open conflict matrix CI observation and next protocol work

- [x] Reconcile the latest `main` history: HEAD is `270c82543b9a2b49147cc09106f0609d30bc37a8`; the newest implementation test commit is `79d40cf449439ad86bfbb99501dc8f04d9dec225`.
- [x] Confirm the Open duplicate-file-number/path collision regression is present in the existing `internal/interpreter/builtin_file_io_test.go`; no additional test file was created.
- [x] Inspect GitHub Actions push run #25952 (run ID `50519524126`): Go 1.23 job `155881522320` and Windows native Automation job `155881522630` are both queued, with no steps/logs. This is infrastructure queueing, not a test pass or test failure.
- [ ] Once runners start, inspect both jobs' steps and logs; fix actionable compile, test, vet, formatting, and Windows Automation failures, then rerun.
- [ ] Continue LP-05 with clause-level FileLen/LOF/EOF/Loc state and error-precedence matrices, then Close/CloseAllFiles retry and lock-release statement integration.
- [ ] Continue LP-03/LP-06 with dynamic and multidimensional UDT array Binary/Random layouts, exact byte-consumption, record-boundary, and destination-atomicity checks.
- [ ] Continue LP-01 with a normative MS-VBAL clause-to-implementation-to-test matrix; report measured coverage only after every applicable clause is accounted for.
- Protocol status: Open coverage has expanded, but this is not complete §5.4.5.1 coverage and does not establish 100% language-protocol conformance. Existing consolidated test files remain the required home for same-module cases.
- Validation status: no new test execution is claimed; run #25952 is queued and must be rechecked.
- Overall plan: LP-01, LP-02, LP-03, LP-05, LP-06, and LP-08 remain in progress; LP-04 remains evidence-deferred; LP-07 remains CI-degraded/non-blocking. 100% protocol coverage remains the priority and is not yet achieved.

## 2026-12-20 — CI queue recheck and protocol validation gate

- [x] Recheck push workflow for plan commit `48135619582a6d8f39e3870af66801dbc739af96`: run #25953 (ID `50519654968`) exists.
- [x] Inspect both run #25953 jobs: Windows native Automation (Go 1.23), job `155881932411`, and Test (Go 1.23), job `155881932702`, remain queued with no steps/logs.
- [x] Re-audit the consolidated file-I/O test module: existing cases already cover FileLen pre-Open snapshot vs LOF live size, LOF Long overflow and host-error metadata, EOF mode-specific state, Loc units/boundaries, and Get/Put effects on EOF. Avoid duplicating these cases without a clause-level gap.
- [ ] Do not mark any LP item complete based solely on source/test presence. Require focused tests, full `go test ./...`, race, vet, formatting, Windows native Automation, and a normative clause-to-test mapping.
- [ ] When run #25953 leaves the queue, inspect job steps and logs, fix actionable failures, and rerun the complete validation matrix.
- [ ] Next file-I/O protocol gap review: compare MS-VBAL FileLen/LOF/EOF/Loc exact normative wording and error precedence against implementation, then address only uncovered behavior in `internal/interpreter/builtin_file_io_test.go`.
- [ ] Continue LP-03/LP-06 UDT dynamic-array and multidimensional serialization boundaries in `internal/interpreter/get_put_file_test.go`.
- Validation status: run #25953 has not executed; no test pass/failure is claimed.
- Overall status unchanged: LP-01, LP-02, LP-03, LP-05, LP-06, and LP-08 in progress; LP-04 evidence-deferred; LP-07 CI-degraded/non-blocking. 100% language-protocol coverage remains unachieved.

## 2026-12-20 — File-query clause audit and CI runner recheck

- [x] Recheck the workflow triggered by `56b369189c7bed75ed979e283b31d36ff0125728`: run #25954 (ID `50519760132`) exists.
- [x] Inspect run #25954 jobs: Go 1.23 test job `155882252757` and Windows native Automation job `155882253028` are both still queued with `steps: null`; no test result is available.
- [x] Inspect current `LOF`, `EOF`, and `Loc` implementations and their consolidated tests. Existing coverage already includes LOF Long overflow/provider errors; Output EOF; Binary/Random Get-driven EOF; sequential line-input EOF; mode-specific Loc units; and FileLen pre-Open size snapshots.
- [x] Identify the key behavioral split to preserve in future clause mapping: sequential EOF queries provider cursor and size; Binary/Random EOF reflects incomplete Get state; Output EOF is always True; Binary/Random Loc reports last completed byte/record position while sequential Loc uses 128-byte units.
- [ ] Verify each behavior against the exact normative MS-VBAL wording and record exact clause/table references before changing implementation; current source comments alone are not sufficient normative evidence.
- [ ] Review untested transitions around Input/Append EOF after line-input lookahead, end-of-line terminators, and provider errors; add only demonstrated missing cases to `internal/interpreter/builtin_file_io_test.go`.
- [ ] Continue Binary/Random dynamic UDT-array and multidimensional layout coverage in `internal/interpreter/get_put_file_test.go`, including byte layout and failure atomicity.
- [ ] Recheck run #25954 and earlier queued runs when runners become available; inspect logs and fix actionable failures. No pass/failure is claimed while jobs have no steps.
- Validation status: source/test audit only; no local test execution is available through the current repository workflow. CI is still queued.
- Overall plan unchanged: LP-01, LP-02, LP-03, LP-05, LP-06, LP-08 in progress; LP-04 evidence-deferred; LP-07 CI-degraded/non-blocking. 100% protocol coverage not yet achieved.

## 2026-12-20 — File-number Integer coercion conformance fix

- [x] Consult the normative MS-VBAL specification rather than relying on implementation comments: §5.4.5.1.1 states that a file-number expression is Let-coerced to declared type `Integer`; a value not Let-coercible to Integer raises error 52.
- [x] Cross-check the public function signatures in §6.1.2.5.1.3 (EOF), §6.1.2.5.1.4 (FileAttr), §6.1.2.5.1.8 (Loc), §6.1.2.5.1.9 (LOF), and §6.1.2.5.1.10 (Seek): each declares its FileNumber argument as Integer.
- [x] Fix `builtinFileNumberArgument` to coerce to `runtime.IntegerKind` rather than Long and wrap failed coercions as `ErrBadFileNumber` (VBA error 52).
- [x] Add one consolidated regression, `TestBuiltinFileNumberCoercionFailuresMapToBadFileNumber`, covering EOF, LOF, Loc, Seek, and FileAttr conversion failures in `internal/interpreter/builtin_file_io_test.go`; no new test file created.
- [ ] Run the focused interpreter tests and full validation matrix (all Go tests, race, vet, formatting, Windows native Automation) when CI runners execute; current Actions runs #25954 and #25955 remain queued with no steps/logs, so no pass is claimed.
- [ ] Extend the same normative argument-coercion audit to other file statements and built-ins, checking that each parameter's declared type and error precedence match its own MS-VBAL clause.
- Protocol mapping note: the file-number conversion rule is now linked to §5.4.5.1.1 and the five public function signatures above. This is a targeted conformance fix, not evidence of 100% file-I/O or language-protocol coverage.
- Overall status: LP-01, LP-02, LP-03, LP-05, LP-06, LP-08 remain in progress; LP-04 evidence-deferred; LP-07 CI-degraded/non-blocking. 100% protocol coverage remains unachieved.

- CI follow-up after the implementation/test commits: push run #25957 (ID `50520000199`) for the consolidated regression commit is also queued; Go 1.23 Test job `155883003265` and Windows native Automation job `155883003510` have no steps/logs yet. No validation result is inferred.

## 2026-12-20 — Open statement normative cross-check and CI recheck

- [x] Cross-check Open semantics against MS-VBAL §5.4.5.1: omitted mode defaults to Random; omitted access is mode-dependent; Output requires Write, Input requires Read, Append permits Write or Read Write; omitted lock defaults Shared.
- [x] Verify path-name requires String Let-coercion and Len requires Integer Let-coercion in 1..32767; Binary ignores the Len value; Random defaults to record length 128 when Len is omitted.
- [x] Map these rules against the consolidated tests: mode/access validation, default Random record length, sequential and Random Len coercion/range boundaries, Binary Len expression ignoring, and pre-provider failure atomicity already have focused coverage. Avoid duplicate tests.
- [ ] Continue source-level audit of Open statement evaluation order: path String coercion, file-number Integer coercion, Len evaluation, duplicate file-number precedence, and provider side effects must match the normative order; add a regression only for a proven mismatch.
- [ ] Extend the same clause-to-code audit to Close/Reset and Seek statement argument/error precedence, then to Lock/Unlock and Get/Put.
- [ ] CI run #25959 (ID `50520051375`) remains queued: Go 1.23 Test job `155883166691` and Windows native Automation job `155883166404` both have no steps/logs. Run #25957 is also still queued; no validation result is claimed.
- Validation status: normative source/test cross-check only; no local execution. The file-number Integer coercion implementation and regression are committed, but their CI result remains pending.
- Overall status unchanged: LP-01, LP-02, LP-03, LP-05, LP-06, LP-08 in progress; LP-04 evidence-deferred; LP-07 CI-degraded/non-blocking. 100% language protocol coverage remains unachieved.

## 2026-12-20 — File-number coercion audit extended to statements

- [x] Found a concrete protocol gap in the shared `evaluateFileNumber` path used by Open, Close, Seek, Lock/Unlock, Get/Put, Print/Write, Input, and related file statements: it used `runtime.CLng`, widening the MS-VBAL §5.4.5.1.1 Integer coercion boundary.
- [x] Changed statement file-number conversion to `runtime.Convert(..., runtime.IntegerKind)`; failed coercions and values outside the supported 1..511 range now wrap `ErrBadFileNumber` and map to VBA error 52.
- [x] Added `TestFileStatementNumberCoercionUsesIntegerAndMapsError52` to the existing consolidated `builtin_file_io_test.go`, covering Open, Close, Seek, Lock, and Unlock with 32768 (Long-valid but Integer-overflowing).
- [ ] Expand this regression to remaining file statements only where grammar/semantics expose distinct paths; verify that Get/Put/Print/Write/Input/Line Input share the corrected helper and preserve their own argument evaluation order.
- [ ] Run focused interpreter tests, full Go suite, race, vet, formatting, and Windows native Automation once runners execute. Push run #25962 (ID `50520361692`) for the regression commit is queued; no job steps/logs are available yet.
- [ ] Re-audit Open/Close/Reset/Seek error precedence after the shared coercion fix, then proceed to Lock/Unlock and Get/Put protocol clauses.
- Validation status: source-level patch and regression committed; CI pending, no test pass claimed.
- Protocol mapping: MS-VBAL §5.4.5.1.1 now applies consistently to the shared statement file-number helper and the built-in query helper. This is a targeted correction, not a claim of complete file-I/O or language protocol coverage.
- Overall status: LP-01, LP-02, LP-03, LP-05, LP-06, LP-08 in progress; LP-04 evidence-deferred; LP-07 CI-degraded/non-blocking. 100% language protocol coverage remains unachieved.

## 2026-12-20 — Shared file-number coercion coverage expanded

- [x] Extended the single `TestFileStatementNumberCoercionUsesIntegerAndMapsError52` table in `builtin_file_io_test.go` to cover Get, Put, Print, Write, Input, Line Input, and Width in addition to Open, Close, Seek, Lock, and Unlock.
- [x] All listed statements route their file-number expression through the corrected shared `evaluateFileNumber` helper; this regression uses 32768 to distinguish Integer coercion from the former Long coercion and asserts VBA error 52.
- [ ] CI validation remains outstanding. The previous push run #25962 (ID `50520361692`) remains queued with both Go 1.23 Test and Windows native Automation jobs reporting no steps/logs. The latest test-only commit has not yet exposed a workflow run through the commit workflow lookup; recheck the repository Actions queue before claiming validation.
- [ ] After CI starts, confirm all statement forms parse and fail at file-number coercion (before evaluating statement-specific operands or touching providers); fix any grammar or precedence regression exposed.
- Validation status: test source committed, execution not yet confirmed.

## 2026-12-20 — Put record-position evaluation order

- [x] Normative audit against MS-VBAL §5.4.5.11 confirms that the optional `record-number` is evaluated and Let-coerced to Long after the file-number/open-file check and before the mode-specific data write.
- [x] Fixed `executePutFile` so an explicit record/byte position is evaluated and Long-coerced before the data expression. For Random mode without an explicit record number, the current record position is captured before evaluating data, matching the implicit-current-position rule.
- [x] Added `TestPutEvaluatesRecordNumberBeforeDataExpression` to the existing `get_put_file_test.go`; an invalid record position must win over a later divide-by-zero data expression and must not write bytes.
- [ ] CI remains queued: run #25966 (code commit `883ac05`) and #25967 (test commit `00d88c4`) have no job steps/logs yet. Earlier runs #25964–#25965 also remain queued.
- [ ] Continue protocol audit for Get record-number ordering and file access/mode error precedence; then validate all changes once Actions runners become available.
- Validation status: code and focused regression committed; no test pass claimed.
- Protocol mapping: MS-VBAL §5.4.5.11 (Put Statement), especially runtime semantics for open-file validation, Long-coerced record number, then Binary/Random data transfer.

## 2026-12-20 — Get record-position handling unified

- [x] Audited Get against MS-VBAL §5.4.5.12: the optional record number is Long-coerced; when omitted, behavior is as if the current file-pointer position were supplied. The specification defines the file-open check and read behavior but does not explicitly prescribe an evaluation-order precedence between a position expression and target lookup.
- [x] Refactored `executeGetFile` to evaluate/coerce an explicit position once immediately after the open-file check, before target-value lookup, then reuse the converted position across Random, Binary UDT, Binary Variant-array, Variant, and scalar/array read paths. Random implicit position is captured once at the same stage.
- [x] Added `TestGetEvaluatesRecordNumberBeforeResolvingTarget` to existing `get_put_file_test.go` to pin the interpreter's deterministic precedence and prevent duplicate evaluation across mode branches.
- [ ] Confirm whether target-lookup precedence is constrained by additional normative language or compatibility evidence; do not describe this chosen ordering as an explicit MS-VBAL requirement absent such evidence.
- [ ] CI remains queued. Recheck runs #25966–#25968 and the new Get code/test runs; no test pass is claimed until jobs actually execute.
- Validation status: code and focused regression committed; CI execution pending.

## 2026-12-20 — Get target-expression conformance gap identified

- [x] Cross-checked the implementation's Get target gate against MS-VBAL §5.4.5.12 static semantics: the specification defines `variable = variable-expression`, requires the expression to be classified as a variable, and excludes Object, named class, and recursively incompatible UDT declarations.
- [x] Confirmed `executeGetFile` currently accepts only `*ast.IdentifierExpression` and returns `Get: only scalar identifier targets are supported` for other parsed variable expressions. This is narrower than the protocol grammar and blocks valid l-values such as supported UDT member and array-element variables.
- [ ] Add an expression-target l-value resolution/assignment path for Get, reusing the interpreter's existing assignment and l-value machinery rather than duplicating member/index semantics. Preserve destination atomicity: decode/read failure must not partially assign a target.
- [ ] Add focused Get tests for supported UDT member and array-element targets in the existing `get_put_file_test.go`; keep the file consolidated.
- [ ] Validate static exclusions (Object, named class, recursively incompatible UDT) before provider reads, and preserve existing identifier-target behavior.
- Validation status: audit only; no implementation change in this section. CI runs #25969–#25971 remain queued with no job steps/logs.
- Normative mapping: MS-VBAL §5.4.5.12, static semantics and runtime read/Let-coercion rules.

## 2026-12-20 — Get now resolves variable-expression l-values

- [x] Removed the scalar-identifier-only restriction in `executeGetFile`.
- [x] Resolve the Get destination through the interpreter's shared `resolveLValue` path after file-number/open-file/record-position processing; read the existing destination value from that storage cell for serialization sizing and decode decisions.
- [x] Commit the decoded value through the same resolved cell with Let assignment, preserving the destination abstraction for array elements, UDT fields, module members, and supported property-backed l-values without re-evaluating the target expression during assignment.
- [x] Added `TestBinaryGetIntoArrayElementVariableExpression` to `get_put_file_test.go`, asserting only the selected element changes.
- [ ] Add coverage for UDT member and nested UDT member Get targets, plus invalid/nonassignable expressions and statically prohibited target types.
- [ ] Confirm runtime tests and Windows CI after queued runners execute; runs #25972–#25974 remain queued with no logs/steps.
- Validation status: implementation and focused test committed; execution unconfirmed.
- Normative mapping: MS-VBAL §5.4.5.12 static semantics require a variable-expression classified as a variable, not only a simple identifier.


## 2026-12-20 — Get invalid indexed target failure atomicity

- [x] Add a source-level Binary Get regression targeting an out-of-range array element.
- [x] Assert target-resolution failure does not consume stream bytes, mutate the existing array element, or unregister the open file number.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Scope: Get variable-expression target resolution and failure-side-effect safety. This is a targeted interpreter semantic regression, not a claim of complete Get or language-protocol coverage.
- Test commit: `df20ec439dfca8aca120bb09b0b55f5ffe827c5b`.
- CI: push run is pending observation; latest previously observed run #50521270083 remained queued with both jobs not yet started.


## 2026-12-20 — Get nested UDT member target coverage

- [x] Add a source-level Binary Get case targeting a nested UDT member expression (`record.Payload.Value`).
- [x] Verify the selected leaf field receives the decoded value and a sibling field remains unchanged.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Get/file-I/O tests, full `go test ./...`, race, vet, gofmt, and Windows native Automation; no pass is claimed before execution.
- Protocol mapping: MS-VBAL §5.4.5.12 variable-expression target semantics; nested UDT member success path only. Static exclusions and broader UDT graph compatibility remain open.
- Test commit: `8a5602e8daa7dbf29aa6708eaeb52ab3bcf3cb68`.
- CI: preceding runs #50521419029 and #50521438739 remain queued; inspect this commit's push run when available.

## 2026-12-20 — Get non-variable target rejection

- [x] Add a source-level Binary Get regression using a non-assignable arithmetic expression as the destination.
- [x] Assert target validation fails before consuming stream bytes and leaves the open file association and payload unchanged.
- [x] Reuse `internal/interpreter/get_put_file_test.go`; no new test file.
- [ ] Execute focused Get/file-I/O tests and the full Go/Windows CI matrix; committed test source is not execution evidence.
- Scope: MS-VBAL §5.4.5.12 variable-expression destination classification. This covers the non-variable rejection boundary only; Object/class and recursively incompatible UDT static exclusions remain open.
- Test commit: `7cab19ca5e80227ff45ef3969825cbe4fddea9af`.
- CI status: inspect the push run for this commit; no pass is claimed until jobs execute.

## 2026-12-20 — Get Object destination exclusion

- [x] Audited `executeGetFile`: it resolves the target l-value and determines the destination's supported serialization/layout before invoking provider reads. Object values have no supported fixed file representation and are rejected by the existing value-size/codec boundary.
- [x] Added `TestBinaryGetRejectsObjectDestinationBeforeReading` to the consolidated `internal/interpreter/get_put_file_test.go`.
- [x] The regression verifies an Object destination fails before consuming Binary stream bytes, while the file association and original payload remain intact.
- [ ] Add/verify named-class destination coverage separately; a class instance is also an Object value, but declaration-level MS-VBAL static exclusion needs a distinct semantic audit.
- [ ] Continue recursive UDT compatibility audit and run focused/full CI; source commit alone is not execution evidence.
- Test commit: `e17d73d6c6f21a11cf6a9fbe318377958dda7ef3`.

## 2026-12-20 — Nested UDT declaration identity after Get

- [x] Strengthen the existing Binary Get/Put nested UDT source round-trip test to assert the decoded nested member retains the registered child declaration identity, not only its field values.
- [x] Reuse the existing consolidated `internal/interpreter/get_put_file_test.go` test; no new test file.
- [ ] Run focused and full test suites after CI runners become available.
- Protocol mapping: MS-VBAL §5.4.5.12 nested UDT variable-expression destination and declaration identity preservation; this is one regression point, not complete recursive UDT compatibility coverage.
- Test commit: `d4aeeaacbec6f0da420ad3a41e10927f24b848ea`.
- CI observation: all recent workflow runs #25982–#25988 remain queued with no job steps started; treat this as runner/queue blockage, not a test pass or code failure.

## 2026-12-20 — UDT array Get identity failure atomicity

- [x] Strengthened `TestGetRejectsUDTArrayDestinationFromDifferentDeclarationIdentity` with a non-empty Binary payload.
- [x] Asserted declaration-identity validation rejects the destination before reading bytes, preserves the open file association, leaves the stream cursor at zero, and does not modify the payload.
- [x] Reused `internal/interpreter/get_put_file_test.go`; no additional test file.
- [ ] Focused/full Go and Windows CI execution remains pending; queued workflows are not pass evidence.
- Protocol mapping: MS-VBAL §5.4.5.12 UDT array destination declaration compatibility plus failure-side-effect ordering. This covers the fixed UDT-array destination mismatch boundary; nested composite graph compatibility remains open.
- Test commit: `5edcf4e62baa096b2bc9a04fcc65a367f1670095`.

## 2026-12-20 — Nested declaration identity in dynamic UDT arrays

- [x] Strengthened `TestRandomGetPutDynamicUDTArrayWithNestedUDTFieldsFromSource` with an explicit child UDT declaration identity.
- [x] Asserted Random Get reconstructs each dynamic-array element's nested `Position` field with the registered child identity, in addition to checking the field payload and array bounds.
- [x] Reused the consolidated file-I/O test file.
- [ ] Focused/full tests remain unverified while Actions runners are queued.
- Protocol mapping: MS-VBAL §5.4.5.12 dynamic UDT array record decode and nested UDT declaration identity preservation. Other malformed descriptor and recursive compatibility cases remain separately tracked.
- Test commit: `00cbe28f289c9f9000e40941612ed28df2dc9f9e`.

## 2026-12-20 — Nested UDT identity mismatch rejects dynamic-array Put atomically

- [x] Added `TestPutRejectsDynamicUDTArrayWithNestedDeclarationIdentityMismatchAtomically` to the existing Get/Put test file.
- [x] The test supplies a valid outer dynamic UDT array declaration but a foreign declaration identity in a nested UDT field.
- [x] Verifies Put rejects the value before modifying existing file bytes, moving the file cursor, or closing the file.
- [x] Keeps all related file-I/O coverage consolidated in `internal/interpreter/get_put_file_test.go`.
- [ ] CI execution pending; do not treat this regression as verified until Actions runs.
- Protocol mapping: MS-VBAL §5.4.5.11 Put statement; recursive UDT member compatibility and failure side effects. Broader clause coverage remains in progress.
- Test commit: `32612d21e4eeb190a23aae1d9718f9bdaaf49b4c`.

## 2026-12-20 — Fixed nested UDT-array identity mismatch on Put

- [x] Added `TestPutRejectsFixedNestedUDTArrayIdentityMismatchAtomically` covering both Binary and Random modes.
- [x] The outer UDT declaration identity is valid while an element of its fixed nested UDT array carries a foreign declaration identity.
- [x] Verifies rejected Put preserves pre-existing file bytes, stream position, and open-file state.
- [x] Reuses the consolidated Get/Put test file.
- [ ] Test execution/CI result pending; no pass claimed.
- Protocol mapping: MS-VBAL §5.4.5.11 Put; recursive validation of fixed UDT array members and failure side effects in Binary/Random modes.
- Test commit: `de0deb8dcd90fcf61651da03afcfedae65efdabf`.

## 2026-12-20 — Three-level nested UDT Put identity validation

- [x] Added `TestPutRejectsThreeLevelNestedUDTIdentityMismatchAtomically` for Binary and Random file modes.
- [x] Exercises a valid root and middle declaration identity with a foreign identity at the third-level nested UDT.
- [x] Verifies rejection preserves original file bytes, initial stream position, and open-file association.
- [x] Keeps related coverage in `internal/interpreter/get_put_file_test.go`.
- [ ] CI/test execution pending; no pass claimed.
- Protocol mapping: MS-VBAL §5.4.5.11 Put; recursive UDT value compatibility and Binary/Random failure atomicity.
- Test commits: `5e0a7e4b8e7c5dbead601382789cff525bb659b2`, `fbd57499ff4018bbac8a22f00e52226c25ed2476`.

## 2026-12-20 — Three-level nested UDT Get failure atomicity

- [x] Added `TestBinaryAndRandomGetThreeLevelNestedUDTDecodeFailurePreservesDestination` for Binary and Random modes.
- [x] Corrupts a fixed-String payload at the third UDT nesting level while keeping the rest of the record structurally valid.
- [x] Verifies deep leaf fields, middle-level fields, and root fields remain unchanged after Get fails.
- [x] Verifies the source bytes remain unchanged, the complete payload position is consumed, and the file association remains open.
- [x] Reuses `internal/interpreter/get_put_file_test.go`.
- [ ] CI/test execution pending; no pass claimed.
- Protocol mapping: MS-VBAL §5.4.5.10 Get and §5.4.5.11 Put; recursive UDT decode error handling and destination atomicity.
- Test commit: `1ad8dbbdef6c85d80091acf679845f3a67c130b7`.

## 2026-12-20 — Mixed nested UDT and fixed-array identity validation

- [x] Added `TestPutRejectsMixedNestedAndFixedUDTArrayIdentityMismatchAtomically` for Binary and Random modes.
- [x] Exercises root UDT -> ordinary nested UDT -> fixed array of nested UDT elements, with a mismatched identity in a later array element.
- [x] Verifies rejection preserves original bytes, initial stream position, and open-file association.
- [x] Reuses the consolidated Get/Put test file.
- [ ] CI/test execution pending; no pass claimed.
- Protocol mapping: MS-VBAL §5.4.5.11 Put; recursive UDT identity validation across mixed nested-member and fixed-array paths.
- Test commit: `3a50ea0c62779f1f298c9055f0e516b810190641`.

## 2026-12-20 — Latest main CI observation (run #26017)

- [x] Confirm the latest observed main commit is `9d2943f2229491a909a9cb4f1c0f82d1f823431e` (`docs(plan): add CI runner queue follow-up gate`).
- [x] Trace its push workflow to run #26017, ID `50523045982`.
- [x] Inspect both jobs: `Test (Go 1.23)` (job `155892441129`) and `Windows native Automation (Go 1.23)` (job `155892441283`) remain `queued`; both have `steps=null`, no logs, and no conclusion.
- [x] Confirm the consolidated Get/Put test file remains `internal/interpreter/get_put_file_test.go`; no test-file proliferation.
- [ ] Keep the validation gate in force: do not add speculative runtime changes while the accumulated file-I/O interpreter regressions have not executed. As soon as a runner starts, inspect job steps/logs and repair concrete failures.
- [ ] After executable CI is available, run focused file-I/O tests, `go test ./...`, race, vet, formatting, Windows cross-compilation and native Automation; record exact run IDs and results.
- [ ] Resume the next explicit MS-VBAL §5.4.5.12 Get static-semantics gap: named-class destination exclusion and recursive UDT declaration compatibility, then continue the clause-by-clause protocol inventory. Keep related cases in `get_put_file_test.go`.
- Status: runner queue remains the immediate blocker. No test pass, protocol percentage, or 100% completion is claimed; overall language-protocol coverage is still unmeasured.

## 2026-12-20 — Continued validation-gate checkpoint

- [x] Re-read the current `main` plan and verify the prior Get/Put audit remains the next language-protocol work item.
- [x] Recheck run #26017 (ID `50523045982`): Linux Go 1.23 and Windows native Automation remain `queued`; both report zero executed steps and no conclusion.
- [x] Verify the relevant consolidated suites remain `internal/interpreter/get_put_file_test.go` and `internal/interpreter/builtin_file_io_test.go`.
- [x] Confirm the current implementation has an explicit UDT layout resolver that rejects Object/Variant fields and recursively resolves nested UDT declarations; do not conflate these UDT storage-layout checks with the separate MS-VBAL Get destination static-semantics rule.
- [ ] Before changing Get runtime behavior, locate the declaration/type-classification path used by semantic analysis and establish how named class instances are represented at compile time versus runtime Object values.
- [ ] Add named-class destination rejection and recursive UDT compatibility tests only after the normative/static type rule and existing resolver path are confirmed; keep tests in `get_put_file_test.go`.
- [ ] Await executable CI evidence for the already accumulated file-I/O changes; queued jobs are not passing tests. Then run focused tests, `go test ./...`, race, vet, formatting and Windows native Automation, fixing any concrete failures.
- Status: no runtime edit in this checkpoint because CI still has not executed and the class-vs-Object static classification path needs a targeted audit. Overall MS-VBAL clause coverage and the 100% goal remain open and unmeasured.

## 2026-12-20 — Named Class Get destination regression

- [x] Added `TestBinaryGetRejectsNamedClassDestinationBeforeReading` to the existing `internal/interpreter/get_put_file_test.go`.
- [x] Test registers a named class module, declares a variable with that class type, assigns a live instance, and attempts Binary Get into it.
- [x] Verifies the file association remains open, stream position remains unchanged, and source bytes remain unchanged after rejection.
- [x] Keeps the test in the consolidated Get/Put module suite; no new test file.
- [ ] Test execution and CI result pending. The most recently visible main runs (#26017 and the follow-up documentation runs) remain queued; the workflow for this new test commit has not yet appeared in the runs listing.
- [ ] Confirm whether the normative MS-VBAL Get target rule requires additional declaration-level rejection beyond the runtime Object-kind rejection; extend only with clause-backed tests for Object, named Class, Variant-contained Object, and UDT distinctions.
- Test commit: `d7242f939aff8b69be4f9228a959c588ac9caded`.
- Status: regression test authored, not yet executed. No pass or protocol coverage percentage is claimed.

## 2026-12-20 — MS-VBAL §5.4.5.12 Get static type gate

- [x] Added semantic diagnostics for simple identifier Get targets: the target must resolve to a variable/parameter symbol, and declared Object or named Class types are rejected.
- [x] Added recursive UDT inspection: nested UDT fields are followed by resolved declaration identity; Object/Class members anywhere in the nested declaration tree reject the Get target.
- [x] Added Get file-number, record-number, and target expressions to lexical statement reference collection so Option Explicit analysis sees Get operands.
- [x] Added consolidated semantic tests in `internal/semantic/project_test.go` for direct Object, named Class, direct/nested Object UDT, UDT containing named Class, valid scalar UDT, Variant, and non-variable constant target.
- [x] Runtime regression remains consolidated in `internal/interpreter/get_put_file_test.go`.
- [ ] Current static target classification deliberately covers simple identifier targets only. Extend member/index/qualified variable expressions through the expression binder before claiming complete §5.4.5.12 coverage.
- [ ] Execute focused semantic and Get/Put tests plus full CI; all latest Actions jobs remain queued with zero executed steps. No test pass is claimed.
- [ ] Confirm cross-project qualified UDT recursion and edge cases involving cyclic/invalid UDT declarations with clause-backed tests.
- Commits: `42eab13bb3132d4ee0224f68846be2e429337902` (analysis integration), `60ce93d4ae9bfa89cf22d9f0fdbd4c35ab269582` (Get reference collection), `54af21849141f7a9ccf9d082f0be322757905f8e` (diagnostic implementation), `61a4a482a5fad8b654ca07220ad1228e8a29039b` (semantic tests), `ee1f43f4ae34ba11a4b956802253769a887413a4` (public UDT test fixtures).
- Status: initial identifier-target static checks implemented; full grammar coverage and executable validation remain open. No protocol coverage percentage is claimed.

## 2026-12-20 — Get target member/index classification increment

- [x] Extended Get target static classification from simple identifiers to indexed array elements.
- [x] Added static UDT member-field resolution using the declaring UDT's module/type identity; nested UDT member targets now inherit their field's resolved declared type.
- [x] Added regression coverage for an indexed array of nested Object-containing UDT, a nested UDT member resolving to Object-containing UDT, and a valid scalar UDT field target. Tests remain in `internal/semantic/project_test.go`.
- [x] Removed unused helper metadata and formatted the new semantic diagnostic implementation.
- [ ] Class-instance member/property targets and late-bound/default-member expressions remain unresolved by this narrow classifier; integrate with a complete expression/lvalue binder before claiming all target grammar covered.
- [ ] Verify array rank/index semantics independently; this check classifies element type and does not replace existing array-index diagnostics.
- [ ] CI remains queued with zero steps; no focused/full test result is available. Verify all sequential commits once a runner starts.
- Commits: `8cb9c66c4ca793b528257edc1d6da03407a531de` (member/index classification), `f2b8976e7d3ba6298115ff973154fb05977df5fe` (UDT member tests), `7c437e1fdc33c262cc553937c809614c254911a7` (indexed UDT test), `1ba7fbc5e56cbef9dd37d4248eda68e07c08ed82` (diagnostic formatting), `bcd822ddaca0dc9147ca83196f8073f4addefa44` (expected diagnostic count).
- Status: static coverage expanded for UDT fields and array elements; full expression classification and executable validation remain open. Protocol coverage remains unmeasured.

## 2026-12-20 — Get class-member and local declaration resolution

- [x] Resolve statically declared Object/Class/UDT types from procedure-local variables and parameters when their symbols do not carry pre-bound `DeclaredType` metadata.
- [x] Extend Get target classification through class-instance receivers using `ResolveClassInstanceMember`; public class data members are classified by their declared type and current module visibility.
- [x] Add a consolidated semantic regression test covering a local Object variable and an Object-typed public class field reached through an instance member expression. Tests remain in `internal/semantic/project_test.go`.
- [x] Fix the recursive member-resolution call to propagate module/reference context; update the diagnostic comment to reflect the supported static cases.
- [ ] Property accessor lvalues, default members, With-relative targets, late-bound dispatch, and qualified module-member paths are not fully classified yet. Do not treat this increment as complete Get grammar coverage.
- [ ] Confirm all recent Go changes compile and pass after GitHub Actions runners start; current observed Actions jobs remain queued with zero steps.
- Commits: `038fb5e7dc239797d49a627b9c9a424d06e9f09f` (class/local target type resolution), `446381a559572a36fb91729ebb38d7d52914a69c` (class/local regression test), `085297de138580f76f2ea247428540a323b3a311` (recursive context propagation and comment correction).
- Status: static classification expanded to class data members and locally declared targets; executable validation and remaining expression forms are open. Protocol coverage remains unmeasured.

## 2026-12-20 — Get property accessors are not variable lvalues

- [x] Make the Get target classifier explicitly distinguish a public class data field from a Property Get procedure: data fields are checked by declared type; property procedures are diagnosed as non-variable targets (SEM030), not silently treated as variables or incorrectly reported by declared return type.
- [x] Add regression coverage in the existing `internal/semantic/project_test.go` module-level test; assert both forbidden Object field diagnostics and the separate non-variable Property Get diagnostic.
- [x] Clarify the classifier contract and the remaining unknown/dynamic-binding boundary in code comments.
- [ ] Extend the same lvalue classification to indexed class fields, imported/external object members, and qualified module members where the binder has enough declaration identity.
- [ ] Run focused and full Go tests when Actions runners are available; latest observed workflows are still queued with zero steps.
- Commits: `f21d061fea18997dc4687d8532f4090364890ba4` (Property Get regression), `5f1b993e01704fb93acd80716c8153fd4a5382da` (classifier contract clarification).
- Status: statically resolved Property Get members are now explicitly rejected as non-variable targets; dynamic/late-bound member resolution remains open. Protocol coverage remains unmeasured.

## 2026-12-20 — Bind leading-dot Get targets to the nearest With receiver

- [x] Track lexical `WithStatement` receivers while walking nested statement bodies for Get target diagnostics; nested With receivers are first bound against the enclosing receiver.
- [x] Resolve leading-dot member targets (including member/index/parenthesized receiver paths) against the nearest With receiver without mutating the source AST.
- [x] Add regression coverage to the existing consolidated semantic test: `With customer: Get .Payload` must receive the same Object forbidden-type diagnostic as `Get customer.Payload`.
- [ ] Extend With-relative binding to every expression consumer and nested/complex receiver shape; current increment is scoped to Get target classification.
- [ ] Validate focused and full Go tests once Actions runners start; no execution result is available yet.
- Commits: `cbe54d9c38694d1a0d8e2cacb94dae7197ae03a7` (With-relative target binding), `9a6ac0354df0b028a6e163c317c6fd28c185266a` (regression test).
- Status: direct leading-dot Get targets are statically resolved through lexical With context; full VBA protocol coverage remains unmeasured.

## 2026-12-20 — Complete recursive traversal for With-relative expression binding

- [x] Extend leading-dot substitution through composite expression nodes (member, index target and index arguments, parentheses, unary/binary expressions, call callee/arguments, and Case Test operands).
- [x] Preserve original AST nodes when no substitution is needed and copy changed paths/arguments rather than mutating the source tree.
- [x] Add consolidated semantic regression coverage for leading-dot references nested in call arguments, binary operands, and index arguments, including a non-mutation assertion.
- [ ] Verify compile and focused/full Go tests; Actions remain queued and no local Go execution evidence is available in this session.
- Commits: `80fe0bc651d81aaee05f95303763d825e1d4047a` (recursive expression traversal), `b034280565139afd32c0b5ee0db1be04526bde25` (regression test).
- Status: recursive expression substitution is implemented for the current AST expression variants; runtime validation remains blocked by queued CI. Protocol coverage remains unmeasured.
- Follow-up: formatted the recursive binder to standard Go layout in `ed69c48a87fd6938e7a4031f53feb2a4fe8c2ecc`; test execution is still pending CI.

## 2026-12-20 — Apply With-relative binding to lexical reference collection

- [x] Extend `ResolveStatements` to maintain a lexical With-receiver stack while traversing nested statement bodies.
- [x] Bind each nested With receiver against its enclosing receiver before entering the nested body.
- [x] Resolve leading-dot references in ordinary statement expressions through the same non-mutating expression binder used by Get target classification.
- [x] Add a regression to the existing `internal/semantic/project_test.go` covering outer With members, nested With receiver paths, nested members, and source-AST immutability.
- [ ] Audit other semantic consumers that walk expressions independently; this change covers lexical reference collection, not every semantic subsystem or runtime evaluation.
- [ ] Execute focused/full Go tests when Actions runners become available.
- Commits: `f062ed36a7c1bd3da6ec33fd8e0e904df6d08635` (With-aware lexical resolution), `82d536dca9317b89df327312f68eff8b4a36ee63` (regression test), `f814f4096079d5e72ead2e1bfc1f43ab73945a17` and `fb0939578fe23b07fab1c88bba761438d5ec18bc` and `c5641a64e53d7f00f489db714bdd86213d2ab25d` (test fixture corrections).
- Status: lexical reference collection now resolves With-relative member paths across nested statement bodies; CI validation remains blocked by queued runners. Protocol coverage remains unmeasured.


## 2026-12-20 — With-relative imported UDT array Get target coverage

- [x] Add a regression to the existing consolidated `internal/semantic/project_test.go` suite for a leading-dot Get target inside `With order.Lines(i, j)`, where `OrderRecord` and its nested `LineRecord` are imported through a project reference.
- [x] Assert the imported nested Object leaf is rejected while the sibling Long field remains valid; verify diagnostic spans remain attached to the original Get target.
- [x] Keep this case in the existing semantic module test file; no new test file.
- [ ] Run the focused semantic suite and full Go CI; this test-only commit has not yet been executed by a runner.
- [ ] Continue the Get static-lvalue audit with imported class data members and qualified module-member paths, then cover dynamic/default-member boundaries only where MS-VBAL provides a static classification rule.
- [ ] Track Actions run status for the new commit and fix any compile/test failures before marking this increment complete.
- Status: regression authored; execution pending. This closes one combined imported-reference + array-index + With-relative path in the test matrix, not the complete §5.4.5.12 grammar or overall VBA protocol coverage.
- Test commit: `a0f683052ab80e98bbd4d64e8284fbba7c1422bd`.


## 2026-12-20 — Qualified standard-module Get target regression

- [x] Add a consolidated semantic regression for explicitly qualified standard-module variables used as Binary Get targets (\`Storage.Payload\` and \`Storage.Count\`).
- [x] Assert the Object-typed public module variable receives SEM031 while the Long-typed sibling remains valid.
- [x] Keep the case in \`internal/semantic/project_test.go\`; no new test file.
- [ ] Execute focused and full tests; GitHub Actions runners have remained queued in the latest observed runs.
- [ ] Extend the audit to project-reference-qualified module variables and imported class data fields, preserving project/module identity and access visibility.
- Status: qualified local standard-module path has a regression test committed; runtime validation and complete Get target grammar coverage remain open. Overall VBA protocol coverage is still unmeasured.
- Test commit: \`2076bb0b85fb3a1b5d4a8d832525099281ec897b\`.


## 2026-12-20 — Project-reference-qualified module Get targets

- [x] Extend Get target classification for the explicit \`ReferenceAlias.ModuleName.MemberName\` AST path.
- [x] Resolve the member through the referenced project's export snapshot; do not treat the alias as a runtime receiver.
- [x] Reuse the imported symbol's declaration-bound type and reject non-variable exports.
- [x] Add a consolidated regression proving imported Public Object module variables are rejected while Public Long siblings remain valid.
- [x] Keep the regression in \`internal/semantic/project_test.go\`; no new test file.
- [ ] Run focused/full Go tests and inspect Windows/Ubuntu Actions results; latest observed runner queue has no execution result.
- [ ] Add access-control cases (Private/Option Private Module) and ambiguous/missing referenced member cases; confirm they remain unresolved rather than being misclassified.
- Status: implementation and regression committed; CI validation pending. This covers the explicit three-segment project-reference module path only; Get protocol coverage remains incomplete and unmeasured.
- Commits: \`8eeb5d9333d427d6db137f1b94c3c5b0c5f31c51\` (resolver), \`5e7c4d21e0f5df60775d59edcd677df7efc9e1e5\` (test).


## 2026-12-20 — Referenced module Get target visibility boundaries

- [x] Add table-driven semantic regressions for a Private standard-module variable and a Public variable inside an Option Private Module.
- [x] Assert inaccessible members do not produce Get-target variable/type diagnostics through \`ReferenceAlias.ModuleName.MemberName\`.
- [x] Keep both cases in the existing \`internal/semantic/project_test.go\` suite.
- [ ] Execute focused/full Go tests and verify both Windows and Ubuntu CI jobs; Actions are still queued in the latest observations.
- Status: visibility-boundary regressions committed. The export-view builder already excludes Private members and Option Private Module contents; these tests lock that behavior at the Get-target consumer boundary.
- Test commit: \`1c06eead01e2df2ab052cd342db0cf5a191d0aa3\`.


## 2026-12-20 — Unresolved referenced module Get target behavior

- [x] Add regression coverage for a missing member under an existing referenced standard module.
- [x] Add regression coverage for a missing module under a valid project-reference alias.
- [x] Assert unresolved qualified paths are not incorrectly diagnosed as forbidden Object targets or non-variable targets.
- [x] Keep the cases consolidated in \`internal/semantic/project_test.go\`.
- [ ] Execute focused/full Go tests and verify Windows/Ubuntu CI; recent Actions remain queued.
- Status: unresolved-path regressions committed. Ambiguous same-module declarations still need a fixture grounded in the language's declaration/overload rules; do not infer ambiguity from equal member names in different modules because module qualification disambiguates them.
- Test commit: \`3c2db28d05e0080214fd0cdaab5a061edc813d5b\`.


## 2026-12-20 — Referenced Class instance Get targets

- [x] Resolve Get-target member access on a Class instance using the referenced project's declaration identity and export snapshot.
- [x] Add table-driven coverage for Public Object, Public scalar, and Private Object class members.
- [x] Keep the regression cases in \`internal/semantic/project_test.go\`.
- [ ] Run focused/full Go tests and verify CI; Actions jobs remain queued in the latest observation.
- Status: implementation and regression committed. Public imported class members now resolve against their owning reference; inaccessible members remain unresolved. CI validation pending.
- Commits: \`0f255d3b8e2807128259973e278a5c3fd20d804f\` (implementation), \`ffbf5c583332d2b2dd9e00811505047a3f6b10d6\` (tests).


## 2026-12-20 — Referenced Class Friend visibility boundary

- [x] Extend the referenced Class Get-target table with a Friend Object member.
- [x] Assert Friend instance variables are not exposed as cross-project Get targets (Friend visibility is limited to the owning VBA project).
- [x] Reuse the existing \`TestAnalyzeProjectSemanticsChecksReferencedClassInstanceGetTargets\` in \`internal/semantic/project_test.go\`; no new test file.
- [ ] Run focused/full tests and verify Windows/Ubuntu CI. The Actions backlog remains queued; no pass/fail result is available yet.
- Status: regression added and committed; runtime validation pending.
- Test commit: \`29d9254b7d058eebd2850d51bbe6e8095da18961\`.


## 2026-12-20 — Referenced Class member types and UDT recursion

- [x] Resolve a referenced Class member's declared type using the owning referenced project's scopes when the importing project's scopes cannot resolve it.
- [x] Resolve nested UDT fields against the UDT's owning project scopes and reference resolver, preserving project identity across recursive Get-target checks.
- [x] Add consolidated table-driven tests for a referenced Class Public member typed as a same-project Public UDT containing Object versus a scalar.
- [x] Keep tests in \`internal/semantic/project_test.go\`.
- [ ] Run focused/full Go tests and verify Windows/Ubuntu CI. Actions remain queued; no test result is available.
- Status: implementation and regression tests committed; CI/runtime validation pending.
- Commits: \`d0f72ec7a169e026a72a8bfe8064ad03739ffdac\`, \`ec6898440dc47cd2cab5746540f308441281fe6c\`, \`46e6d85b6465212b741035e5e4cdc91047695833\`.

## 2026-12-20 — Same-project Class instance Get targets

- [x] Add a regression for a Public Object field, Public Long field, and Private Object field accessed through a same-project Class instance.
- [x] Assert only the accessible Object field receives SEM031; the scalar field remains valid and the Private field remains unresolved.
- [x] Keep the test in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Run focused and full Go tests and inspect Windows/Ubuntu Actions results; queued workflows are not validation.
- [ ] Continue the §5.4.5.12 default-member, indexed-property, and late-bound target audit without guessing dynamic types.
- Status: regression committed; runtime/CI validation pending. Overall MS-VBAL protocol coverage remains unmeasured and 100% remains the target.
- Test commit: `ee0ebc8cee91e335b48455eca7e4c407ebd3b480`.
- Addendum: `b320aada744559c4788c133a41a97c24b0f9cb24`.


## 2026-12-20 — Late-bound Get-target classification boundary

- [x] Add Object- and Variant-receiver member targets to the existing semantic Get-target matrix.
- [x] Assert that late-bound member types remain unresolved and do not receive speculative SEM030/SEM031 diagnostics.
- [x] Keep coverage in `internal/semantic/project_test.go`; no new test file and no production behavior change.
- [ ] Obtain focused and full Go/Windows CI execution evidence; queued jobs are not validation.
- [ ] Continue the MS-VBAL §5.4.5.12 audit for default-member/indexed-property and other unresolved receiver forms, using normative semantics before classifying them.
- Status: regression committed; execution pending. This closes only the Object/Variant late-bound receiver boundary, not the full clause or overall protocol coverage.


## 2026-12-20 — Indexed Property Get target boundary

- [x] Add a regression for an indexed Property Get/Let accessor used as a Binary Get target.
- [x] Assert that wrapping a Property Get member in an IndexExpression does not reclassify the accessor as variable storage (SEM030).
- [x] Keep the regression in the consolidated `internal/semantic/project_test.go`; no new test file and no production change.
- [ ] Verify focused and full Go tests plus Windows native Automation CI; queued workflow jobs are not execution evidence.
- [ ] Continue the remaining default-member and dynamic dispatch audit under MS-VBAL §5.4.5.12.
- Status: regression committed; runtime validation pending. This is one indexed accessor case, not completion of the clause or 100% protocol coverage.
- Test commit: `b4b3ff01fdb07b7bc8d8335812572467d5e37a28`.


## 2026-12-20 — Default-member metadata implementation design

- [x] Reconcile the latest main HEAD (034cf18d1283f563270a6b595b37223f20a66c17) with the current protocol plan and semantic implementation layout.
- [x] Confirm the AST stores module attributes as Module.Attributes, with member-qualified names such as Item.VB_UserMemId; class procedure declarations are indexed independently in ProjectScopes.
- [x] Confirm the parser produces explicit member/index/call AST nodes and does not synthesize implicit default-member access. Attribute indexing alone must not silently rewrite expressions or classify arbitrary Object/Variant receivers as statically bound.
- [x] Define the next implementation boundary: build a typed, class-module-scoped default-member metadata view from member-qualified VB_UserMemId = 0 attributes and the corresponding Property Get accessor. Keep raw attributes intact.
- [ ] Specify and test malformed numeric values, duplicate attributes, missing/non-Property-Get targets, duplicate Property Get declarations, and multiple default-member candidates. Invalid metadata must not select an arbitrary accessor.
- [ ] Add semantic metadata tests to the existing internal/semantic/project_test.go; keep parser preservation tests in the existing internal/parser/parser_test.go. Do not create per-case test files.
- [ ] Only after metadata validity is established, map the metadata to exact MS-VBAL/host binding behavior for concrete class receivers. Keep late-bound Object/Variant receivers unresolved unless a binding contract supplies their class.
- [ ] Reconcile the implementation with normative and reference-runtime evidence before enabling implicit member resolution or changing Get-target diagnostics.
- Validation gate: latest push Run #26184 (ID 50558949551) for this HEAD is queued. Runs #26183 through #26177 are also queued; no steps/logs/pass are available from this queue snapshot.
- Status: design boundary recorded; no semantic behavior change or protocol-coverage percentage is claimed. Overall 100% MS-VBAL coverage remains unmeasured and open.


## 2026-12-20 — Normative correction: default-member resolution contract

- [x] Cross-check the default-member plan against MS-VBAL 5.6.3 Member Resolution and 5.6.2.2 Evaluation to a simple data value.
- [x] Correct the earlier Property-Get-only implementation assumption: the normative member-resolution rule recognizes a public default Property Get OR a public default function. The metadata model must not reject a FunctionProcedure solely because it is not a Property Get.
- [x] Record the use-site constraint: simple-value evaluation invokes the default Property Get/function only when its parameter list is compatible with a zero-argument list; preserve the original argument queue for member resolution where the clause specifies it.
- [x] Keep procedure attributes (`Member.VB_UserMemId`) distinct from variable/constant attributes (`Member.VB_VarUserMemId`); do not conflate their AST target resolution or infer variable default-member behavior from procedure rules.
- [ ] Implement class-scoped candidate collection for `VB_UserMemId = 0`, accepting only a unique accessible public Property Get or Function as a runtime implicit-value candidate. Preserve non-candidate attributes unchanged.
- [ ] Diagnose duplicate/invalid attributes, missing or ambiguous target names, non-public candidates, and multiple default candidates without selecting the first declaration.
- [ ] Add focused cases to existing `internal/semantic/project_test.go`; keep parser preservation cases in `internal/parser/parser_test.go`.
- [ ] Add binding tests for zero-argument compatibility and parameterized default members; do not change late-bound Object/Variant behavior without a concrete class type.
- [ ] Run focused/full tests and inspect queued Windows native Automation and Go 1.23 CI jobs. No pass is claimed while runners remain queued.
- Evidence: Microsoft [MS-VBAL 5.6.3 Member Resolution](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/5ef0cb6d-7cb3-4806-8edf-926a530b4b89) and MS-VBAL 5.6.2.2 (Microsoft specification PDF, page 129).
- Status: normative contract corrected; implementation and overall 100% protocol coverage remain open/unmeasured.



## 2026-12-20 — Default-member metadata candidate inventory and implementation gate

- [x] Reconfirm the latest `main` baseline and inspect the existing semantic scope/index architecture before changing behavior.
- [x] Confirm module attributes are retained on `ast.Module.Attributes`, while procedure declarations are indexed independently in `ProjectScopes`; do not rewrite AST expressions during metadata discovery.
- [x] Preserve the normative candidate set: public default Property Get OR public default Function marked by `VB_UserMemId = 0`; keep `VB_VarUserMemId` separate.
- [ ] Implement a class-module-scoped metadata collector that resolves attribute target names to exactly one procedure declaration and rejects malformed, duplicate, missing, inaccessible, or ambiguous candidates without choosing declaration order.
- [ ] Verify the precise VBA attribute expression/value representation and module/member qualification rules against parser fixtures before numeric conversion or normalization.
- [ ] Add table-driven metadata tests to the existing `internal/semantic/project_test.go`; parser-preservation cases belong in the existing parser test module. Do not add per-case test files.
- [ ] Add zero-argument compatibility tests for simple-value evaluation separately from candidate discovery; parameterized defaults must not be invoked as zero-argument values.
- [ ] Only bind implicit member access for receivers whose concrete class identity is statically known. Object/Variant late-bound receivers remain unresolved absent a binding contract.
- [ ] Run focused semantic/parser tests, full Go tests, race/vet/format checks, and Windows native Automation CI when runners become actionable.
- Status: architecture and normative gate revalidated; no default-member runtime behavior change or coverage percentage is claimed. CI run #26179 and the latest #26186/#26185/#26184 family had queued jobs at the last recorded checkpoint; inspect the newest run before claiming validation.


## 2026-12-20 — Default-member metadata collector implementation

- [x] Add a typed `DefaultMember` view to `ProjectScopes`, keyed by normalized class-module name; preserve raw AST attributes unchanged.
- [x] Collect metadata only from class-like modules after procedure indexing. Recognize qualified `Member.VB_UserMemId` attributes with integer value zero.
- [x] Restrict eligible targets to exactly one Public Property Get or Public Function. Do not infer a default member from a private procedure, a missing target, or unrelated member IDs.
- [x] Reject malformed qualification/value, duplicate zero-ID attributes, missing/non-public/ineligible targets, multiple eligible procedures for one target, and multiple default members in one class; emit SEM050 and withhold invalid metadata.
- [x] Keep semantic regression coverage in `internal/semantic/project_test.go`; existing parser preservation coverage remains in `internal/parser/parser_test.go`. No new test file.
- [ ] Run focused semantic/parser tests and `go test ./...`; the GitHub Actions runner has not yet supplied executable job steps.
- [ ] Continue with the separate use-site semantics for implicit/default-member invocation, including indexed access and concrete receiver type binding. Object/Variant late binding remains unresolved unless a concrete class identity is available.
- Status: metadata collection and validation are implemented; semantic expression rewriting/resolution is not claimed complete. Overall MS-VBAL clause coverage remains unmeasured; the 100% target remains open.


### Follow-up correction — signed non-default member IDs

- [x] Preserve negative integer `VB_UserMemId` values as ordinary dispatch IDs rather than misclassifying them as malformed metadata. In particular, `_NewEnum` commonly uses `-4`; only numeric zero selects the default member.
- [x] Extend the existing semantic test file with a negative dispatch-ID regression.
- [ ] Re-run focused and full tests when a CI runner becomes available.

## 2026-12-20 — Default-member use-site normative matrix (MS-VBAL 5.6.2–5.6.3)

- [x] Re-read the current AST and resolver boundary: expressions preserve explicit CallExpression, MemberExpression, and IndexExpression nodes; ResolveExpression currently binds lexical identifiers and intentionally leaves object member names unresolved.
- [x] Verify MS-VBAL 5.6.2.1: an explicit argument-list queue on a statically typed class value can select its public default Property Get/function only when the signature accepts that argument list; Object/Variant receivers remain declared Variant at static evaluation, not rebound to an arbitrary project class.
- [x] Verify MS-VBAL 5.6.2.2: implicit simple-value conversion of a specific class requires a public default Property Get/function compatible with an empty argument list. This is distinct from explicit indexed/default invocation; a parameterized default member must not be treated as a zero-argument value.
- [x] Verify MS-VBAL 5.6.3: runtime member resolution first evaluates the target; an unnamed member can resolve to the public default Property Get/function while preserving the same argument-list queue. Named member resolution and unnamed default-member resolution are separate paths.
- [x] Record recursion as a separate conformance boundary: MS-VBAL 5.6.2.3 permits implementation-defined limits for recursive default-member chains; do not silently implement unbounded recursion.
- [ ] Add a semantic use-site classification layer that consumes ProjectScopes.DefaultMembers only when receiver type is a concrete class identity. Keep Object/Variant as late-bound/unbound; do not infer their class from the variable's runtime contents.
- [ ] Add table-driven tests in internal/semantic/project_test.go for: concrete class with zero-arg-compatible default; required-argument default (explicit index allowed, implicit simple-value conversion not allowed); Optional/defaulted and ParamArray zero-arg compatibility; named member versus unnamed default member; multi-step default-member recursion boundary; Object/Variant receivers remaining unresolved.
- [ ] Before implementation, inspect parser-produced AST shapes for omitted parentheses, x(i), x.Item(i), x = obj, and member-chain expressions. Do not synthesize an implicit call merely because metadata exists; preserve expression context and argument-list queue semantics.
- [ ] Keep runtime member-resolution/error behavior (Nothing -> 91, non-object target -> 424, unresolved class member -> 438, unresolved UDT member -> 461) distinct from static diagnostics; only add runtime behavior where the interpreter has the corresponding value/object dispatch contract.
- [ ] Run focused semantic/parser tests and full Go/Windows CI when runner steps become available; queued jobs are not validation.
- Normative references: MS-VBAL 5.6.2.1, 5.6.2.2, 5.6.2.3, and 5.6.3 (Microsoft Learn Open Specifications).
- Status: clause rules and implementation boundaries are now explicit; no use-site behavior is claimed implemented. Overall protocol coverage remains unmeasured; 100% remains the target.

## 2026-12-20 — Default-member parser boundary confirmed

- [x] Extended the existing `TestMemberCallChainAndIndex` in `internal/parser/parser_test.go` to assert the concrete AST shapes for `items(1)`, `customer.Item(index)`, and `customer.Item(index).Name`.
- [x] Confirmed parser design: parenthesized postfix syntax is intentionally represented as `CallExpression` even when it may be array/index access. The AST retains the callee and ordered argument list; member chains remain nested and are not flattened.
- [ ] Semantic implementation must therefore classify the target using resolved symbol/type information and preserve the argument queue; it must not convert every parenthesized identifier/member into a call or index based only on syntax.
- [ ] Continue P0 use-site analysis with concrete class identity, signature compatibility (required/Optional/ParamArray), and Object/Variant late-binding exclusions. Runtime dispatch remains a separate follow-up.
- Validation: parser regression is committed, but focused/full tests and CI remain pending actual runner execution.


## 2026-12-20 — Concrete receiver expression type resolution for default members

- [x] Resolve declared scalar receiver types for identifiers in module and procedure scope; reject arrays, untyped declarations, ambiguous names, and unsupported declaration kinds.
- [x] Resolve concrete receiver types for parenthesized expressions and `New ClassName` expressions belonging to the current project.
- [x] Add the expression-level default-member argument compatibility predicate without rewriting or mutating the source AST.
- [x] Keep unresolved member chains and function-call results unresolved until their own member/signature binding exists; do not infer runtime Object/Variant contents as static class identity.
- [x] Consolidate receiver-type and default-member argument regressions in `internal/semantic/project_test.go`; no new test file.
- [ ] Execute focused semantic tests, full `go test ./...`, race/vet/format checks, and Windows native Automation CI.
- [ ] Continue the use-site matrix for explicit member chains/indexed calls, omitted-parentheses/simple-value conversion, Optional/defaulted/ParamArray signatures, and bounded recursive default-member chains; preserve the original argument queue and expression context.
- [ ] Keep runtime dispatch/error mapping separate from static receiver classification until the interpreter's object dispatch contract is verified against MS-VBAL.
- Commits: `4cbcb52567ffebcce245b7ada670fbb21ab94fe4` (declared receiver type resolution), `3de4fcd3f203c470333d9fd80b08f5850ee36f5b` (identifier call-gate tests), `e34996f1b7ec3bf48502c29db36efc4c1973087e` (receiver expression resolution), `8de04e0491929880f0fd8aa088184c1747f676fa` (expression regression tests), `c9ce3570af880adc5c39b560b8ebfc93bd29093c` (plan tracking).
- CI checkpoint: Go workflow run #26253 (ID `50565091324`) has both `Test (Go 1.23)` and `Windows native Automation (Go 1.23)` queued; combined commit status is pending with no completed checks. Queued is not a pass.
- Status: static concrete-receiver classification is implemented at source/test level; executable validation is pending. Overall MS-VBAL protocol coverage remains unmeasured; the 100% target remains open.


## 2026-12-20 — Default-member call/index syntax classification

- [x] Add a semantic classifier for parser-preserved `CallExpression` and `IndexExpression` forms when their target is a statically concrete class receiver.
- [x] Preserve the original AST and argument order; index operands are represented as positional arguments only in the returned classification view.
- [x] Validate the concrete default-member signature before classifying; reject missing required arguments.
- [x] Keep named member calls (for example `customer.Item(i)`), unbound function calls, non-call expressions, and unresolved Object/Variant/member-chain receivers outside this unnamed-default-member path.
- [x] Add table-driven regressions to existing `internal/semantic/project_test.go`; no new test file.
- [ ] Run Go semantic/parser tests and full repository tests; inspect format/vet/race and Windows native Automation checks.
- [ ] Extend classification to omitted-parentheses/simple-value contexts only after expression-context and signature rules are explicit; this work does not rewrite assignments or expressions.
- [ ] Connect classification to the later interpreter/runtime dispatch layer with MS-VBAL error semantics; classification alone does not execute a member.
- Commits: `96ab31c17aedb38fd1fedf99a9dc58feaaf89ff7`, `86ccd2033ad5e286f6f539cc70dcef3bfe67de3b`, `b2e9673157911528f70a94dbbd84a68ffad64041`.
- CI: pending inspection for the latest main commit; earlier Go 1.23 and Windows native Automation jobs were queued, not passed.
- Status: source-level classification and regression cases committed; executable validation and overall MS-VBAL coverage measurement remain open.


## 2026-12-20 — Default-member invocation late-binding boundary tests

- [x] Extend the existing `internal/semantic/project_test.go` invocation matrix with declared Object and Variant receivers.
- [x] Verify a foreign-project `New` expression is not classified as a local project's default-member invocation.
- [x] Keep all semantic default-member tests consolidated in the existing project test file.
- [ ] Run focused and full Go tests plus vet/race/format checks; Windows native Automation remains required.
- [ ] Continue with implicit-value contexts only after the language's expression-context and object-value rules are mapped; do not treat this classifier as execution or as a general-purpose implicit conversion.
- Commits: `cb41dc1defb1554b51ffe0f7715c2d59a16bd5e0`.
- CI: workflow runs for commits `900e2abf` and earlier remained queued when last checked; inspect the newest run before treating this increment as validated.
- Status: additional negative cases committed; overall protocol coverage and executable validation remain open.


## 2026-12-20 — Implicit default-member simple-value classification

- [x] Add a distinct semantic API, `ResolveImplicitDefaultMemberValue`, for caller-designated simple-value use sites; it does not conflate implicit conversion with explicit Call/Index syntax.
- [x] Require a concrete class receiver from the current project and a default member accepting an empty argument list.
- [x] Reject a default member with required parameters; accept zero-parameter, Optional-parameter, and ParamArray signatures when the existing signature predicate accepts zero arguments.
- [x] Add table-driven cases to the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Wire this classifier only into AST expression contexts proven by parser/interpreter semantics to require a simple value; audit assignment, argument, comparison, and return contexts separately before use.
- [ ] Validate optional/default expressions and ParamArray signature legality against the full VBA parameter rules; this classifier is not a replacement for declaration diagnostics.
- [ ] Run `gofmt`, focused semantic tests, `go test ./...`, vet/race checks, and Windows native Automation CI when runners execute.
- Commits: `5fc4f82f1a30f2fb7d4949e627a0d31bb8f0adde` (classifier), `a75d0a1c18ab00437443b057bab385aa28e78696` (signature matrix tests).
- CI: inspect the latest workflow after plan commit; recent Go 1.23 and Windows jobs remained queued, not passed.
- Status: a use-site classification primitive is implemented, but no interpreter execution or universal implicit conversion is claimed. Overall MS-VBAL coverage remains unmeasured; 100% remains the target.


- Follow-up test-fixture correction: Optional uses a Variant parameter and ParamArray uses a ByVal Variant array parameter, avoiding invalid signature examples. Commit: `83e12357e93f97d7992038c34e9600990d88a638`.


## 2026-12-20 — Default-member signature-shape validation

- [x] Harden `DefaultMember.AcceptsArguments` to validate the procedure's overall parameter shape before mapping individual arguments.
- [x] Prevent malformed Optional/required ordering and malformed ParamArray declarations from being accepted by explicit or implicit default-member classification.
- [x] Add regression cases for valid omitted Optional, valid empty ParamArray, required-after-Optional, Optional ParamArray, and non-final ParamArray in the existing semantic project test file.
- [ ] Reconcile the shared signature predicate with the interpreter's `validateProcedureParameters` rules to avoid drift between static classification and runtime call binding.
- [ ] Execute focused and full Go tests; current Actions runner queue has not started, so no green CI claim is available.
- Commits: `9335ab0c5583e990e5165e8620f110950c5d0137` (validation), `525d7a4520c1c582c55f98bdffe63bc7be889821` (regressions).
- Status: static default-member signature checks now reject malformed signature shapes before argument matching; runtime validation parity and overall protocol coverage remain open.


## 2026-12-20 — Align Optional/ParamArray rules across semantic and runtime validation

- [x] Verified VBA's documented restriction: Optional and ParamArray cannot appear in the same procedure parameter list (Microsoft Learn: Function/Sub statement and "Can't have paramarrays with optional arguments").
- [x] Strengthened default-member signature validation to reject invalid passing modes, duplicate/empty parameter names, invalid Optional defaults, non-Variant/non-array ParamArray, ByRef ParamArray, non-final ParamArray, and Optional+ParamArray combinations.
- [x] Corrected the interpreter's shared `validateProcedureParameters` rule, which previously allowed Optional parameters before ParamArray despite the VBA restriction and the semantic declaration diagnostics.
- [x] Updated the existing interpreter argument-binding test and semantic project test; no additional test files.
- [ ] Run focused semantic/interpreter tests, `gofmt`, full `go test ./...`, vet/race, and Windows native Automation checks.
- [ ] Audit all other ParamArray consumers and parser normalization so declaration diagnostics, static default-member classification, and runtime invocation share one rule set.
- Commits: `ee2d1ae371538bcff630664a8bd50c4fd063b57a` (semantic validation), `5b07a0cf3fd011f67b5402b490c678bd404d0cd2` (runtime validation), `cc6cfd456249271f51e6c2263489b767c8e2f466` (runtime regression), `0ff2eb0761e7c4fd02335220379b208b416cffaf` (semantic regression).
- Status: one confirmed semantic/runtime conformance mismatch corrected at source level; executable validation still pending. Overall protocol coverage remains unmeasured.


- Follow-up parity audit against the repository's parameter-signature diagnostics and interpreter binder found two additional gaps: ParamArray's empty `()` suffix and ByVal representation were not consistently validated. Both semantic declaration diagnostics and runtime parameter validation now require an array with no explicit dimensions and the interpreter's normalized ByVal mode. The semantic default-member predicate applies the same shape rules. Tests were updated in existing module test files. Commits: `0b33fb2f426720f22af115aa576e74c1ba4c5386`, `c235513645b0fea774c6a7f1877207c41297e3fd`, `9b244d42ad479b9ffc1e4e9b3998ca18078c0975`, `bbe1be935845c5ad6a1d0f07770443c1d9545f14`, `1cdb1fa1493bb80fb8900b166ec14c1e614aab78`, `bd86456915e8102a8c48de79b9f3056d616e6afa`.


- Parser/AST parity confirmed: `parseParameterList` normalizes a ParamArray parameter to `ast.ByVal` and represents the required empty array suffix with `IsArray=true` and no dimensions. Semantic and runtime validators now enforce that normalized AST shape; consolidated regressions cover missing suffix, explicit dimensions, and incorrect passing mode. Commits: `0b33fb2f426720f22af115aa576e74c1ba4c5386`, `c235513645b0fea774c6a7f1877207c41297e3fd`, `9b244d42ad479b9ffc1e4e9b3998ca18078c0975`, `bbe1be935845c5ad6a1d0f07770443c1d9545f14`, `1cdb1fa1493bb80fb8900b166ec14c1e614aab78`, `bd86456915e8102a8c48de79b9f3056d616e6afa`.


## 2026-12-20 — Resolve concrete Property Get receivers for default-member calls

- [x] Extend `ResolveReceiverType` to follow a statically typed class receiver through one or more parameterless, Public Property Get declarations whose return types resolve to concrete classes in the same project.
- [x] Reject ambiguous/missing members, non-public members, non-Property-Get procedures, getters requiring arguments, Object/Variant/external return types, and cross-project identities.
- [x] Add a consolidated semantic regression proving `customer.Child(index)` resolves the Child class's default member without rewriting the AST.
- [ ] Add negative regression cases for private getters, indexed getters, ambiguous accessor groups, and non-class return types.
- [ ] Do not recursively invoke the returned class's default member implicitly yet: that requires context-sensitive value-conversion rules and a bounded cycle policy. The current feature only resolves explicit Property Get receiver chains.
- [ ] Run focused semantic tests and full CI; all recent Actions jobs are still queued.
- Commits: `739a696b283cfe5f1733fe3b5201f16c08a8a2c6` (implementation), `8c6a6ebd40dd11c4b44489739ecc1708e22f2b94` (tests).
- Status: explicit concrete Property Get receiver chains are now classifiable; recursive implicit conversion and runtime dispatch remain separate tasks.


- Receiver-chain negative matrix added in the existing semantic test file: private Property Get, indexed Property Get requiring an omitted argument, and intrinsic String return types must not be accepted as concrete class receivers. Commit: `e4fadf19c4fae82b1d6f0c923b2fd7f1c784bf8f`.


## 2026-12-20 — Preserve grouped Property Get/Let/Set receiver semantics

- [x] Correct receiver-chain lookup to select the unique Public Property Get from a same-named property accessor group instead of requiring exactly one symbol.
- [x] Continue rejecting ambiguous/missing getters, non-property procedures, non-public getters, getters with required arguments, and non-concrete return types.
- [x] Extend the existing receiver-chain regression fixture with a same-named Public Property Set, ensuring a writable object property remains resolvable for default-member calls.
- [ ] Add equivalent Property Let and negative ambiguous-accessor coverage where practical.
- [ ] Run focused semantic tests and the full CI suite; GitHub Actions jobs for the latest commits remain queued, so no pass is claimed.
- Commits: `019bc8218d58feb9671829e627695c150675d425` (fix), `219e1f9c9e1881bfdc7743c271378c89c6517392` (regression fixture).
- Status: property accessor groups no longer cause false-negative receiver resolution; recursive implicit conversion and runtime dispatch remain open.


## 2026-12-20 — Multi-level Property Get receiver-chain regression

- [x] Extend the consolidated default-member invocation fixture with a third concrete class (`Leaf`) and a `Child.Leaf` parameterless Public Property Get.
- [x] Add a nested `customer.Child.Leaf(index)` regression to verify recursive receiver-type resolution across multiple concrete Property Get links.
- [ ] Add negative multi-level cases where an intermediate getter is private, indexed, or returns Object/Variant; verify no later link can re-establish a concrete type.
- [ ] Run gofmt, focused semantic tests, full Go tests, vet/race and Windows native Automation once CI runners execute.
- Commit: `7aca172c4189e6cdfb397a3464265d7bbf8156b1`.
- Status: multi-level static receiver classification now has a regression test; implicit default-member conversion and interpreter execution remain unimplemented.


## 2026-12-20 — Multi-level receiver negative boundaries

- [x] Add negative regression cases for a private intermediate Property Get, an indexed Property Get, and Object/Variant return types in a nested receiver chain.
- [x] Keep all cases in the existing `internal/semantic/project_test.go` module test file.
- [ ] Validate whether the Object/Variant return fixtures are accepted by the declaration model as intended; adjust to parser-produced AST shapes if needed.
- [ ] Add Property Get + Property Let grouped-accessor regression and ambiguous getter defense.
- [ ] Run focused/full Go tests and Windows native Automation after queued CI workers become available.
- Commit: `6ca7eec467329f54f414c7a09a04d389cd7accf8`.
- CI: latest observed runs remain queued; no passing/failing result available.


## 2026-12-20 — Grouped Property Get/Let receiver regression

- [x] Extend the existing `Customer.Text` fixture with a same-name Public Property Let accepting String, alongside its Public Property Get.
- [x] Consolidate the receiver-classification assertion into one case: the grouped accessors are accepted as a group, but the scalar String getter is correctly not treated as a concrete class receiver.
- [x] Keep coverage in `internal/semantic/project_test.go`; no new test file.
- [ ] Add an explicit scope-level assertion that both accessor declarations survive symbol registration, and add duplicate-Getter rejection coverage at the semantic boundary if the scope layer permits constructing it.
- [ ] Verify the Object/Variant intermediate return fixtures against parser-produced ASTs and run focused/full tests.
- Commits: `a9f5cd1c` (fixture), `7876c67c` (test consolidation).
- CI: latest observed workflow runs remain queued; no test result is available.


## 2026-12-20 — Explicit default Function invocation

- [x] Add explicit CallExpression coverage for a Public Function marked VB_UserMemId = 0.
- [x] Add equivalent IndexExpression coverage, since the parser intentionally represents both call/index forms and semantic resolution must validate the declared default member.
- [x] Assert that a Function requiring one argument rejects a zero-argument explicit invocation.
- [x] Keep the regression in the existing internal/semantic/project_test.go; do not create a separate test file.
- [ ] Run focused semantic tests and full Go suite; check Linux and Windows Actions results.
- [ ] Continue auditing named arguments, omitted Optional arguments, ParamArray expansion, and nested implicit conversion boundaries against MS-VBAL §§5.6.2–5.6.3.
- Acceptance: explicit call and index syntax resolve to the exact Function declaration only when its signature accepts the supplied arguments; no implicit dispatch is inferred for Object/Variant receivers.
- Status: test committed; execution and CI validation pending. This is incremental clause evidence, not a claim of complete §5.6 coverage.


- [x] Extended the same explicit default Function invocation matrix with a named required argument (accepted) and an unknown named argument (rejected), reusing DefaultMember.AcceptsArguments signature validation.
- Commit: 66d6e7f7fccb29603a58bfd1911eb76844079051.
- [ ] Verify focused and full tests in CI; the GitHub Actions run for the earlier test commit is still queued and no execution result is available.


## 2026-12-20 — Default-member omitted argument validation

- [x] Correct `DefaultMember.AcceptsArguments` so `ast.MissingExpression` cannot satisfy a required parameter and is accepted only in a positional Optional slot.
- [x] Accept omitted named Optional arguments; reject omitted named required arguments and ParamArray placeholders; add six regressions in the existing `internal/semantic/project_test.go`.
- [ ] Verify parser-produced AST shape and focused/full Go tests; Linux and Windows CI are pending.
- Parser evidence: existing `internal/parser/parser_test.go` confirms named Optional omission placeholders are preserved. Plan detail: [default-member omitted arguments addendum](DEVELOPMENT_PLAN_ADDENDUM_2026-12-20_DEFAULT_MEMBER_OMITTED_ARGUMENTS.md).
- Commits: `0f678bf4b3b7715b2baf3af2e942cd6f273d606a` (implementation), `1558a63ad1adaad750981ae5f3518f23b8b8bfe2` (tests).
- Status: incremental §5.6 argument-compatibility correction; overall protocol coverage remains unmeasured and 100% remains open.


## 2026-12-20 — Default-member ParamArray boundary audit

- [x] Extend existing semantic table tests for required argument plus empty ParamArray, named ParamArray rejection, and omitted ParamArray placeholder rejection.
- [x] Keep all cases in `internal/semantic/project_test.go`; no new test file.
- [ ] Focused/full tests and CI remain pending.
- Details: [default-member argument addendum](DEVELOPMENT_PLAN_ADDENDUM_2026-12-20_DEFAULT_MEMBER_OMITTED_ARGUMENTS.md).
- Test commit: `7afebf310f054ed323b85d8cb6cba45b8721e97f`.


## 2026-12-20 — Default-member named/positional argument ordering

- [x] Extend the existing table-driven `DefaultMember.AcceptsArguments` semantic matrix with case-insensitive named-parameter matching.
- [x] Add regressions rejecting positional arguments after the first named argument, duplicate assignment through positional-plus-named forms, and duplicate named assignments (including case-only name differences).
- [x] Keep all cases in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Run focused semantic tests and `go test ./...`; inspect Linux and Windows Actions and repair any actionable failures.
- [ ] Continue parity audit against `planArgumentPositions` for omitted placeholders, ParamArray, and named argument rules; do not count test additions as complete MS-VBAL §5.6 coverage.
- Test commit: `294dc0cfa4a5ef8780088e3a994131a7f3b283af`.
- Status: ordering/duplicate regression coverage committed; executable validation pending. Overall protocol coverage remains unmeasured; 100% remains the target.


## 2026-12-20 — Optional default-member argument combinations

- [x] Extend the existing default-member argument table with an omitted positional Optional followed by a named Optional argument.
- [x] Verify named Optional arguments can be supplied out of declaration order (case-insensitively).
- [x] Verify unknown named parameters are rejected.
- [x] Keep all regressions in `internal/semantic/project_test.go`; no new test file.
- [ ] Run focused semantic tests and full Go suite; inspect Actions on the new HEAD.
- [ ] Continue parser-to-semantic integration checks for omission placeholders and maintain strict parity with the shared procedure argument planner.
- Test commit: `af7d3d35a366aa30ad98c0c48ec6632b23841ac2`.
- Status: regression cases committed; execution pending. No overall language protocol coverage percentage is claimed.


## 2026-12-20 — ParamArray fixed-argument bridge audit

- [x] Audit the shared planner, source execution, required-argument preflight, and Host staging for the `-1` supplied-element / `-2` omitted-element sentinel contract.
- [x] Add a consolidated interpreter regression for omitted ParamArray elements after a required fixed argument across source, Project, and Host invocation bridges.
- [ ] Execute focused and full Go tests; inspect Linux and Windows Actions jobs/logs after runner allocation.
- [ ] Continue default-member argument planner parity audit against MS-VBAL §§5.6.2–5.6.3.
- Details: [ParamArray fixed-argument bridge audit](DEVELOPMENT_PLAN_ADDENDUM_2026-12-20_PARAMARRAY_FIXED_ARGUMENT_BRIDGES.md).
- Test commit: `c943afecfbed4b5efee97b50014460b8408dac7a`.
- Status: source-level audit and regression committed; CI run #26403 is queued, so executable validation remains pending. Overall MS-VBAL coverage remains unmeasured; 100% remains the target.
