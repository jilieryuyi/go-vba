# WithEvents rollback reservation regression

Date: 2026-12-09

## Change

Added `TestWithEventsBindingReservationSurvivesRollbackCallbacks`.

The test exercises the per-field reservation contract at the rollback boundary:

- A binding owns the reservation for its field while rollback callbacks execute.
- A reentrant attempt to reserve the same field is rejected instead of publishing a competing candidate generation.
- A different WithEvents field can still reserve independently; rollback isolation is per field, not a global bind lock.
- Once rollback completes and the original reservation is released, the same field can be reserved again.

This closes one deterministic test gap in the WithEvents callback/reentrancy audit without changing the existing lock protocol.

## Validation

- Test committed, but no local Go test execution is claimed.
- Latest observed GitHub Actions run before this test commit (`48337662699`, head `dec238db`) failed for both Linux and Windows jobs. The jobs endpoint returned `steps: null` and `logs_url: null`; this does not identify a source-level test failure.
- The new push should create a fresh CI run. Inspect job steps/logs before diagnosing the failure.

## Next

- Add an integration-level regression in which an adapter's unsubscribe callback re-enters a same-field bind while a real multi-event candidate is rolling back.
- Add a barrier-controlled concurrent bind-versus-dispose case that verifies the reservation pin prevents field storage from being released while adapter Subscribe is in flight.
- Keep adapter callbacks outside `withEventsMu` and `eventMu`; do not weaken the generation publication gate.
- After useful CI logs become available, run focused WithEvents tests, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation tests.

## Architecture

GoVBA remains the VBA language runtime. Office document behavior stays behind the Host Adapter and will later integrate with the user's existing Go Office kernel.
