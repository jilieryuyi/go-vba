# Development plan addendum — Property accessor Get targets (2026-12-20)

- [x] Add a class-instance Get target regression for a Property Get/Let group.
- [x] Add a separate Property Set target regression.
- [x] Assert both are rejected as non-variable Get targets (SEM030).
- [x] Extend the target matrix to indexed Property Get/Let accessors; indexing an accessor must not turn it into a variable storage location.
- [x] Assert an indexed Object-returning Property Get produces SEM030 only, never the forbidden-variable-type diagnostic SEM031.
- [x] Keep all semantic regressions in the existing `internal/semantic/project_test.go`.
- [x] Add a semantic regression for call-shaped implicit default Property Get targets (`obj(args)`): reject the property invocation as a non-variable Get target (SEM030), without misreporting the property's Object result as SEM031.
- [ ] Extend the matrix to nested default-member chains, explicit member calls, and array-vs-call parse distinctions.
- [ ] Audit late-bound Object/Variant and ambiguous receiver cases; preserve unresolved status when static declaration binding cannot prove the target kind.
- [ ] Validate AST fixture shape with focused tests, full `go test ./...`, and Linux/Windows CI. No pass is claimed while Actions jobs remain queued.

Status: explicit indexed-property accessors and statically bound implicit default Property Get calls are covered by regressions on `main`; nested/default-member chains and remaining receiver-boundary cases remain open. Overall language-protocol coverage remains unmeasured; 100% remains the target.

Test commit: `7876c67cc933134256005d03e825244d6f0833dc` (grouped Property Get/Let accessor test consolidation); latest plan commit: `cc8833a6e0ba3cf4f46576ee6822d9dbf4b677b3`.
