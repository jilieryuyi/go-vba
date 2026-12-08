# Development plan addendum — Context.Close Static failure boundaries

Date: 2026-12-09

- [x] Stop Context.Close after ResetAllModuleStaticLocals reports a cleanup error.
- [x] Prevent duplicate same-pass Close attempts for cross-registry shared Environments.
- [x] Test failed shared aliases survive the first Close and are removed after retry.
- [x] Test mixed successful/failed Static Environments retain only failed aliases.
- [ ] Assert parent module/project Environment lifetime across failed Static cleanup and retry.
- [ ] Test multi-module partial progress when a later Static scope fails.
- [ ] Run focused tests, full suite, vet, and race validation.

Acceptance: one Close pass never retries a failed shared Static Environment through a second registry; successful Static cleanup remains committed, failed resources and required parents remain retryable.
