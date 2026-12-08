# 2026-12-08 — Optional ByRef Variant Missing state in Property Get

## Change

Added `TestPropertyGetOptionalByRefVariantPreservesMissingState` to `internal/interpreter/property_optional_byref_test.go`.

The Property Get declares an Optional Variant ByRef parameter and returns `IsMissing(value)`. The regression distinguishes:
- omitted argument;
- named omitted placeholder (`value:=`);
- explicit Empty;
- explicit Nothing.

Both omission forms must remain Missing. Explicit Empty and Nothing are supplied values and must not be reported as Missing. This specifically exercises the Property Get dispatch path and the no-caller-cell semantics of an omitted Optional ByRef parameter.

## Commit

- Initial regression test: `cbc7488d4110717399ca96cad20a8f8270b163f4`
- Follow-up correction: explicit Empty and Nothing cases now pass named Variant variables, ensuring the ByRef contract is exercised with real caller storage rather than invalid literal arguments. The test comment was clarified. Latest test-file commit: `533880d7d6db0e43881279309c3f3fa25195fae6`.

## Validation

No local Go execution was performed. Recent Actions jobs fail before runner assignment (runner_id 0, zero steps). No gofmt, compile, focused/full test, race, vet, or Windows Automation pass is claimed.

## Next

Obtain runner-backed execution for the Optional ByRef Property Get case and the wider Property Let/Set binding suite. Use actual failures to drive any implementation changes.
