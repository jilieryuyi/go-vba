# Development plan addendum — Module/Static and clone rollback reentrancy

Date: 2026-12-09

- [x] Verify Environment-level clone rollback callback registration preserves queue ordering.
- [x] Verify EvaluationContext retains its root Environment when a clone rollback callback registers a new pending handle.
- [x] Verify Module variable cleanup callback reentrancy defers project-root teardown.
- [x] Verify Static variable cleanup callback reentrancy retains Static and parent registries until retry.
- [ ] Audit shared Environment aliases across module Static registries and reset/Close ordering.
- [ ] Audit class termination callbacks that enqueue cleanup while Module/Static teardown is in progress.
- [ ] Run focused interpreter tests, full `go test ./...`, `go vet ./...`, and race validation with accessible logs.

Acceptance: a callback-created cleanup obligation must remain owned by its original scope; no dependent Module, Static, or project Environment may be detached until the obligation is discharged.
