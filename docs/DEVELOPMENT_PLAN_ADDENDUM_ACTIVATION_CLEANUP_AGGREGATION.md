# Development plan addendum — activation cleanup aggregation

## P10 — Host Adapter and interpreter teardown reliability

- [x] Add a regression covering independent ordinary-error and panic failures across multiple retained procedure activation frames.
- [x] Require detached cleanup batches to continue after an individual activation fails.
- [x] Require all failed activation obligations to remain reachable and retryable without releasing completed siblings twice.
- [ ] Execute focused interpreter tests and the complete Go test suite.
- [ ] Execute race detector, vet, and Windows native Automation tests on usable runners.

Acceptance is based on actual runner results. Source inspection and test authoring alone do not complete the validation tasks.
