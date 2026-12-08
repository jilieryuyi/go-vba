# Development plan addendum — Environment/external dispatch integration

Date: 2026-12-09

- [x] Pass an Environment-backed reference through semantic argument binding into DispatchRequest.
- [x] Verify the request preserves the original ByRef reference and that writes update the declaring Environment.
- [x] Exercise the full runtime Automation dispatch and write-back pipeline with an in-process dispatcher.
- [x] Add failure integration case: mutate temporary Automation cell, fail Invoke, discard, and verify caller storage is unchanged. Scope-expiration integration remains open.
- [ ] Design a shared revision/lease protocol for ordinary cells and proxy l-values.
- [ ] Implement locking only after all read/write/cleanup paths share the same synchronization domain.
