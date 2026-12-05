# Shared array subscript evaluation

The interpreter had two implementations for array subscripts: one for parser-produced `CallExpression` nodes and one for explicit `IndexExpression` nodes. Both evaluated each expression and converted its result to VBA Long, but error wrapping and maintenance could drift.

The new `evaluateArrayIndexExpressions` helper owns evaluation-once semantics, nil-node rejection, Long conversion, and one-based subscript error context. The CallExpression path retains its positional-only argument validation and delegates the expression values to the helper. The explicit IndexExpression evaluator delegates directly.

Tests cover signed index values, exactly-once callback invocation, nil subscript rejection, and failed numeric conversion.

The same development pass audited runtime `ReDim Preserve`: the implementation already enforces fixed rank/lower bounds and only permits the final upper bound to change; it copies overlapping row-major regions and applies declared element coercion. Existing tests cover these rules, so no duplicate implementation was introduced.

No local Go test, gofmt, or vet execution was performed.
