# Declared interface projection for Automation return values — 2026-12-06

## Runtime change

Updated `internal/interpreter/external_registry.go` so successful external method and Property Get dispatch results pass through a declared-return-type projection step.

When a member declares an unqualified return type that is registered in the current Type Library context as an Automation interface or dispatch interface, and the host returns an object reference, GoVBA now calls `QueryExternalInterface` for that declared type. This verifies the host's advertised interface support and returns a typed external interface view. Scalar values, `Nothing`, unregistered return types, non-interface Type Library types, and explicitly library-qualified return types retain their previous behavior.

The explicit cross-library case is intentionally conservative: the current external type index is keyed by normalized type name and does not yet resolve a return type against its `ReturnTypeLibrary` identity. The runtime therefore does not guess across libraries.

## Regression coverage

Added `internal/interpreter/external_return_interface_projection_test.go`; expanded it to cover both Method and Property Get return paths.

- `IWidget.GetChild` declares an `IChild` return type while the host returns an opaque concrete child object.
- VBA assigns the result to an object variable and invokes `child.Ping()`; dispatch must use the registered `IChild` metadata.
- `IWidget.GetOptionalChild` declares the same interface return type but returns `Nothing`; the value remains `Nothing` and can be tested with `Is Nothing`.
- `IWidget.Child` and `IWidget.OptionalChild` exercise the same contract through actual Property Get accessors: the returned child dispatches through `IChild`, while a `Nothing` result remains `Nothing`.

## Verification

GitHub Actions runner allocation has not been reliable in this environment. The new test has not been compiled or executed here; no passing test claim is made.


## Follow-up regression coverage

- Extended the end-to-end test to verify declared interface projection for Property Get results, not only method results.
- A returned child object is assigned from `widget.Child` and successfully dispatched through `IChild.Ping`; `widget.OptionalChild` returns `Nothing` and remains comparable with `Is Nothing`.
- Test commit: `e81848a9`.
- Verification remains pending until a GitHub Actions runner starts or a local Go test run is available.


## Invalid host return rejection

- Extended the return-projection integration test with a host child object that does not advertise the declared `IChild` interface.
- The VBA assignment from `widget.GetInvalidChild()` must fail with `ErrInvalidInterfaceImplementation`; the runtime must not silently expose the concrete object under an interface type it does not implement.
- Test commit: `f6f57de5`.
- Verification remains pending; this change has not been compiled or executed in a Go test run.


## Property Get invalid-return rejection

- Added a negative Property Get case: `widget.InvalidChild` returns a host object that does not advertise the declared `IChild` interface.
- Assignment must fail with `ErrInvalidInterfaceImplementation`, matching the existing invalid method-return contract. This closes the negative path for both external method returns and Property Get returns.
- Test commit: `8a58a335`.
- Verification pending; no local Go test execution is claimed.
