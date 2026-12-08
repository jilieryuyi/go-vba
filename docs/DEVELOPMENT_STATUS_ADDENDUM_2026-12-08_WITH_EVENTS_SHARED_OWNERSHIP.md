# Development status addendum — shared WithEvents ownership

- [x] Cover one source bound to two independent WithEvents fields.
- [x] Clear the caller's ordinary source alias while both sinks retain it.
- [x] Verify event dispatch remains available through a sink.
- [x] Detach one sink and verify the source remains alive for the other sink.
- [x] Verify the remaining sink can dispatch another event after the first detaches.
- [x] Detach the final sink and verify Class_Terminate runs exactly once.
- [x] Verify context close does not repeat termination.
- [ ] Run gofmt and the focused regression on Go 1.23.
- [ ] Run full Go tests, race tests, vet, and Windows/amd64 native Automation validation.

Test: `internal/interpreter/with_events_ownership_test.go`.

Commit: `64c9cd68897c03dd2710594e2c9375b56f7d8157`.

No workflow run was available when this addendum was written; validation remains pending.
