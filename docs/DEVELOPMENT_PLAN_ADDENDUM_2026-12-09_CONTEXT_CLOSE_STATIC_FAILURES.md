# Development plan addendum — Context.Close Static failure boundaries

Date: 2026-12-09

- [x] Stop Context.Close after ResetAllModuleStaticLocals reports a cleanup error.
- [x] Prevent duplicate same-pass Close attempts for cross-registry shared Environments.
- [x] Test failed shared aliases survive the first Close and are removed after retry.
- [x] Test mixed successful/failed Static Environments retain only failed aliases.
- [x] Assert parent module Environment lifetime across failed Static cleanup and retry.
- [x] Test multi-module partial progress when a later Static scope fails (`TestContextCloseKeepsEarlierModuleProgressWhenLaterStaticFails`).
- [ ] Run focused tests, full suite, vet, and race validation; currently blocked because GitHub Actions jobs fail before runner allocation and this editing environment has no Go/network access.

Acceptance: one Close pass never retries a failed shared Static Environment through a second registry; successful Static cleanup remains committed, failed resources and required parents remain retryable.
