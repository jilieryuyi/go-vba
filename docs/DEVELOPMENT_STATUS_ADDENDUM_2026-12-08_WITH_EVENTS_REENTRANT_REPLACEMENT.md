# Development status addendum — re-entrant WithEvents replacement

- [x] Replace a WithEvents source from inside its own event handler.
- [x] Verify the in-flight handler completes.
- [x] Verify old-source subscription cleanup completes.
- [x] Verify exactly one replacement-source subscription remains.
- [x] Verify subsequent old-source events no longer reach the sink.
- [x] Verify replacement-source events still reach the sink.
- [ ] Run gofmt and focused interpreter regression.
- [ ] Run full `go test ./...`, race, vet, and Windows/amd64 native Automation validation.

Regression: `internal/interpreter/with_events_test.go`, test `TestWithEventsHandlerCanReplaceItsSourceDuringDispatch`.

Test commit: `03dde6e525cbab0b50c798eeecfbb88c4c869a73`.

Validation is pending; no passing result is claimed.
