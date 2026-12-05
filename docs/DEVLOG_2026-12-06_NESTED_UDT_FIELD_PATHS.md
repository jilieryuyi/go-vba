# Nested UDT field-path resolution

Added `ProjectScopes.ResolveUDTFieldPath(moduleName, typeName, fields...)` and `UDTFieldResolution`. The API resolves each field against its owning UDT declaration, then resolves the field's declared type in the declaring module context. This supports finite nested paths across UDT boundaries and reports invalid intermediate fields or unresolved field types with `ErrInvalidUDTFieldPath`. It remains semantic metadata only; it does not allocate or mutate runtime UDT values.

Regression tests cover a three-level `Order.Buyer.Home.PostalCode` path ending in `Long`, plus rejection when a scalar field is used as an intermediate object. Repeated UDT types are permitted in finite paths; recursive-type cycle validation belongs to declaration-graph analysis rather than rejecting a valid finite access path.

Go tests were not run locally. CI status should be checked for the latest commits.
