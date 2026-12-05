# 2026-12-05 — Semantic VARDESC / VARFLAGS accessors

## Change

The Type Library model now exposes semantic queries for VARDESC flags without replacing or normalizing away the raw bitset:

- `HasFlag(uint16)` supports all bits, including future/unknown bits.
- `IsReadOnly`, `IsSource`, `IsBindable`, `IsHidden`, `IsRestricted`, `IsDefaultBind`, and `IsNonBrowsable` provide direct semantic access.

The helpers work on module-level and type-level variables. Existing import and clone behavior remains unchanged.

## Regression coverage

- Imported module variable containing all supported semantic bits plus an unknown bit.
- Type-level record field with a distinct flag combination.
- Positive and negative bit queries.
- Raw bitset and semantic access preserved by Library.Clone.

## Commits

- Model: `970f549f7f1d196cbcf7a5381a2a7323be400260`.
- Tests: `465b7d765767997e3252f31f7f6658b8399bed83`.

CI/test execution has not been verified for this change.
