# 2026-12-08 — Three-level Err metadata propagation

- [x] Extend three-level Host transaction recovery tests to assert `Err.Source` and `Err.Description` at the Middle handler.
- [x] Verify a later Root error exposes its own metadata rather than stale Leaf metadata.
- [x] Verify a propagated Leaf error retains its original Source and Description when handled at Root.
- [ ] Run focused and full Go tests, race detector, vet, and Windows native Automation on an allocated runner.
- Test commit: `8e159f0c65fba27c240d526c6f87750f73b05eaf`.
