# Development status addendum — reentrant WithEvents replacement cleanup

Date: 2026-12-09

## Change

- Updated `classInstance.bindWithEvents` so it releases `withEventsMu` after the new field value, generation, and subscription batch have been published, but before invoking unsubscribe callbacks for the previous binding.
- Error paths that roll back newly-created subscriptions now also release the serialization mutex before calling adapter-owned unsubscribe callbacks.
- This preserves the atomic publication boundary while preventing old-subscription cleanup from deadlocking when an adapter callback synchronously re-enters `detachWithEvents`.
- Added `TestWithEventsReplacementAllowsReentrantDetachFromOldUnsubscribe`, using a host `runtime.EventSource` whose old unsubscribe callback re-enters sink teardown. The test has a bounded completion deadline and checks both old and newly-published subscriptions are removed exactly once.

## Commits

- Implementation: `dd08e44d7797b38e95eeebd8de1d147c13305583`
- Regression: `dfbb780d14a9d9a553b45ca016e38421b1fe005c`

## Validation

- Push workflow run `48297833770` was created for the regression commit; both Go 1.23 Linux and Windows Native Automation jobs concluded failure.
- GitHub returned `steps: null` and `logs_url: null`. Direct job-log retrieval returned `BlobNotFound` for both jobs. The failure stage and cause are unknown.
- No local Go test execution is claimed. Do not mark this change verified until a runner provides usable diagnostics and the focused test, full suite, race detector, and vet pass.

## Remaining risks

- `bindWithEvents` still invokes adapter-owned `SubscribeEvent` / `SubscribeAutomationEvent` methods while holding `withEventsMu`. A source whose subscribe method synchronously re-enters sink teardown or binding could still deadlock. The current runtime EventSource contract does not explicitly forbid re-entry during subscription.
- The next change must cover subscribe-time reentrancy and concurrent bind/dispose without weakening generation publication or losing rollback ownership. Avoid simply moving all callbacks outside the lock without introducing a serialized in-progress transition.
- Temporary old-source hold release now occurs outside `withEventsMu`; its failure continues to be retained on the field cleanup queue.

## Architecture

GoVBA remains a standalone VBA language runtime. Office document behavior remains outside this repository's runtime and is intended to integrate later through an adapter to the user's existing Go Office kernel.
