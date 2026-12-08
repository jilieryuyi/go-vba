# Development status addendum — class termination state synchronization

- [x] Protect `terminating` writes with `referenceMu`.
- [x] Read `disposed` and `terminating` together under `referenceMu` in `ensureAlive`.
- [x] Verify RetainObjectReference uses the same lock for lifecycle checks.
- [x] Add disposal-in-progress Retain/Release regression.
- [x] Add concurrent termination-state access regression for race-detector execution.
- [ ] Run gofmt and focused interpreter tests.
- [ ] Run `go test ./...`, `go test -race ./...`, vet, and Windows/amd64 native Automation validation.

Implementation: `internal/interpreter/class_runtime.go`.
Tests: `internal/interpreter/class_runtime_test.go`.

Commits: `684a3cc1377058d2f426f1ae14902f847eeafde1`, `cfe4aeb5a614d89b31e26c3d1c4575ec0f05181b`, `59a5235f146d82647e6fda5d3df16b303befc091`.

Validation remains pending.
