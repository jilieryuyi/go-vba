# Development plan addendum — cross-registry Static Environment aliases

Date: 2026-12-09

- [x] Remove successful Environment aliases from Module Static registries and context-level procedure Static registry.
- [x] Preserve every alias when shared Environment.Close fails.
- [x] Verify aliases are removed on retry after cleanup succeeds.
- [x] Verify ResetAllModuleStaticLocals clears cross-registry aliases during callback cleanup handoff.
- [ ] Audit Context.Close ordering and duplicate close attempts for shared Module/Context Static Environments.
- [ ] Add mixed-success/mixed-failure coverage across several aliases.
- [ ] Run focused interpreter tests, full suite, vet, and race validation with accessible logs.

Acceptance: all registry aliases to a successfully closed Static Environment are removed together; if close fails, every alias needed for retry remains intact.
