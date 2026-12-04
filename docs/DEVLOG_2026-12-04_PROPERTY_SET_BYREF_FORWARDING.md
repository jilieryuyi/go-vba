# 2026-12-04 — Indexed Property Set ByRef forwarding

- Added `TestIndexedPropertySetForwardsByRefArgumentsToCaller`.
- The indexed Property Set receives both its index and object-value argument ByRef, then forwards each to a separate helper procedure.
- The index helper increments the index; the object helper assigns Nothing through the forwarded Variant reference.
- Assertions verify that both mutations are visible in the original caller variables after the Property Set returns.
- Test commit: `5febaf5`.
- This complements existing direct Property Set ByRef tests and the new Property Get forwarding test. It is still a focused regression, not a claim of complete accessor compatibility.
- No executable test result is available yet. Recent Actions jobs have failed before runner allocation; no local Go toolchain is available in this environment.
