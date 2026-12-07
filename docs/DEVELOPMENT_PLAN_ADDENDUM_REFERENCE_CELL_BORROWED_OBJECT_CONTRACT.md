# Development plan addendum — ordinary reference-cell ownership contract

## P10-RC-09: Make borrowed-object semantics explicit

**Status:** contract documentation and regression committed; execution pending.

### Acceptance criteria

- [x] Ordinary reference cells are explicitly documented as non-owning.
- [x] Structural copies are distinguished from independently owned COM references.
- [x] Nested SAFEARRAY regression preserves borrowed object identity without releasing it.
- [ ] Focused and full Go tests pass.
- [ ] Race detector and vet pass.
- [ ] Windows native Automation tests pass.

Implementation: `internal/runtime/automation_reference.go`.
Regression: `internal/runtime/automation_reference_test.go`.
