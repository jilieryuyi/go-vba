# Development plan addendum — callback-enqueued Environment cleanup

Date: 2026-12-09

- [x] Provide a cleanup-only registration path for indexed l-value snapshots transferred by Release callbacks during Environment.Close.
- [x] Keep ordinary execution registration guarded by the Environment dispatch lease and closing state.
- [x] Make Environment.Close report fresh l-value/clone work left in its live queues.
- [x] Test detached-batch preservation and second-Close retry at Environment level.
- [x] Test EvaluationContext retains its root Environment until callback-enqueued cleanup is discharged.
- [ ] Audit clone rollback and variable cleanup callbacks for equivalent transfer paths and queue accounting.
- [ ] Add module/static context-level callback-enqueue coverage.
- [ ] Run focused interpreter tests, full `go test ./...`, `go vet ./...`, and race validation with accessible logs.

Acceptance: callback-transferred cleanup work must never be overwritten, silently ignored, or cause an owning Environment and its parent scopes to be detached before the work completes.
