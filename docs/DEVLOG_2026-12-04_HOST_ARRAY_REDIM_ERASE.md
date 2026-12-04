# 2026-12-04 — Host ByRef array ReDim/Erase lifecycle

- Commit 1e2d098 adds two standard-module integration tests for Host-owned dynamic ByRef arrays:
  - `ReDim Preserve` extends a one-dimensional array with a non-zero lower bound, retains existing values, permits writes into the new extent, and writes the resized array back once.
  - `Erase` clears a dynamic Host array to the unallocated state while retaining its declared Long element default.
- The test reference updates its bounds metadata after a successful write, modeling the contract that metadata must describe the currently stored array allocation.
- These are committed tests, not verified passing tests; CI runner allocation remains the validation blocker.
