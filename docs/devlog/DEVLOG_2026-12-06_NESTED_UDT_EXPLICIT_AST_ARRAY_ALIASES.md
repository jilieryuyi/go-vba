# Nested UDT field chain with multidimensional explicit AST aliases

The explicit AST array-field LValue regression now resolves a nested member chain: `Record.Payload.Values(1, 0)`. `Record.Payload` is a `LeafRecord`, and `LeafRecord.Values` is a two-dimensional fixed Long array with bounds `1 To 1` and `-1 To 0`.

The same outer Record is supplied to two ByRef parameters, forwarded through two procedures, and mutated through explicit `ast.IndexExpression` nodes rooted at each parameter's nested UDT field chain. The caller verifies the final write through the original nested path.

Commits: b71e61d2, 1727a991, d8e77d4f. No local Go tests, gofmt, or vet were run.
