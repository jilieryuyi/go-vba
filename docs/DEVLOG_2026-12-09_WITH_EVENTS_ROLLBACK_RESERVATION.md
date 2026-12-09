# WithEvents rollback reservation regression

Date: 2026-12-09

## Change

Added two complementary regressions:

- `TestWithEventsBindingReservationSurvivesRollbackCallbacks` verifies that the same field remains reserved during rollback callbacks, unrelated fields remain independently bindable, and the reservation is released after rollback.
- `TestWithEventsRollbackCallbackCannotReenterSameFieldBinding` exercises a real class-module WithEvents assignment with two event subscriptions. The second subscription fails, the first subscription is rolled back, and its adapter-owned unsubscribe callback attempts to re-enter a bind for the same field. The reentrant bind must fail fast while the original reservation remains held.

These tests preserve the per-field transaction boundary without changing the production lock protocol.

## Validation

- Both regression tests are committed; no local Go test execution is claimed.
- GitHub Actions jobs continue to report failure before runner assignment: `runner_id=0`, empty `steps`, and no job logs. This is infrastructure-level evidence only and does not establish a source-level test failure.
- Inspect the newest run and retry when GitHub provides a usable runner. Do not report the test suite, race detector, vet, or Windows Automation as passing until their actual output is available.

## Next

- Add a barrier-controlled concurrent bind-versus-dispose case verifying that the reservation pin prevents field storage from being released while adapter Subscribe is in flight.
- Continue auditing multi-field binding interactions and event-generation publication during Context.Close.
- Keep adapter callbacks outside `withEventsMu` and `eventMu`; do not weaken the generation publication gate.
- Once CI is executable, run focused WithEvents tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests.

## Architecture

GoVBA remains the VBA language runtime. Office document behavior stays behind the Host Adapter and will later integrate with the user's existing Go Office kernel.
