# ReDim bounds from lexical constants

Extended ReDim bound resolution to use the existing semantic constant evaluator rather than a separate literal-only path. The module-level helper now resolves names in the declaring module scope, while `ResolveReDimBoundsInScope` accepts an explicit lexical scope for procedure-local constant declarations. This enables constant identifiers and the evaluator's supported constant-expression forms without treating runtime variables or side-effecting expressions as compile-time values.

The module's `Option Base` remains the default for omitted lower bounds. Explicit lower and upper expressions must evaluate to integer constants; non-integer constants and non-constant expressions are rejected. The resulting bounds still pass through `ArrayTypeDescriptor.Validate`, preserving lower/upper and rank invariants.

Regression coverage adds a named lower and upper constant. Existing invalid-expression and Option Base coverage remains in place.

Commits:
- `31fa230b` — implementation
- `26b53d8d` — regression test

Go tests were not run locally. GitHub Actions has continued to report runner/setup failures on recent commits; this change has no successful CI result yet.
