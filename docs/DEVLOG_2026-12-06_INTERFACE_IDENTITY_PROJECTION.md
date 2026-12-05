# Concrete class identity across interface views — 2026-12-06

## Runtime correction

A typed interface view changes the static VBA contract while retaining the same concrete object. The view already forwarded the concrete class name and object identity used by `Is`, but it did not expose `VBATypeIdentity()`. As a result, an object could be assigned to an interface-typed variable and then rejected when assigned back to a variable declared with its concrete class type: the identity check saw the wrapper rather than the underlying class.

Updated both interface view implementations:

- `classInterfaceView.VBATypeIdentity()` delegates to the wrapped `classInstance`.
- `externalInterfaceView.VBATypeIdentity()` delegates to the wrapped host object when it exposes that identity contract; otherwise it returns an empty identity, so identity-bound declarations continue to reject unverifiable host objects.

This keeps interface projection from erasing concrete type identity and does not invent identity for opaque host objects.

## Regression coverage

Added `internal/interpreter/class_interface_identity_projection_test.go`.

`TestInterfaceViewPreservesConcreteClassIdentityForAssignment` creates a class implementing an interface, assigns the instance to an interface-typed variable, then assigns that interface view back to a concrete-class-typed variable. It checks that the concrete identity is preserved.

## Commits

- `bcef4d71` — preserve concrete identity through class interface views.
- `caeaeb52` — forward host type identity through external interface views.
- `2aa71747` — add concrete identity projection regression test.

## Verification

GitHub Actions run `47551858368` failed before either job started. Both jobs report `runner_id: 0`, empty runner names, and zero steps. No compiler or test process ran. This is not a source-level test failure and does not verify the regression. No local Go test execution is claimed.

## Next implementation target

Continue checking identity-preserving conversions across `Set`, ByRef argument cells, arrays, and host adapter boundaries. In particular, test that an interface view round-trips through an object array and that `Nothing` remains assignable without manufacturing a concrete identity.
