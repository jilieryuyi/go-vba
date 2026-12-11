# Static cleanup diagnostic ordering regression — 2026-12-11

## Change

Added `internal/interpreter/module_static_distinct_failure_order_test.go` with
`TestResetAllModuleStaticLocalsAggregatesDistinctFailuresInStableOrder`.

The regression creates two independently failing Static Environments. Each is
registered under multiple aliases, and the module registry is intentionally
populated in reverse order. The test requires:

- one diagnostic for each distinct Environment cleanup failure;
- no duplicate diagnostic for aliases of the same Environment;
- deterministic module ordering in the aggregated error;
- every failed alias remains available for retry;
- a second reset closes both Environments and removes all aliases.

This complements the existing shared-single-failure regression, which proves
that one shared Environment contributes only one diagnostic even when it is
referenced by multiple modules and the context-level Static registry.

## Commit

- `3d753375856285f1aad88faecdc68186fe22bb9e`

## Validation

The test was authored and committed, but has not been executed in this pass.
The latest observed Actions runs on 2026-12-11 report both Go and Windows
Automation jobs as failed with `steps=null`; those results do not establish a
compile or test failure. A push-triggered workflow run for this commit was not
yet visible when checked.

Run before marking this regression complete:

```sh
gofmt -w internal/interpreter/module_static_distinct_failure_order_test.go
go test ./internal/interpreter -run '^TestResetAllModuleStaticLocalsAggregatesDistinctFailuresInStableOrder$'
go test ./...
go test -race ./...
go vet ./...
```

The Windows native Automation suite also remains independently unverified and
requires an actual Windows runner.
