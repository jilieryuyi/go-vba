# 2026-12-06 — Property Get ByRef write-back on accessor failure

## Regression coverage

Added `TestIndexedPropertyGetByRefWritebackSurvivesAccessorError` to the indexed Property Get ByRef suite.

The accessor mutates its ByRef index argument and then raises an unresolved-identifier error. The test verifies that:

- the property evaluation reports the accessor error;
- the mutation already made through the ByRef alias remains visible to the caller;
- execution depth and procedure call-stack state are restored after the failed accessor.

## Semantic boundary

A runtime error later in a procedure does not transactionally roll back writes already performed through a ByRef alias. This applies to indexed Property Get accessors as it does to ordinary procedure calls and Property Let/Set accessors. Binding/preflight failures remain a separate case: they must fail before the accessor begins executing.

## Validation

The regression test is committed but has not yet been executed in this environment. The most recent Actions failures have occurred before runner allocation; inspect job runner IDs and step counts before attributing a failure to source code.
