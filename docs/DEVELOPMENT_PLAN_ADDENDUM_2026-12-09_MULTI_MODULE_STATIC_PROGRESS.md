# Development plan addendum — multi-module Static partial progress

Date: 2026-12-09

- [x] Test a successful module Static cleanup followed by a later module Static failure in stable sorted order.
- [x] Verify successful progress is not repeated on retry.
- [x] Verify failed Static aliases and both parent module environments remain alive until retry.
- [ ] Extend the partial-progress case to multiple aliases spanning modules and the context-level registry.
- [ ] Obtain usable CI logs and run focused/full Go tests, vet, and race validation.

Acceptance: earlier successful Static scopes stay closed and unregistered after a later module fails; failed scopes retain all aliases and dependencies for the next Close pass.
