# Development status addendum — nested storage identity validation

Date: 2026-12-09

## P10-4.2: comparable identity validation

The proxy revision registry uses `map[any]*atomic.Uint64`. A top-level `reflect.Type.Comparable()` check is not sufficient for an identity struct containing interface fields: the outer struct can be comparable by type while a particular interface value contains a slice or map. Comparing such a value as a map key panics.

`EvaluationContext.attachProxyRevision` now calls `isComparableStorageIdentity`, which recursively checks dynamic values in interface fields and nested structs/arrays before registering a proxy identity. Non-comparable paths retain a private revision counter rather than entering the shared map.

### Regression coverage

- A `variableStoragePath` whose parent interface contains a slice is rejected.
- A deeply nested path whose parent contains a map is rejected.
- A nested path whose parent is a stable pointer is accepted and receives a shared revision counter.

### Scope and limitations

This closes a map-key panic hazard in the proxy revision registry. It does not prove that every adapter identity is globally unique, nor does it turn revision counters into value locks. Identity equality remains scoped to one EvaluationContext. Host identity callbacks and adapter-provided identity stability remain separate contracts.

## Next

Continue auditing the identity constructors for UDT fields, array elements, default-member cells, and external Host members. Ensure all constructors produce either a safely comparable identity or an explicit private-counter fallback, then add cross-constructor equivalence tests.
