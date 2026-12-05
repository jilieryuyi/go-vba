# Explicit AST indexed UDT aliases across three procedure frames

The existing explicit-index UDT array-field regression now passes the same caller-owned UDT variable to two ByRef parameters. Both references are forwarded through two procedures. The terminal procedure performs writes through explicit `ast.IndexExpression` lvalues rooted at each parameter's UDT array field. The caller verifies the final write through the second alias.

This complements the parsed-call nested multidimensional UDT alias test by covering the explicit AST LValue normalization path with duplicate aliases and multiple procedure frames.

Test commit: bea1cb6d. No local Go tests, gofmt, or vet were run.
