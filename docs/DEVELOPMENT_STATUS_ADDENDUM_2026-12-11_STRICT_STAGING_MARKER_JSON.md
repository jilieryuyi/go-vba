# Development status addendum — strict staging writer marker JSON

Date: 2026-12-11

## Change

The explicit stale staging writer lease cleanup path now parses marker JSON with a decoder configured with `DisallowUnknownFields`. It also requires the input to contain exactly one JSON value; concatenated JSON values and non-whitespace trailing bytes are rejected.

This supplements the existing semantic checks for version, PID, canonical root, token shape, and RFC3339Nano creation time.

## Regression coverage

Added cases proving cleanup rejects and preserves the marker bytes for:

- Unknown JSON fields.
- A second JSON value after the marker.
- Trailing non-JSON data.

## Commits

- `f58632feab1ca6b0ebe007f8e293a61632a34599` — strict decoder and single-value enforcement.
- `2e9534b877238532e6c3966df739b5d4bd65579a` — ambiguous JSON regression tests.
- `d6e126d477090d653ef754b96d02c5baf9a8e144` — simplify test cases.

## Validation

Not run in this session. No gofmt, build, unit-test, race, vet, Windows cross-compile, or Windows runtime pass is claimed.

## Remaining protocol hardening

The standard Go JSON decoder accepts duplicate object keys with last-value-wins semantics. If marker files are ever treated as hostile input across trust boundaries, add duplicate-key detection before decoding into the marker struct. This is separate from the unknown-field and trailing-data protections added here.
