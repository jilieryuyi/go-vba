# Shared recursive UDT declaration-shape validation

## Change

Introduced `runtime.EqualUDTDeclarationShape` as the single implementation for comparing UDT element declaration shapes. The comparison is recursive and checks:

- UDT type name and declaration identity;
- exact field count and case-insensitive field names;
- each field's Variant kind;
- nested UDT declaration identities;
- Enum annotation presence, name, and identity;
- array field element declaration defaults, including nested UDT/Enum identities.

Scalar field values and array bounds are intentionally not compared: this is a declaration-shape check, not a data equality or storage-layout comparison.

The interpreter's existing Host-array UDT validation now delegates to this runtime helper. The public `HostArrayArgumentMetadata.ValidateValue` API also uses it, so adapters and interpreter preflight apply the same recursive declaration rules.

## Regression coverage

Added runtime tests for matching declarations with case-insensitive field names, missing/extra fields, wrong field subtypes, foreign nested UDT identities, and nested arrays of UDT values. Existing interpreter tests continue to cover Host parameter declaration validation.

## Validation status

GitHub Actions run 8765 reports failures for both Go 1.23 jobs. The GitHub job endpoint did not expose step details or logs, so the cause is unknown. Tests have not been run locally in this environment.
