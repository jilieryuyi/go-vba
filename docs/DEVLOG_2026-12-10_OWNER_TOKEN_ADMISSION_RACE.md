# Development log — owner-token retain admission race

Date: 2026-12-10

## Change

Refined the in-flight retain reservation introduced in the previous batch to preserve the established teardown contract.

A retain callback that began before `CloseAdmission` is now counted as in flight, so the token's `Done` channel cannot signal drain prematurely. However, a lease returned after admission closes is not published as a successful owned reference:

- the reservation is atomically converted to a tracked active lease;
- the retain operation returns `ErrObjectReferenceOwnerClosed` together with that lease;
- the clone transaction rolls the lease back through the token wrapper;
- a failed rollback remains active and visible until its retry succeeds.

This avoids both failure modes: the owner cannot finish teardown while a callback is outstanding, and a late Host acquisition cannot escape into a closing Environment.

The same reservation helper is used for token-aware Host owners and legacy `ObjectReferenceOwner` implementations. A callback that returns no lease or panics cancels its reservation.

## Regression coverage

- Updated `TestCloneOwnedObjectReferencesForRollsBackLeaseWhenAdmissionClosesDuringRetain` to expect one in-flight reservation.
- Added `TestOwnerTokenWaitsForInFlightRetainAcrossAdmissionClose`, which proves `Done` remains open while the callback is blocked, then verifies late acquisition is rejected and released exactly once.
- Existing partial-retain tests verify failed rollback stays counted by the owner token until retry.

## Commits

- `68c7d738` — reject retains completed after owner close.
- `500c9db0` — fix empty finish result.
- `d6522be4` — preserve late-retain rollback.
- `e56b9724` — update in-flight admission test.
- `bb4fb1be` — verify late retain rollback.
- `0c92fb15` — document reservation lifecycle.
- `f8ac1503` — simplify in-flight regression.

## Validation

No local Go test, race, vet, or gofmt result is claimed. The changes await a successful CI run.

## Next

Verify all Environment clone call sites execute under the intended dispatch/operation admission boundary. Then decide whether Environment.Close needs to observe the token's `Done` channel directly or whether its existing lifecycle locks already guarantee that no retain callback remains in flight.


## Follow-up — Environment close must count in-flight work

A second-order gap was found after adding retain reservations: `ObjectReferenceOwnerToken.Status` reported only fully active leases, even though `CloseAdmission` and `Done` correctly included in-flight reservations. Environment.Close consults Status before declaring cleanup complete, so it could otherwise overlook a retain callback started through a token-aware integration outside the Environment dispatch wrapper.

- `Status` now reports the total outstanding count: active leases plus in-flight retain callbacks.
- Added `TestEnvironmentCloseWaitsForOwnerTokenRetainInFlight`. It starts a direct clone using the Environment's receiving token, blocks the Host callback, closes the Environment, verifies cleanup remains pending, then resumes the callback and verifies the late lease is rolled back before a second Close completes.
- This makes Environment's final cleanup decision consistent with the token's admission and drain accounting.
- Commits: `d49772fc`, `f258aeed`, `9b04c9cc`, `0df5704c`, `78e4fc5f`.
