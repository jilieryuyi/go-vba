# Preserve Reverse Release Order for Failed LValue Snapshots

Date: 2026-12-07

## Finding

After isolating the pending-snapshot buffer, a second ordering issue remained. `Environment.Close` walks snapshots backward and appends failures in that traversal order. The retained slice was therefore in reverse acquisition order. Since the next `Close` also walks backward, multiple failed references were retried in the opposite order from the original cleanup contract.

## Change

After collecting failures, reverse the pending subset once before storing it. The retained slice is again in acquisition order; every subsequent Close walks it backward and preserves reverse-acquisition Release order.

## Regression

Added `TestEnvironmentClosePreservesReverseOrderAcrossMultipleLValueRetries`. It acquires three snapshots, injects one transient failure into the second and third snapshots, verifies the first Close attempts third/second/first, then verifies the retry attempts third/second. All three references must have exactly one successful Release and no pending snapshots remain.

## Verification boundary

- Runtime change: `b32ff3d98f544a3b769c86b1ac0bb08a1013673e`.
- Regression: `51f6d718c38cb0c25283663303a474b87c800526`.
- Actions run `47678378274` failed for both Go 1.23 and Windows native Automation jobs. The Jobs API returned `steps: null` and no log URLs, so it provides no evidence that Go commands executed. No gofmt, go test, race, or vet result is claimed.
- Next: execute both LValue cleanup regressions plus indexed Property ByRef panic-unwind tests on a real runner, then run the complete Go test, race, and vet suites.
