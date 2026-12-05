# Interface ByRef invalid replacement

## Scope

Cover the failure boundary for an interface-typed ByRef parameter when the callee attempts to replace it with an object whose concrete class does not implement the declared interface.

## Regression

- Register one interface, one implementing class, and one unrelated class.
- Initialize a caller variable with the implementing class.
- Pass the variable ByRef to a procedure whose body attempts to assign a new unrelated object.
- Require the call to fail and verify the caller still references the original implementing object.

## Compatibility invariant

A failed typed-object assignment must not publish an invalid reference through a ByRef cell. This test complements scalar interface-variable assignment rejection and valid ByRef/ByVal identity coverage.

## Verification

- Test commit: `1b0e46b1`.
- No local Go test execution was available in this session.
- CI result must be inspected for actionable runner steps/logs; a run marked failed without a runner or test steps is infrastructure-blocked, not evidence of a source test failure.
