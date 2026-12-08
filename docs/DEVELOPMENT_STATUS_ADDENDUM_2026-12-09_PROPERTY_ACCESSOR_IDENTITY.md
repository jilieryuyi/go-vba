# Development status — Property accessor identity validation

Date: 2026-12-09

## Implementation

Updated `internal/interpreter/external_registry.go` so `externalPropertySetterIndexArguments` validates accessor identity before binding any source arguments:

- The read descriptor must be a `MemberProperty` with `InvokePropertyGet`.
- The write descriptor must be a `MemberProperty` with `InvokePropertyPut` or `InvokePropertyPutRef`.
- When both type-library descriptors carry a DISPID, the values must match. This prevents accidentally pairing unrelated properties that happen to have compatible parameter counts.

The existing positional mapping remains unchanged: visible getter index slots map to setter index slots by declaration order, not by parameter spelling. Hidden LCID/retval slots remain excluded.

## Regression coverage

Extended `internal/interpreter/external_property_accessor_mapping_test.go` with cases for invalid accessor kinds and mismatched DISPIDs, in addition to the earlier name-difference, Optional/Missing, and ParamArray-shape tests.

## Commits

- `61dea27b9d75bd6c81a22416a7e318e25a047a5d` — validate property accessor identity.
- `3b5eb7f98f63756fa45b00e666063ab77e2d7932` — reject mismatched property accessors in regression tests.

## Validation

No successful Go runner output is available yet. Do not claim gofmt, compilation, focused tests, full tests, race, vet, or Windows native Automation passed until a functioning runner reports results.
