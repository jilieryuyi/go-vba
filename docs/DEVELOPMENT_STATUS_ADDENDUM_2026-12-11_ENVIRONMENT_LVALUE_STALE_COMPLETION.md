# Environment indexed LValue stale completion handling

Date: 2026-12-11

## Production change

Environment.Close now discards an indexed LValue cleanup queue entry when its acquisition-time dependency token has already been completed by another owner. It does not invoke object-reference release a second time. Incomplete entries retain the existing retry path.

## Regression coverage

Added `TestEnvironmentCloseSkipsExternallyCompletedLValueSnapshot`. The test simulates an external borrower/proxy owner releasing the snapshot and completing the token before Environment.Close. It asserts exactly one release, an empty queue, completed Environment teardown, and zero pending cleanup tokens.

## Commits

- `250b27641d7f3390d23c06e39428c362e01b7246` — production fix.
- `ace5289e3469c6e6153562441b2f7a43545ce669` — regression test.

Local Go test/race/vet/gofmt validation is unavailable; CI results must be checked for actual executed steps and logs.
