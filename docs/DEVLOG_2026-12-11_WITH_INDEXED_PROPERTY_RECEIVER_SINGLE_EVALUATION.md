# With indexed Property Get receiver single evaluation

## Regression

Added `TestWithIndexedPropertyReceiverEvaluatesIndexAndGetterExactlyOnce` to `internal/interpreter/with_statement_test.go`.

The integration test constructs real VBA class modules with an indexed `Property Get Item(index)` and matching `Property Set`. The With receiver is `holder.Item(NextWithIndex())`. Independent built-in probes count evaluation of the index expression and execution of the getter body.

Assertions require:
- the index-producing expression to run exactly once;
- the indexed Property Get body to run exactly once;
- the captured object's member to remain writable through the With body;
- With, cell, execution, and call scopes to be balanced afterward.

This extends existing With receiver identity and ownership coverage with explicit side-effect ordering evidence at the indexed-property boundary.

## Validation

The test is committed, but no local Go execution is available in this session. GitHub Actions results must be inspected before claiming it passes.

## Next

Extend the same single-evaluation contract to default-property receivers and nested indexed/default-property chains, then validate ownership and error-unwind behavior together.
