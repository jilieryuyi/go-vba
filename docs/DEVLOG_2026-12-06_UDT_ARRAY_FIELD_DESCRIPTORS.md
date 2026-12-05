# UDT array field semantic descriptors

Extended `UDTFieldResolution` with an optional `ArrayTypeDescriptor`. `ResolveUDTFieldPath` now retains both the resolved element type and the field's fixed/dynamic array contract by reusing `ResolveArrayTypeDescriptor`. Fixed arrays preserve rank and inclusive bounds; dynamic arrays retain rank zero until a later ReDim analysis. A field declared as an array cannot be traversed as an intermediate dotted field without an index.

Regression coverage includes a two-dimensional fixed `Long` array with default and explicit lower bounds, a dynamic `String` array, and rejection of an unindexed array intermediate. This is declaration-level semantic metadata only; array storage and indexing remain runtime responsibilities.

Go tests were not executed locally in this workflow. CI status is recorded separately and must not be interpreted as a passing test result.
