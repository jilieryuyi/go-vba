# Development status addendum — Class_Terminate event reentry

- [x] Exercise cross-object event dispatch from a `Class_Terminate` callback.
- [x] Assert synchronous delivery and event argument integrity.
- [x] Assert the source object remains usable after the other instance terminates.
- [ ] Run gofmt and focused interpreter regression.
- [ ] Run full `go test ./...`, race, vet, and Windows/amd64 native Automation validation.

Regression: `internal/interpreter/with_events_test.go`, `TestClassTerminateCanDispatchAnotherObjectsEvent`.

Commits:
- `aaedbd840edea7b8888169b58257813169ff35b9`
- `bf2fdd8eec1974e5d3b18bfe0e0ed857403d18a4`

Validation remains pending; no passing result is claimed.
