# Development status addendum — duplicate staging marker JSON keys

Date: 2026-12-11

## Change

Stale writer lease marker validation now performs a token-level JSON traversal before decoding the marker struct. It rejects duplicate object keys at every nesting level. This closes the remaining ambiguity where Go's standard JSON decoder accepts duplicate keys and applies last-value-wins behavior.

The existing strict checks remain in place:

- Unknown fields are rejected.
- Exactly one JSON value is accepted.
- Trailing non-whitespace data is rejected.
- Marker version, PID, canonical root, token format, and timestamp are validated.
- Any validation failure leaves the marker untouched.

## Regression coverage

Added tests for duplicate root keys, duplicate marker fields, duplicate nested keys, duplicate keys inside array objects, malformed JSON, and multiple values. Cleanup-level tests verify that duplicate-key marker bytes remain unchanged.

## Commits

- `a16266122af0577ed447ae9f015645ce77e20bea` — duplicate-key validation.
- `fa9662c7fe08ae5cf5bec4fd58bb7499f9f58af0` — initial duplicate-key tests.
- `6b00d07e0208abfe0dcd623bf27045448541c2f0` — corrected duplicate-token fixture.
- `cf8b9d913c56e7a635e635e3d47e5e898f00a159` — recursive parser regression coverage.

## Validation

No local Go toolchain execution was available in this session. Formatting, compilation, unit tests, race tests, vet, and Windows runtime tests remain unverified. Do not treat the commits as a passing CI result.

## Follow-up

The next engineering pass should focus on validating the writer lease lifecycle under process interruption and concurrent recovery, then resume VBA runtime compatibility work. Avoid adding more marker-schema complexity without a concrete threat model.
