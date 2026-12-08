# Optional ByRef Variant Missing state in Property Set

Date: 2026-12-08

## Change

Added `internal/interpreter/property_set_optional_byref_variant_missing_test.go`.

The test covers an Optional Variant ByRef index parameter in a Property Set accessor. It distinguishes:

- omitted index and named omission placeholder: `IsMissing(index)` is True;
- explicit Empty and explicit Nothing: `IsMissing(index)` is False.

Together with the Property Get and Property Let regression tests, this adds direct source-level coverage for the Missing-state distinction across all three property accessor kinds.

Commit: `9a82e92a78059d56c515a68ac290f36369e92534`.

## Validation

The test has not been compiled or executed. Prior Go 1.23 CI jobs failed before runner allocation and their logs were unavailable. Formatting, focused/full tests, race, vet, and Windows Automation remain unverified.

## Next

Run the three focused Property Get/Let/Set tests on a functioning runner. Then expand the test matrix to include typed Optional Variant defaults and ByRef forwarding through nested accessors.
