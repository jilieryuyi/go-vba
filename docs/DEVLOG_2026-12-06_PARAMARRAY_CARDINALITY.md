# Empty and single-element ParamArray binding

Added interpreter binding regression tests for the two boundary cardinalities:

- Zero trailing arguments: the ParamArray slot is present and contains an allocated Array Variant with zero elements. The current runtime represents this as the empty bounds `0 To -1`.
- One trailing argument: the ParamArray is a one-element array with bounds `0 To 0`, and the value is available at subscript zero.

Both tests use caller `Option Base 1`, confirming that ParamArray indexing remains zero-based at the interpreter binding layer rather than only in the standalone runtime constructor test.

This is intentionally a binding-level test: it exercises argument planning and execution together without assuming any unsupported syntax for forwarding an array variable into another ParamArray.

Commit:
- `b458f765` — cover empty and single-element ParamArray calls.

GitHub Actions has not allocated a runner (`runner_id=0`, `steps=0`); no test execution result is claimed.
