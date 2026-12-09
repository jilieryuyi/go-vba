# Host typed object-array CAS conflict: failed Release retry

## Scope

Strengthen the Host typed object-array ownership regression so it covers a failed Automation Release while unwinding a version-conflicted staged replacement.

## Scenario

- The Class procedure stages a ByVal-owned Customer replacement into a Host typed object array.
- The versioned Host wrapper injects a concurrent replacement and rejects the stale CAS.
- The first Release of an owned Customer reference fails once; the invocation must preserve both the CAS conflict and cleanup failure.
- Class instance and EvaluationContext teardown must retry the retained cleanup obligation.

## Assertions

- The Host version conflict remains discoverable with errors.Is.
- The injected Release failure is also discoverable; it is not hidden by the primary CAS error.
- The Host transaction still acquires/releases one Lease, snapshots once, attempts one CAS, and performs no legacy write.
- Context teardown retries the failed Release, and final owned-reference acquisition/release counts balance after original Host arrays are released.

## Validation

The regression is committed but has not been executed in this environment. Do not interpret it as evidence that focused tests, the full suite, race detection, vet, or Windows Automation pass.
