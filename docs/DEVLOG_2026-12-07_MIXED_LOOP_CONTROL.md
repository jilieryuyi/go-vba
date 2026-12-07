# Mixed three-level loop control-flow regressions

Date: 2026-12-07

## Change

Extended interpreter execution coverage from two-level loop nesting to mixed three-level nesting.

- `Exit Do` crosses an active inner `For`, is consumed by its owning `Do While`, and leaves the enclosing outer `For` active.
- `Exit For` in `For -> Do While -> For` is consumed by the nearest `For`; the enclosing Do body and outer For continue.
- Assertions verify body/tail counts and statements after the outer loop, so accidental termination of an enclosing loop is observable.

This increment adds regression tests only; no interpreter implementation was modified.

## Commits

- `812eef29a40bd40dbe5705affccf1260f2e9443b` — Exit Do crossing inner For
- `42c8788811e480e4af4c89de9ca823806b92206e` — nearest Exit For in three-level mixed nesting

## Verification

The repository CI workflow is configured for Linux formatting, tests, race detection and vet, plus Windows tests. No local Go toolchain is available in this session and no Actions run has yet been confirmed for these commits. All new tests remain unverified until the runner reports results.

## CI follow-up

- Push workflow run `47739068504` was created for the documentation commit and failed on both Linux and Windows jobs before any job steps were reported (`steps: []`, no runner assigned, no downloadable job logs).
- Re-ran failed jobs (attempt 2); the run failed again with no steps. This is an Actions runner/job-start failure, not evidence that Go tests failed or passed.
- The code and formatting checks therefore remain unverified. Follow up by restoring Actions runner availability and rerunning CI.
