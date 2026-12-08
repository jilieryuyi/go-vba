# Development status — DispatchReference expiry races

Date: 2026-12-09

- Added per-destination expiry coverage: scope expires after WriteBack's set-wide preflight and before the actual Write callback; runtime rejects the target without calling Write.
- Added compensation expiry coverage: a destination expires during rollback, remains in PendingCompensations, is not called while expired, and can be restored after the adapter reports the scope valid again.
- Tests use deterministic validation-call sequencing to target the exact lifecycle boundary.
- Important limitation: ValidateDispatchReference followed by Write is not an atomic operation. A host adapter whose validity can change concurrently must serialize the lifecycle and Write operation itself; the runtime cannot eliminate that race using a read-only validation callback alone.
- Commit: `bf3d8216abc7f15223fdb39172a60d70ced453a6`.
- CI validation pending.
