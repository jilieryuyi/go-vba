# Indexed UDT array field paths

Added `ProjectScopes.ResolveUDTArrayFieldPath` to resolve an array field access followed by nested UDT members, such as `Order.Products(2).Code`. The API checks that an index is supplied, verifies the index count for fixed-rank arrays, and checks literal integer indices against statically known inclusive bounds. Non-constant index expressions remain unevaluated for runtime handling. Once the array element type is known to be a UDT, nested fields are resolved in the element type's declaring module.

The regression test covers successful nested field resolution, an out-of-range constant index, an incorrect index count, and a missing index. This remains semantic analysis only: it does not evaluate index expressions or access runtime array storage.

Go tests were not executed locally; CI verification remains pending.
