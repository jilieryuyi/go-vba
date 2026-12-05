# 2026-12-05 — Public partial transaction Begin cleanup

## Change

- Added an external-package Session integration test for a Host transaction coordinator whose Begin method returns both a non-nil partially initialized transaction and an error.
- The partial transaction's Close returns a second sentinel error. The invocation must preserve both Begin and Close errors through errors.Is.
- The test asserts Close is called exactly once, Rollback and Commit are never called, and the Host value remains unchanged.
- This exercises the public root-package adapter and interpreter lifecycle together; it does not import internal packages.

## Contract

A coordinator may allocate resources before discovering that snapshot initialization failed. Returning a transaction handle together with an error transfers cleanup responsibility for that partial handle to GoVBA. GoVBA closes it exactly once, does not call Rollback on an unsuccessful Begin, and aggregates cleanup failure without hiding the original Begin error.

## Validation

- Test commit: d5af8770fb474b8d8e0089ab55a882cd66729a51.
- Strengthened error-chain assertion: c9c0ea56339277faec321d4c5320756fb5c165b5.
- Go 1.23 execution remains pending. GitHub Actions has repeatedly failed before runner allocation (runner_id=0, no steps/logs); no test pass is claimed.
