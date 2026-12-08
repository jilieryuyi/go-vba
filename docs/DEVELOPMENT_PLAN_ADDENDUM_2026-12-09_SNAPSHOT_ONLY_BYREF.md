# Development plan addendum — snapshot-only ByRef revision support

Date: 2026-12-09

- [x] Support current-revision preflight through DispatchReferenceSnapshot alone.
- [x] Require the locked lease revision whenever Bind captured an atomic snapshot revision.
- [x] Add regression coverage for a snapshot-only reference with a versioned lease.
- [ ] Add a stale-revision conflict test for the snapshot-only path.
- [ ] Inventory production DispatchReference implementations and storage ownership.
- [ ] Implement apartment-safe leases for eligible production storage adapters.
- [ ] Run focused and full Go test suites on functioning CI runners.
