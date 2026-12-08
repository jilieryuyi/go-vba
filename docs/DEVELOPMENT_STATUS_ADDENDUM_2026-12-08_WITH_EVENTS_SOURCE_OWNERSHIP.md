# Development status addendum — 2026-12-08

## P10 — WithEvents source ownership

- [x] Add a source-level regression that binds a class instance to a typed WithEvents field.
- [x] Clear the caller's ordinary object variable while the WithEvents field remains bound.
- [x] Verify the source remains callable through the event field and its Class_Terminate handler has not run.
- [x] Detach the WithEvents field and verify Class_Terminate runs exactly once.
- [x] Verify context teardown does not repeat termination.
- [ ] Run gofmt and the focused interpreter regression on Go 1.23.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Run Windows/amd64 native Automation validation.

Test: `internal/interpreter/with_events_ownership_test.go`.

Devlog: `docs/DEVLOG_2026-12-08_WITH_EVENTS_SOURCE_OWNERSHIP.md`.

CI run `47962952281` failed both jobs with no step records or downloadable job logs. The failure is not sufficient to diagnose source correctness. No test pass is claimed.
