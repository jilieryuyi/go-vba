# Development status — omitted property index default parity

Date: 2026-12-09

## Implementation

Updated `externalPropertySetterIndexArguments` to validate default-value parity when a Property Get index argument is explicitly omitted and mapped to a Property Let/Set index slot.

When the source getter and target setter differ in either:
- whether a default value is present; or
- the actual default value,

the mapping now returns `ErrUnsupportedArgument` rather than silently allowing the setter to apply a different default. This check is limited to Missing arguments; explicitly supplied values are unaffected.

The implementation uses `reflect.DeepEqual`, already imported by `external_registry.go`.

## Regression coverage

Added tests for:
- Different getter/setter defaults (for example, `"en"` versus `"fr"`).
- Default metadata present on only one accessor.
- Existing matching-default Optional/Missing behavior remains covered.

## Commits

- `9032286bcf1a8ffb7364956e4864fdb22ef66f5e` — validate omitted property index defaults.
- `65ebadac9f3f89c1c2c1211c548db79a85aeaa15` — add default-parity regression tests.

## Validation

The GitHub Actions runner has repeatedly failed before producing job steps. No compile/test success is claimed. The next validation pass must run gofmt and the focused interpreter tests, then the complete Go suite and Windows native Automation tests on functioning runners.
