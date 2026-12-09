# Host typed object-array CAS conflict ownership regression

## Scope

Add an interpreter-level regression for the ownership cleanup path when a Class procedure stages a replacement object in a Host-backed typed object array and the Host rejects publication with a version conflict.

## Scenario

- Register the project-qualified VBA class `Customer`.
- Initialize a Host-owned typed object array with an object that supports `CloneAutomationObjectReference` and `Close`.
- Pass the same Host array through two ByRef aliases, with the versioned CAS capability on the second wrapper.
- Pass a second owned Customer object ByVal and stage it into the first array slot.
- Make the Host CAS boundary publish an independent external replacement and return `ErrHostArrayVersionConflict`.

## Assertions

- The conflict is propagated; no legacy write is attempted.
- The shared Host location is leased and snapshotted once and CAS is attempted once.
- After Class instance and EvaluationContext teardown, and after releasing the original Host-owned arrays, every acquired owned Customer reference has exactly one successful Release.
- The regression specifically detects leaked temporary references retained while staging a replacement that never became Host storage.

## Validation

The test is committed but has not been executed in this environment. Do not interpret this regression as evidence that the implementation currently passes.
