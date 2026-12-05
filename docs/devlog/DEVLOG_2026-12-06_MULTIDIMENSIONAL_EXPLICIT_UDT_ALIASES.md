# Multidimensional explicit UDT array-field alias forwarding

Expanded the direct AST LValue regression to use a two-dimensional fixed UDT array field with bounds `1 To 1` and `-1 To 0`. The caller passes the same UDT instance to two ByRef parameters through two forwarding procedures. The terminal procedure performs writes to `target.Values(1, 0)` and `other.Values(1, 0)` using explicit `ast.IndexExpression` nodes. The caller reads the same element and expects the second write to be visible.

This test now joins multidimensional bounds, explicit AST indexing, UDT array-field LValues, duplicate ByRef aliases, and multi-frame forwarding.

Commits: b71e61d2 and 1727a991. No local Go tests, gofmt, or vet were run.
