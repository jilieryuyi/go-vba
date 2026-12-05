# ReDim target and bound resolution

Added semantic resolution for ReDim statements before runtime execution. `ProjectScopes.ResolveReDimTarget` looks up a simple array variable in the supplied lexical scope, resolves its declared element type and array metadata in the owning module, and rejects undeclared names, non-variable declarations, non-array variables, and fixed arrays. Supplying a procedure scope allows lexical lookup to find procedure-local declarations; module scope handles module-level variables.

Added `ProjectScopes.ResolveReDimBounds` to translate ReDim dimension clauses into inclusive lower/upper pairs. Omitted lower bounds use the declaring module's Option Base; explicit lower bounds and upper bounds are currently required to be compile-time integer expressions. The resulting bounds can be passed to `ArrayTypeDescriptor.ReDim` for Preserve validation and immutable shape transition.

Tests cover dynamic target lookup, Option Base, explicit negative lower bounds, successful composition with ReDim, and invalid targets/bounds. Runtime-dependent expressions and qualified/property-backed array targets remain execution/semantic follow-up work.

Go tests were not executed locally. CI verification is pending.
