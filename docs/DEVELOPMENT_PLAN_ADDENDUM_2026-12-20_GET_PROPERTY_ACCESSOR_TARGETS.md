# Development plan addendum — Property accessor Get targets (2026-12-20)

- [x] Add a class-instance Get target regression for a Property Get/Let group.
- [x] Add a separate Property Set target regression.
- [x] Assert both are rejected as non-variable Get targets (SEM030).
- [x] Extend the target matrix to indexed Property Get/Let accessors; indexing an accessor must not turn it into a variable storage location.
- [x] Assert an indexed Object-returning Property Get produces SEM030 only, never the forbidden-variable-type diagnostic SEM031.
- [x] Keep all semantic regressions in the existing `internal/semantic/project_test.go`.
- [x] Add a semantic regression for call-shaped implicit default Property Get targets (`obj(args)`): reject the property invocation as a non-variable Get target (SEM030), without misreporting the property's Object result as SEM031.
- [x] Preserve known non-variable classification through member access on a default Property Get result; add nested-chain regression in `internal/semantic/project_test.go` (implementation `dc6ab131480bcc0605972526af98418b0195b0df`, test `7d9f5c63165d6acd05f9d50b53ce9fdf4bd880a2`).
- [ ] Verify nested-chain regression in CI and extend array-vs-call parse distinctions. Explicit member-call target regression added to `internal/semantic/project_test.go` (commit `a0df5b2d12f409a140cdbdb0dd9c07c276cc40fb`); pending CI execution.
- [ ] Audit late-bound Object/Variant and ambiguous receiver cases; preserve unresolved status when static declaration binding cannot prove the target kind.
- [ ] Validate AST fixture shape with focused tests, full `go test ./...`, and Linux/Windows CI. No pass is claimed while Actions jobs remain queued.

Status: explicit indexed-property accessors and statically bound implicit default Property Get calls are covered by regressions on `main`; nested/default-member chains and remaining receiver-boundary cases remain open. Overall language-protocol coverage remains unmeasured; 100% remains the target.

Implementation commit: `820af93a4ddc3d8fe439e1dc395dfb9cb41f5ea8`; regression test commit: `4a42f3c25830e5555859d4b7c03d0a6f6d523f27`; plan commit: `734e08af967881120fdadefbe5c22d82ea230983`.


## CI follow-up (2026-12-20)

- [ ] Run #26300 for HEAD `734e08af967881120fdadefbe5c22d82ea230983`: queued; Test (Go 1.23) and Windows native Automation (Go 1.23) have not started.
- [ ] Earlier runs #26289–#26299 are also queued; inspect runner/concurrency backlog before interpreting the absence of results as a code failure.
- Do not mark implementation or regression tests verified until focused semantic tests and the full Go suite execute successfully on CI.


- [ ] Recheck latest Actions run after explicit member-call regression commit; runner queue remains a release gate.


## Validation note

- Latest HEAD `d3356e6852d28a3c61ddcec2fd3d88a56030dd1f` has Actions run #26303 queued (Go 1.23 and Windows native Automation jobs have not started).
- Local checkout/test execution was unavailable in this environment because the GitHub host could not be resolved; no local test pass is claimed.
- Explicit Property Get call target regression is committed, but remains unverified until CI runs.


## Nested default-member chain follow-up

- The Get-target resolver now carries a known non-variable classification through member selection on a call/property result. This closes the previous "known receiver but non-variable" gap for expressions shaped like `customer(1).Name`.
- Regression expects SEM030 exactly once and SEM031 zero times for a nested member selected from an implicit default Property Get result.
- Validation remains pending: Actions queue has not started the recent runs; do not count the regression as verified.


## Parenthesized array access vs procedure invocation (2026-12-20)

- [x] Preserve the parser's syntax-neutral `CallExpression` representation for VBA postfix parentheses; do not prematurely rewrite syntax into array indexing.
- [x] In Binary Get target resolution, recognize a declared array variable/parameter callee as an element lvalue and retain its element type.
- [x] Add a consolidated semantic regression proving `items(1)` is accepted as an array element target while `MakeValue(1)` remains a non-variable function-call target.
- [ ] Extend the same distinction to member-qualified array fields and array parameters, and validate the focused/full test suites on Linux and Windows.
- Implementation: `ee2c45d2390c8cb4a051226e519250b861544998`; regression: `eb572d0a796ca306796d41afa0052f2190a947b0`.
- Validation: pending GitHub Actions; no pass claimed.


## UDT array-field postfix access (2026-12-20)

- [x] Recognize a member expression backed by a UDT array field as an array element lvalue when followed by postfix parentheses.
- [x] Preserve the resolved element type from the UDT field descriptor.
- [x] Add a regression in the existing semantic project test file for `record.items(1)` as a Binary Get target.
- [ ] Extend coverage to class-instance array members, imported UDT/class declarations, nested UDT field chains, and array parameters; verify all CI jobs.
- Implementation: `01a01256c70e0dd09c84dedfbc78d207aca45b4a`; regression: `fd110f80595842c6d88de3fcd77a4d700d89c893`.
- Validation: pending GitHub Actions; queued runs are not treated as passing.

- Follow-up hardening: class-instance array member lookup now distinguishes local-project and referenced-project class identities and safely handles unresolved member symbols. Commits: `82787cf03da0dc3f3cc0258a7330939cfeb763c9`, `b6020299a1c36f5cb5613fa8a9f0b999522187ec`.


## Class and nested UDT array target regressions (2026-12-20)

- [x] Add a consolidated semantic regression for a public class array member used as `customer.items(1)` in Binary Get.
- [x] Add a nested UDT field regression for `order.customer.items(1)`.
- [x] Keep both cases in the existing `internal/semantic/project_test.go`; no new test file.
- [ ] Add an end-to-end referenced-project class-array fixture (including public visibility and receiver identity), then verify CI and full test matrix.
- Regression commit: `a16a83e3d4fc94dc295035c7b519e450a14697e0`.
- Validation: GitHub Actions remains queued; no test pass claimed.


## Referenced-project class array member regression (2026-12-20)

- [x] Add an end-to-end semantic regression with an explicitly exposed referenced Class module.
- [x] Declare the array member Public and access it through a qualified project type: `customer.items(1)`.
- [x] Assert Get-target diagnostics are absent and the resolved Class type retains the referenced project's identity.
- [x] Keep coverage in the consolidated `internal/semantic/project_test.go`.
- [ ] Extend to reference chains / multiple aliases and verify Windows + Linux CI.
- Regression commit: `f9afa5eb509a18f431f9a0e946f8e8331c2a8550`.
- Validation: GitHub Actions runs are still queued; execution results are unavailable, so this test is not yet marked CI-verified.


## Multi-hop references and array parameters (2026-12-20)

- [x] Add an integrated semantic test for a class array member reached through a two-hop project reference path (`IntermediateAlias.TerminalAlias`).
- [x] Assert the resolved class type retains the terminal project's identity and Binary Get accepts its array element.
- [x] Add a ByRef dynamic array parameter regression for `values(1)` as a Binary Get target.
- [x] Keep all tests in `internal/semantic/project_test.go`.
- [ ] Validate focused and full Go tests plus Windows Automation CI when runners become available.
- Regression commits: `2e9c9c470d50c543ceeaefb4e9b941fac3e1730f`, `e96769d263914c1d670eb602cd1cd3ab024f93de`.
- CI: workflow runs remain queued; test execution is not verified.
