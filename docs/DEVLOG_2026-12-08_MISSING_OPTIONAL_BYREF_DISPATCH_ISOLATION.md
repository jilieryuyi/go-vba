# Development Log — Missing Optional ByRef Dispatch Isolation

Date: 2026-12-08

## Runtime boundary hardening

The semantic external binder now strips caller storage from omitted Optional ByRef slots. This change adds the corresponding defensive check at the platform-neutral Automation dispatch boundary.

- A dispatch argument marked Missing must be Optional and carry the Missing Variant sentinel (existing invariant).
- A Missing argument is now rejected if it carries either the ByReference flag or a reference handle.
- This prevents callers that construct DispatchRequest directly, bypassing the semantic binder, from turning an omitted argument into a writable caller alias.
- Regression test verifies the invalid request is rejected without changing the referenced caller Variant.

## Commits

- Runtime validation: `662c1ab8e0faa652967a24f305dd25fdec7269a6`
- Regression: `c1be2eda083b29de07993a5a20684124d61cccff`

## Validation

No local Go test or formatting run is claimed. GitHub Actions has recently failed before runner allocation (runner ID 0, zero steps). Focused runtime tests and the full platform matrix remain pending an available runner.
