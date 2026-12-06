# Direct assignment of aggregate Property Get results

## Changes

- `TestPropertyGetVariantArrayAssignmentRetainsNestedObjectOwnership` assigns an array-valued Property Get directly to a local Variant and verifies independent source/property/destination ownership after the getter temporary is consumed.
- `TestPropertyGetUDTAssignmentRetainsNestedObjectOwnership` performs the same operation for a UDT containing both a direct object field and a nested UDT object field.
- The UDT test verifies both object leaves remain accessible through the destination after the getter expression has completed, and both ownership graphs balance after context teardown.

## Commits

- `7dd6d325` — array direct-assignment ownership.
- `35287134` — UDT direct-assignment ownership.
- Follow-up commit corrects the assertion's explanatory leaf count.

## Verification

The tests were added through GitHub's file API. No local Go test, gofmt, race, or vet execution was available. CI must be checked for actual runner allocation; queued or pre-runner failures are not test results.

## Next

Test assignment over an already-owned aggregate destination, including release of displaced nested object references. Add failure/rollback coverage before broadening to further aggregate forms.
