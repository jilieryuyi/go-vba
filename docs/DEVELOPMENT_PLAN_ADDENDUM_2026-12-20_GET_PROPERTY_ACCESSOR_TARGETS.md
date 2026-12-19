# Development plan addendum — Property accessor Get targets (2026-12-20)

- [x] Add a class-instance Get target regression for a Property Get/Let group.
- [x] Add a separate Property Set target regression.
- [x] Assert both are rejected as non-variable Get targets (SEM030).
- [x] Keep all semantic regressions in `internal/semantic/project_test.go`.
- [ ] Validate AST fixture shape with focused tests/CI; no pass is claimed yet.
- [ ] Extend the target matrix to default members, indexed properties, and late-bound receivers.

Test commit: `bc29123d3dee71fa284a0f1ac1692d520ee2a08b`.
