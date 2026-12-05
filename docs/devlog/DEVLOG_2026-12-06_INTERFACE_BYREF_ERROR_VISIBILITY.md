# Interface ByRef write visibility after later runtime errors

## Scope

Lock down VBA-compatible ByRef alias semantics for interface-typed object variables when the callee performs a valid replacement and then raises a later runtime error.

## Regression

- Caller stores an instance of a class implementing an interface.
- A ByRef helper replaces the interface variable with another implementing class.
- The helper then triggers an unresolved procedure error.
- The call must report the runtime error while the caller retains the replacement reference.

## Compatibility invariant

Do not implement blanket transactional rollback for VBA ByRef variables. A later procedure error does not undo assignments that have already executed through an aliased ByRef parameter. Invalid typed assignments still fail before replacing the caller's reference.

## Verification

- Test commit: `06d05d73`.
- No local Go test execution was performed; CI verification is pending.
