# 2026-12-08 — Three-level Err metadata propagation

- [x] Extend three-level Host transaction recovery tests to assert `Err.Source` and `Err.Description` at the Middle handler.
- [x] Verify a later Root error exposes its own metadata rather than stale Leaf metadata.
- [x] Verify a propagated Leaf error retains its original Source and Description when handled at Root.
- [ ] Run focused and full Go tests, race detector, vet, and Windows native Automation on an allocated runner.
- Test commits: `8e159f0c65fba27c240d526c6f87750f73b05eaf`, `41545ecb53ebee04d1ee8d80ae51492ee9b0b88e`, `f8ffd73033a7a9cbd47dc765a3f4abf82ce3fc24`.
- CI run `47972997254` failed before exposing any job steps or downloadable logs; validation remains blocked.
