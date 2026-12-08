# Property Get/Set nested Optional ByRef forwarding

Date: 2026-12-08

## Change

Added:
- `internal/interpreter/property_get_optional_byref_nested_forwarding_test.go`
- `internal/interpreter/property_set_optional_byref_nested_forwarding_test.go`

Both tests forward an Optional Variant ByRef index parameter to a nested ByRef procedure. They distinguish omitted defaults (callee-local storage) from explicitly supplied caller variables (true ByRef aliasing), and assert interpreter frame cleanup.

Commits:
- Get: `ab94d7a8ca9484e01f3a59f198875d33b6b0f114`
- Set: `55f0f2934a73f6f81a5791811fa5c629004ce1f3`

Together with the Property Let test from `4e575b2b0d8e4e69a07b523dde5cdc8c8f155e5c`, all three accessor kinds now have nested-forwarding coverage.

## Validation

Not compiled or executed. GitHub Actions has continued to report failure with both jobs exposing `steps: null` and no logs; this indicates no observable test execution and must not be interpreted as a source failure or a pass.

## Next

Investigate default-expression evaluation scope and side-effect order, then extend nested error-path cleanup coverage.
