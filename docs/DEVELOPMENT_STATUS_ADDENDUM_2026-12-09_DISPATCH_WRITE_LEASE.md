# Development status — DispatchReference write lease

Date: 2026-12-09

- Implemented an optional scoped write lease contract without changing the base DispatchReference interface.
- Forward writes, rollback writes, and retry compensation all use the lease when provided.
- Legacy adapters retain the validation + Write fallback.
- Lease acquisition failure is distinguished from a write callback failure, preventing false compensation obligations when no write could have occurred.
- Acquisition/write/close panics are contained as DispatchReference callback errors.
- Added deterministic tests for lease operation ordering and expiry at acquisition after set-wide preflight.
- Scope: per-destination write atomicity only. Multiple destination writes are still not one atomic transaction; adapters requiring all-or-nothing multi-target behavior need an outer transaction.
- Commits: `dcd14016bd9f2c9b489c045f7446cf5b4653d3eb`, `bb85358fc40e8592abb5004188330fcac27c16d4`.
- CI validation pending.
