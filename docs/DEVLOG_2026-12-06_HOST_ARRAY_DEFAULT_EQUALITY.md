# Host array element-default equality

## Change

Tightened `HostArrayArgumentMetadata.ValidateValue` so scalar element defaults must match in value as well as Variant subtype. For example, a metadata declaration with `Long(0)` no longer accepts an array whose element default is `Long(1)`.

Object and UDT defaults are excluded from generic `Variant.Equal`: object defaults are reference values, while UDT defaults are declaration-bearing composite values. Their identity checks remain in place. This avoids treating non-comparable Object/UDT Variants as invalid merely because the generic equality operation does not compare them.

## Regression coverage

Added a mismatch case for scalar defaults with equal subtype but different values. Existing tests continue to cover matching values, subtype mismatch, bounds mismatch, unallocated dynamic arrays, invalid metadata, and read-only behavior.

## Validation status

The push commit did not return a GitHub Actions run from the commit-runs endpoint. No CI result is available for this change; local tests were not executed in this environment.
