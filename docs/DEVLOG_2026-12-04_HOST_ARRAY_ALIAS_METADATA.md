# 2026-12-04 — Host array alias metadata consistency

- Commit cce1027 closes an alias-preflight gap: two ByRef parameters that share one Host reference identity must also agree on the Host array storage contract, not merely on parameter type keys.
- The preflight now compares fixed/dynamic state, all inclusive bounds/rank, element Variant subtype, Enum/UDT declaration identity, and object element type/identity before the first Host Read.
- Commit 1946d57 adds focused equality regression coverage for differing bounds, rank, fixed state, subtype, Enum identity, and object identity. It also adds the missing semantic test import required by the Enum/UDT identity tests already in this file.
- This does not replace the still-required end-to-end Host ByRef array tests. The write-back/rollback lifecycle remains unverified because GitHub Actions has not allocated a runner.
