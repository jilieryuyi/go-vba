# 2026-12-04 — Host array storage UDT declaration name

- Commit 0237ff6 closes a remaining snapshot-validation gap: when the declared element subtype is UDT, Host array storage validation now compares both UDT name and project-scoped identity against the metadata default. Identity alone is not treated as a substitute for the declaration name.
- Commit 2af2634 extracts the element-declaration comparison into `equalHostArrayElementDeclaration`, shared by the Host snapshot path.
- Commit 8a56395 adds direct regression coverage for Enum name/identity and UDT name/identity mismatches, including a same-identity/different-name UDT case.
- The test suite has not been executed in this environment; GitHub Actions has recently failed before runner allocation. Do not claim passing tests.
