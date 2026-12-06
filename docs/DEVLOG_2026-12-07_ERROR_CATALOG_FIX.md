# 2026-12-07 — VBA error catalog duplicate-key correction

## Finding

A source review found that `VBAErrorCatalog` declared key `3` (`ReturnWithoutGoSub`) twice in `internal/runtime/errors.go`. Duplicate constant keys in a Go map literal are a compile-time error.

## Change

Removed the redundant second declaration. The canonical entry remains unchanged. Existing regression tests already cover both `ErrorDefinitionFor(3)` and mapping `ErrReturnWithoutGoSub` to VBA error 3.

## Validation

- Verified the source now contains exactly one catalog declaration for key 3 and no other duplicated numeric keys.
- GitHub Actions created a run for the commit, but both jobs terminated without runner allocation or test steps. This is infrastructure/runner unavailability, not evidence of a passing or failing Go test.
- A local test run was not possible in this environment because outbound DNS/network access to GitHub is unavailable.
