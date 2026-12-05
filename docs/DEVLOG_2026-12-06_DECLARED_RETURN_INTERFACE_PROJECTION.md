# Declared interface projection for Automation return values — 2026-12-06

## Runtime change

Updated `internal/interpreter/external_registry.go` so successful external method and Property Get dispatch results pass through a declared-return-type projection step.

When a member declares an unqualified return type that is registered in the current Type Library context as an Automation interface or dispatch interface, and the host returns an object reference, GoVBA now calls `QueryExternalInterface` for that declared type. This verifies the host's advertised interface support and returns a typed external interface view. Scalar values, `Nothing`, unregistered return types, non-interface Type Library types, and explicitly library-qualified return types retain their previous behavior.

The explicit cross-library case is intentionally conservative: the current external type index is keyed by normalized type name and does not yet resolve a return type against its `ReturnTypeLibrary` identity. The runtime therefore does not guess across libraries.

## Regression coverage

Added `internal/interpreter/external_return_interface_projection_test.go`.

- `IWidget.GetChild` declares an `IChild` return type while the host returns an opaque concrete child object.
- VBA assigns the result to an object variable and invokes `child.Ping()`; dispatch must use the registered `IChild` metadata.
- `IWidget.GetOptionalChild` declares the same interface return type but returns `Nothing`; the value remains `Nothing` and can be tested with `Is Nothing`.

## Verification

GitHub Actions runner allocation has not been reliable in this environment. The new test has not been compiled or executed here; no passing test claim is made.
