# Development plan addendum — callback-enqueued variable cleanup

Date: 2026-12-09

- [x] Detect variable-owned pending clone and object cleanup queues after detached retry batches.
- [x] Propagate fresh variable cleanup obligations as `ErrEnvironmentCleanupPending` from Environment.Close.
- [x] Verify EvaluationContext retains the owner Environment and root while a variable Release callback enqueues another cleanup entry.
- [ ] Audit Environment-level clone transaction rollback callbacks for fresh pending handles.
- [ ] Add Module and Static scope variants of the variable callback-enqueue regression.
- [ ] Run focused interpreter tests, full `go test ./...`, `go vet ./...`, and race validation with usable logs.

Acceptance: any cleanup work appended by a Host Release callback remains attached to its owning variable and Environment and is retried before parent scopes are released.
