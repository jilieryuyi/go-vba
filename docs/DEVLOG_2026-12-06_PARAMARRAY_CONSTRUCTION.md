# Explicit ParamArray construction semantics

Separated ParamArray packing from the generic Variant Array constructor at the runtime API boundary. A ParamArray argument list is represented as a zero-based Variant array regardless of the caller's Option Base setting. The dedicated `runtime.ParamArray` constructor documents and enforces that contract by delegating to the zero-based constructor, retaining the Empty element default and defensive element cloning.

The interpreter's planned-argument binder now uses this constructor when it packs trailing arguments. This does not change the behavior of the VBA `Array()` function, whose lower bound follows the module's Option Base semantics.

Added a regression checking bounds 0 To N-1, Empty element default, and isolation from later mutation of the input slice.

Commits:
- `e0044be4` — add explicit runtime ParamArray constructor
- `3ed0877a` — use it in interpreter argument binding
- `87600c58` — add runtime regression

GitHub Actions remains unavailable before runner allocation (`runner_id=0`); no test pass is claimed.
