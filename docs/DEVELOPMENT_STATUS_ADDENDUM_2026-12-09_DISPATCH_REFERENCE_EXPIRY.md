# Development status — dispatch reference expiry

Date: 2026-12-09

- Added a runtime regression proving an invocation-scoped DispatchReference that expires after Bind but before WriteBack is rejected before any caller-storage write.
- This confirms the lifecycle contract is adapter-enforced and checked at multiple boundaries; the interpreter/runtime does not own a universal frame-revocation mechanism for arbitrary adapter references.
- The test checks the caller value remains unchanged, no Write callback runs, and the dispatch set remains in Bound state with no compensation obligations.
- Commit: `fc25fa620e175279a6a2b04b11a5853ee28eb5b6`.
- Next: test expiry between WriteBack's all-reference preflight and an individual write (the per-binding validation must prevent a later expired target from being written); then test an expiry during compensation retry and verify the obligation remains pending without touching the expired reference.
- CI validation pending.
