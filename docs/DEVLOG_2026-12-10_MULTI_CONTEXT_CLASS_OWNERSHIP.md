# Multiple receiving Contexts and foreign Class owner leases — 2026-12-10

## Change

Added `TestMultipleReceivingContextsReleaseForeignClassOwnershipIndependently` to exercise the cross-project Class owner policy with two distinct receiving EvaluationContexts.

The regression verifies the lifecycle sequence:

1. Two receiving Environments independently retain the same declaring-Context Class instance.
2. The declaring Context's Close returns `ErrForeignClassOwnerReferences` and leaves the instance alive.
3. Closing the first receiver removes only its own owner pin.
4. A second declaring Close remains blocked while the other receiver still owns the object.
5. Closing the second receiver removes the final pin, after which declaring Context Close succeeds.

This proves that the registry tracks receiver identity rather than treating all foreign references as one global boolean or one unqualified reference count.

## Scope

This is regression coverage for the already implemented owner-aware lease path. It does not change the selected policy: foreign owners pin declaring runtime state, and Close is retryable after the receivers release their references.

## Validation

The test was committed, but no new GitHub Actions run was returned for the test commit at the time of recording. The previous CI runs have missing step/log details, so this change is not reported as locally or remotely test-passing.
