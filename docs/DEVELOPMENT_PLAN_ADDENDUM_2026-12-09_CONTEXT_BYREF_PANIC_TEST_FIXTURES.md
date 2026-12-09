# Development addendum — context ByRef panic isolation test fixtures

Date: 2026-12-09

- [x] Add concrete, file-local Host reference fixtures for the panic-once and successful-write callbacks used by the context panic-isolation test.
- [x] Remove reliance on helper type names that were not defined in the repository.
- [x] Keep the test assertions for per-instance isolation, retained panic state, subsequent retry, and no replay of the completed instance.
- [ ] Obtain executable Go test output from a functioning GitHub Actions runner.

Correction commit: `cd8df6494824f8fee92285c1dced5f24c3d06f3d`.

CI run: https://github.com/jilieryuyi/go-vba/actions/runs/48244370210

The workflow again terminated before any job steps ran (`runner_id=0`, `steps=[]`). This does not validate compilation or test behavior. The fixture correction is committed, but the test remains unverified until a runner executes it.

Acceptance: the regression test must compile with only symbols defined in the repository and prove that a panic in one instance does not prevent later instances from being retried.
