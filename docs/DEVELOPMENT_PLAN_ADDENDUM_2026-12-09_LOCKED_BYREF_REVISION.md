# Development plan addendum — locked revision and production adapter inventory

Date: 2026-12-09

- [x] Pass captured caller revision into scoped ByRef publication.
- [x] Compare revision while the exclusive write lease is held.
- [x] Reject versioned lease providers that do not expose the locked revision.
- [x] Test concurrent mutation in the preflight-to-lease window.
- [x] Test missing locked-revision capability and verify lease cleanup.
- [ ] Inventory production DispatchReference implementations and their storage ownership/rebinding semantics.
- [ ] Implement apartment-safe leases only for concrete eligible storage adapters.
- [ ] Add adapter-specific native tests for invalidation, rebinding, Write failure, Close failure, and cleanup retry.
- [ ] Run focused Windows/amd64 and full Linux/Windows test suites on functioning CI runners.
