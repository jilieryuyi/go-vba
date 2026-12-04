# 2026-12-04 — Host array alias UDT declaration names

- Commit 91e0983 strengthens `equalHostArrayMetadata`: UDT element defaults must agree on both normalized declaration name and project-scoped identity. Previously alias metadata equality compared identity only.
- Commit 83ef794 adds a regression test where two UDT defaults share an identity but carry different declaration names; they must not be treated as the same Host storage contract.
- This closes a consistency gap in alias preflight. It does not replace end-to-end tests for Host array mutation, writeback, or rollback. Tests have not been executed because the CI runner allocation issue remains unresolved.
