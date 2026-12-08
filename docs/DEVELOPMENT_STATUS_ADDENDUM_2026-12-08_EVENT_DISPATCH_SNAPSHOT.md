# Development status addendum — event dispatch snapshot

- [x] Verify removal during a callback does not alter the current dispatch snapshot.
- [x] Verify addition during a callback is deferred until the next dispatch.
- [x] Verify registration order and subsequent-dispatch membership.
- [ ] Run gofmt and focused interpreter tests.
- [ ] Run full `go test ./...`, race, vet, and Windows/amd64 native Automation validation.

Regression: `internal/interpreter/with_events_test.go`, `TestEventDispatchUsesStableSnapshotWhenHandlersMutateSubscriptions`.

Commits:
- `bf143b18b4a13d4b2c1caf5ef04b2fb6231d65fa`
- `d9cbe2f79e2eedeaa1163296a85b76aeb93823bc`

Validation remains pending; no passing result is claimed.
