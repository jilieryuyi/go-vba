# 2026-12-04 — Verify ByVal array isolation

- Reviewed the ByVal array invocation path against the runtime value model. The callee declares its own parameter cell, and `Environment.Declare` clones the supplied Variant. `Variant.Clone` recursively copies array elements and bounds, so the current implementation is intended to isolate element reassignment from the caller.
- Added an integration regression using a dynamic Long array: the callee overwrites element zero through a ByVal array parameter, and the caller's element must remain unchanged.
- This change adds coverage rather than changing runtime behavior; it protects the existing deep-copy contract against future parameter-binding refactors.
- Test commit: `ecfcb98`.
- Local Go tests and formatting remain unverified. Recent GitHub Actions runs have failed before runner allocation.
