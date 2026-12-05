# Nested UDT array field declaration bounds

## Change

Extended `runtime.EqualUDTDeclarationShape` so array-valued UDT fields compare their declared dimensions and inclusive bounds in addition to recursively comparing element declaration defaults.

This distinguishes:
- unallocated dynamic array fields from allocated array fields;
- arrays with different ranks;
- arrays with the same rank but different lower or upper bounds.

Two unallocated dynamic arrays remain shape-compatible when their element declaration defaults match. Runtime element data is not compared here; this helper validates declaration shape. Actual element compatibility remains enforced by typed array writes and `ReDim Preserve` coercion.

## Regression coverage

Added coverage for nested UDT array fields with:
- matching bounds and nested UDT identity;
- mismatched lower/upper bounds;
- mismatched rank.

Existing `ReDim Preserve` tests cover recursive coercion and atomic rejection of foreign nested UDT identities and invalid nested scalar values.

## Validation status

GitHub Actions run 8769 reports failures for both Go 1.23 jobs. The job endpoint exposes no step details or logs, so the cause is unknown. No local test execution is available in this environment.
