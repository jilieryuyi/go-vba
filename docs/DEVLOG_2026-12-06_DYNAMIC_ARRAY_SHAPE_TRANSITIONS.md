# Dynamic array ReDim and Erase shape transitions

Added immutable semantic shape transitions on `ArrayTypeDescriptor`: `ReDim(bounds, preserve)` validates dynamic-array resizing and returns a new descriptor, while `Erase()` resets dynamic arrays to the unallocated rank-zero shape and retains fixed-array declaration bounds. `Preserve` requires an already allocated shape, retains rank and all lower bounds, and permits only the upper bound of the final dimension to change. Fixed arrays reject ReDim.

Regression tests cover initial allocation, a valid last-dimension expansion, rejection of non-final bound changes and rank changes under Preserve, rejection of Preserve before allocation, immutable source descriptors, dynamic Erase, and fixed-array Erase/ReDim behavior. Bounds are supplied as evaluated integer values; expression evaluation, storage movement, and runtime errors remain outside this metadata layer.

Go tests were not executed locally. CI verification is still pending.
