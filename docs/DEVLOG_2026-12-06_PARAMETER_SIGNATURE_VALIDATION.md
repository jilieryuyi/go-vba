# Procedure parameter signature validation — 2026-12-06

## Runtime validation hardening

Updated `internal/interpreter/argument_parameter_validation.go`:

- Reject duplicate parameter names case-insensitively. VBA identifiers are case-insensitive, so declarations such as `value` and `VALUE` cannot be distinct bindable slots.
- Reject a ParamArray parameter carrying a default expression. ParamArray is a variadic terminal parameter, not an Optional/defaulted slot.

Added regression tests in `internal/interpreter/argument_parameter_validation_test.go` for duplicate required names, duplicate Optional names, and a defaulted ParamArray declaration.

## Commits

- `fee97664` — production validation.
- `47081c9e` — regression tests.

## Verification

Actions run `47544188358` completed with both Go 1.23 jobs marked failed. The jobs expose `steps: null` and `logs_url: null`, so there is no actionable test output and no basis to attribute the failure to this patch. No local Go toolchain was available in this session. The change is committed but remains unverified by execution.
