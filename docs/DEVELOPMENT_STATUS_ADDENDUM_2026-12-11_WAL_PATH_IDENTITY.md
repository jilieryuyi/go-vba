# Development status addendum — WAL path identity

Date: 2026-12-11

- WAL lifecycle diagnostics are available through State().
- WAL durability capabilities remain separate from operational state.
- VerifyPathIdentity() explicitly checks whether the open WAL handle still matches its configured path.
- Missing and replaced paths fail closed; no implicit reopen or file recreation occurs.
- Added path-removal and path-replacement tests.
- Validation pending CI; no test pass is claimed.
