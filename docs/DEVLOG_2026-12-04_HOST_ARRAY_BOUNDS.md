# 2026-12-04 — Multidimensional Host array bounds

- Commit d1f7776 adds an integration test invoking a standard-module ByRef array procedure with a two-dimensional Host-owned Long array.
- The dimensions deliberately use non-zero/negative lower bounds (-1..0 and 2..3). VBA writes to (-1, 2) and (0, 3); the test checks both values through runtime array subscripts and verifies one Host read and one writeback.
- This is test coverage only; it does not claim ReDim Preserve or Erase are supported for Host-owned arrays.
- CI execution remains unverified until a runner is actually allocated.
