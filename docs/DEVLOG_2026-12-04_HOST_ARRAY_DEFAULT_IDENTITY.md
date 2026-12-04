# 2026-12-04 — Host array default declaration identity

- Commit 510b243 closes a metadata consistency hole for Enum and UDT arrays. Previously the separate `ElementTypeIdentity` field could match the declared parameter while `ElementDefault` itself carried a foreign declaration identity; the later storage check compared storage against that foreign default and could therefore accept the mismatch.
- Metadata preflight now requires Enum ElementDefault to carry the exact declared Enum name/identity, and UDT ElementDefault to carry the exact declared UDT name/identity, in addition to checking ElementTypeIdentity.
- Commit 55f1a19 adds regression cases for both forged combinations: expected ElementTypeIdentity paired with a foreign Enum/UDT ElementDefault.
- This is a security/correctness validation fix, not a claim that Host ByRef array lifecycle is fully verified. End-to-end read/write/rollback tests are still outstanding.
