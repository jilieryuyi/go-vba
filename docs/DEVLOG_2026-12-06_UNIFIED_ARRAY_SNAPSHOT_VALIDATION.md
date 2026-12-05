# Unified Host array snapshot validation

## Change

Added `runtime.ArrayArgumentMetadata.ValidateValue` as the shared, read-only validator for an array value and its metadata snapshot. It checks metadata validity, array kind, exact outer bounds, recursive element declaration shape, declared Enum/UDT identity, and scalar element-default equality.

The public `HostArrayArgumentMetadata.ValidateValue` API now delegates to this runtime method. Interpreter Host-array preflight uses the same validator rather than a shallower comparison, and transactional `StageArray` validates the value/metadata pair before handing it to the adapter.

This closes a consistency gap where public validation checked nested UDT array fields recursively but interpreter snapshot validation did not. It also prevents malformed value/metadata pairs from crossing the transaction staging boundary.

## Regression coverage

Added tests for:
- scalar element-default mismatch;
- nested UDT array-field bounds drift;
- acceptance of UDT values whose field data differs while their declaration shape matches;
- interpreter rejection of a Host snapshot whose nested UDT array bounds differ from metadata.

## Validation status

GitHub Actions run 8779 reports failures for both Go 1.23 jobs. The job endpoint exposes no step details or logs, so the cause cannot be determined. Tests were not executed locally in this environment.
