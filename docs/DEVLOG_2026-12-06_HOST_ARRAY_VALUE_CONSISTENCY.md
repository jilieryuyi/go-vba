# Host array value and metadata consistency contract

Expanded the public Host array API so adapters can validate a value against the declaration snapshot they expose.

## API changes

- `HostArrayArgumentMetadata.ValidateValue(value)` validates metadata first, then checks that the supplied value is an array with exactly the declared inclusive bounds and element subtype/declaration identity.
- The check is read-only and does not acquire locks or provide concurrency control; adapters still need to use their lease/version contract when storage can change concurrently.
- Added `UnallocatedArrayWithDefault` to the public API so adapters can represent an unallocated typed dynamic array without importing internal runtime packages.

## Regression coverage

- Matching allocated arrays are accepted.
- Non-array values are rejected.
- Bounds drift is rejected.
- Element subtype drift is rejected.
- Matching unallocated dynamic arrays are accepted.

## CI

GitHub Actions run 8753 completed with failure in both Go 1.23 test and Windows native Automation jobs. The jobs endpoint returned no steps or logs, so the cause is unknown and these tests are not confirmed passing.
