# Explicit array-index expression execution

The interpreter's generic expression evaluator previously handled identifiers, calls, and members but had no branch for the AST's explicit `IndexExpression` node. Array indexing in parsed VBA source is commonly represented through call syntax, so the gap was easy to miss; callers constructing AST directly could not evaluate this node.

Added explicit evaluation: evaluate the target once, evaluate each subscript once, convert each to VBA Long using the runtime conversion path, then delegate rank and bounds validation to `Variant.ArrayAt`. The implementation does not duplicate array storage or coordinate mapping logic.

Tests cover multidimensional arrays with non-zero and negative lower bounds, runtime-resolved index variables, exactly-once evaluation, missing target/index, nil index, rank mismatch, and out-of-bounds access.

No local Go test, gofmt, or vet execution was performed. GitHub Actions run `47580178999` was queued at the time of documentation; its result must be checked before claiming CI verification.
