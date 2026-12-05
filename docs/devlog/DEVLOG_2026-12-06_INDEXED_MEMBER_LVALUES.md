# Explicit indexed-member lvalue resolution

`resolveLValue` previously supported explicit `IndexExpression` only when its target was a bare identifier. This was narrower than the existing `CallExpression` indexed-member path, which already knows how to resolve module members, nested UDT fields, and array storage cells.

The IndexExpression branch now validates its target and subscripts, converts the node into the equivalent indexed CallExpression representation, and delegates to the established resolver. This avoids duplicating member access, array element proxy, and ByRef write-back behavior.

A regression test registers a UDT containing a fixed Long array field, resolves an explicit member-targeted index expression, writes through its lvalue proxy, and verifies that evaluation reads the updated element.

No local Go test, gofmt, or vet execution was performed. Actions run `47580422742` was queued when checked; its result remains pending.
