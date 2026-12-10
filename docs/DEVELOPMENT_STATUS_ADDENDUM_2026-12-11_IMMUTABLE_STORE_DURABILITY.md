# Development status addendum — immutable store durability

Date: 2026-12-11

## Implemented

Manifest and Host commit-evidence stores now expose structured durability capabilities. A new extended inspection API combines them with the existing Receipt Journal, Recovery Lease, and WAL diagnostics.

A shared directory-sync capability predicate prevents platform reporting drift across the immutable stores.

## Commits

- `1637f531e3b159e0087cb34abe73f068033af91b`
- `ce59f4decf7e04da9986e72c2c8801fd02cb0749`

## Validation

Not run in this session.

## Next

Separate configured, open/closed, and implementation-capability state. Add platform-specific assertions and execute gofmt, compile, unit, race, vet, and cross-platform builds.
