# Interface ByRef / ByVal reference semantics — 2026-12-06

## Added regression test

Added `TestInterfaceTypedByRefAndByValArgumentsPreserveReferenceSemantics` to `internal/interpreter/class_interface_property_test.go`.

The fixture defines an empty interface contract, two concrete classes implementing it, and a service class whose methods accept interface-typed parameters.

The test checks three cases:

1. **ByRef reassignment** — `ReplaceByRef` executes `Set target = replacement`. The caller's interface variable must now reference the replacement concrete instance.
2. **ByVal reassignment** — `ReplaceByVal` performs the same local reassignment, but the caller's interface variable must retain its original instance.
3. **ByVal identity preservation** — `Echo` returns the interface value received by value. The returned object must be the exact same concrete instance, not a clone or a lost interface view.

The implementation reuses the existing l-value cell binding for ByRef and evaluated Variant binding for ByVal; no runtime behavior was changed in this test-only batch.

## Commit

- `49acf8cb` — test: verify interface ByRef and ByVal reference semantics.

## Verification

CI run `47551296910` reported both Go 1.23 jobs failed. The jobs endpoint returned no step list and no per-job logs URL, so the cause cannot be diagnosed from the available result. Failed jobs were re-run. No local Go test execution is claimed; verification remains pending.

## Next

Extend this to interface-valued object properties passed ByRef, and check that assignment type validation rejects an object that does not implement the declared interface without mutating the caller variable.
