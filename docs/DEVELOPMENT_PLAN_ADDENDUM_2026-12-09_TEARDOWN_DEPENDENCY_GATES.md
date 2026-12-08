# Development plan addendum — teardown dependency gates

Date: 2026-12-09

## P10-14 — cleanup dependency audit

- [x] Record resource ownership, dependency order, retry, callback-reentrancy, and error aggregation invariants.

## P10-15 — file and frame teardown dependency gates

- [x] Retain failed file streams and retry the exact stream.
- [x] Continue independent file closes and aggregate errors.
- [x] Gate dependent frame/Variant/LValue/Static/Environment cleanup on file close success.
- [x] Add deterministic file-close and frame-retention regression tests.
- [ ] Verify interaction with pending Host lease/enumerator/transaction cleanup.
- [ ] Verify reentrant cleanup callbacks that register new obligations.
- [ ] Run focused/full/race/vet/gofmt and Windows Automation validation.

## P10-16 — Static and parent Environment dependency gates

- [x] Preserve module/root/current Environment ancestors when a registered Static child fails cleanup.
- [x] Preserve ancestors of context-level Static environments when their cleanup fails.
- [x] Preserve parent chains when module Environment cleanup itself fails.
- [x] Continue cleanup in independent module branches.
- [x] Add failure-injection coverage for root -> module -> Static release ordering and retry.
- [ ] Add combined tests for multiple modules, shared Static aliases, and mixed independent failures.
- [ ] Verify interaction with pending Host callbacks and newly enqueued cleanup obligations.
- [ ] Run focused/full/race/vet/gofmt and Windows Automation validation.

## P10-17 — cleanup callback handoff audit

- [ ] Trace each cleanup phase for callbacks that register new work into already-drained queues.
- [ ] Verify every newly registered obligation is retained for the next Close pass.
- [ ] Add cross-phase tests where Static or module Environment Release enqueues Host and frame cleanup.
- [ ] Ensure context closure is impossible while any owned cleanup registry remains non-empty.
