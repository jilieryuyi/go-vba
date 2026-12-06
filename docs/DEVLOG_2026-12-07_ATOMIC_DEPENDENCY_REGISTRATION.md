# Atomic dependency registration against prerequisite cleanup

Date: 2026-12-07

## Change

AutomationResourceScope.OwnAfter now acquires all prerequisite resource locks in a stable pointer order before taking the scope lock. It validates that each prerequisite is still owned by the same scope, is registered, and is neither done, closing, nor disowned.

This closes a lifecycle gap in which a prerequisite could be independently closed while a dependent was being registered. Previously, registry membership alone was treated as proof that the prerequisite remained eligible; a direct Close could already be executing its cleanup callback.

The lock order is resource -> scope, matching the existing TransferTo and Disown ownership paths. Dependency locks are released in reverse order. Validation failure performs no registration and never invokes the dependent cleanup callback.

## Regression coverage

Added TestAutomationResourceScopeOwnAfterRejectsPrerequisiteDuringDirectClose:

1. Register a prerequisite whose direct cleanup blocks on a channel.
2. Wait until the resource has entered its closing state.
3. Attempt to register a dependent with OwnAfter.
4. Assert registration is rejected and dependent cleanup has not run.
5. Release the prerequisite, close the scope, and assert no dependent obligation was retained.

Existing active-use registration coverage remains the positive case: while a scope Close waits for an active use lease, a lease holder may still register a prerequisite and dependent pair, and the close pass includes both in dependency order.

## Verification

The implementation and regression test are committed. This environment has not executed gofmt, go test, go test -race, or go vet; do not report them as passing. The latest known Actions failures were runner-allocation failures with no executed job steps. Re-run the platform-neutral suite on a runner that actually starts and exposes logs.

## Follow-up

- Add a deterministic race test for prerequisite Disown/Transfer versus OwnAfter registration.
- Add three-level dependency failure/retry coverage with multiple WaitForClose observers.
- Verify the stable lock ordering under go test -race.


## Lock-order follow-up

A follow-up audit found that group transfers may lock multiple resources in caller-supplied order. To prevent an inverse multi-resource lock order between a transfer and OwnAfter, OwnAfter now also holds the shared ownership-transfer mutex while acquiring its sorted prerequisite locks and the scope lock. This serializes dependency registration against TransferTo/TransferResourcesTo while preserving the established resource-to-scope order. Follow-up commit: 36a905952fd9aeb6c006c20681587f32430d7d9c.
