# Development status addendum — cleanup dependency reference model

Date: 2026-12-11

## Change

Added `internal/interpreter/cleanup_dependency_model_test.go`.

The deterministic property-style regression applies a repeatable sequence of dependency insertions to both `CleanupDependencyRegistry` and a small independent adjacency-list model. It checks:
- self-cycle and transitive-cycle rejection;
- acceptance and idempotency of duplicate edges;
- registry invariants after every attempted mutation;
- `CanComplete` against the model's reverse-dependent set;
- complete draining of every accepted acyclic graph in dependency order.

The test uses a local fixed-seed generator and has no third-party dependencies.

## Validation

The test and this record were committed to `main`. No local Go test execution is claimed in this workflow. CI must run the focused regression, full suite, and race suite before this change is considered verified.

Suggested commands:

```sh
gofmt -w internal/interpreter/cleanup_dependency_model_test.go
go test ./internal/interpreter -run '^TestCleanupDependencyMutationsAgainstReferenceGraph$' -count=1
go test ./...
go test -race ./...
go vet ./...
```

## Follow-up

Extend the reference model to cover token ownership transfers and concurrent completion-versus-edge-registration races, then continue the cleanup callback ownership audit.
