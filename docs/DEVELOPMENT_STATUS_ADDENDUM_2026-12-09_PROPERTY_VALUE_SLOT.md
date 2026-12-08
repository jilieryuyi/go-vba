# Development status — Property Put/PutRef value-slot validation

Date: 2026-12-09

## Implementation

Hardened `externalPropertyValueParameter`, the shared validation gate used before dispatching external Property Let/Set assignments.

It now rejects:
- a missing setter descriptor;
- a descriptor that is not a property member;
- an invocation kind other than Property Put or Property PutRef;
- a setter with no visible assigned-value parameter;
- a final assigned-value slot marked ParamArray;
- an assigned-value slot marked Optional or carrying a default;
- an output-only assigned-value slot.

Input and input/output value slots remain accepted. The checks are deliberately scoped to the final visible value slot; index parameters retain their independent binding rules.

## Regression coverage

Added `external_property_value_parameter_test.go` for:
- valid Property Put and Property PutRef value slots;
- Optional and defaulted value slots;
- output-only value slots;
- ParamArray value slots;
- wrong member/invocation kinds;
- nil descriptors and missing visible value slots.

## Commits

- `7527c78c30655bb68f5fdc07c5c7f2ab2b707589` — validate setter value parameter metadata.
- `36d36d90897727c2cc5d424e753d4c8425dd016d` — add regression tests.

## Validation

These changes have been committed to the default branch. No local Go test execution or successful CI run has been observed in this work unit; compilation and behavior remain to be confirmed by a functioning Go runner. Do not interpret prior Actions failures with empty step lists as test failures or successes.
