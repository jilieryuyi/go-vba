# Property Get Variant array ownership regression

Date: 2026-12-06

## Change

Added `TestPropertyGetVariantArrayReturnTransfersNestedOwnedReferences` to
`internal/interpreter/property_get_object_return_ownership_test.go`.

The test stores a Variant array containing an owned object reference in a class
field through Property Let, returns that array through Property Get, and checks
that the returned array owns a reference independent of both the caller's
source array and the class field.

It releases the first getter result, performs another getter call to prove the
class field remains usable, releases that result, and closes the evaluation
context. The final AddRef/Release balance checks that nested array references
are neither leaked nor released prematurely.

## Verification

Commit: `70a977cc073768308a487f27fbb1613eb5ccfa0e`.

GitHub Actions run `47661835658` completed as failure before runner allocation.
Both Linux and Windows jobs report `runner_id=0` and `steps=[]`; no Go command
or test is evidenced. This is not a test failure or a pass. Validation remains
pending an actual runner execution.

## Remaining coverage

- Nested UDT fields containing object references returned through Property Get.
- Getter failure after acquiring local object references.
- Chained Property Get temporaries where an outer getter fails.
- ByRef ownership boundaries when a getter result is passed directly to a
  procedure or indexed setter.

Office-specific document behavior remains outside this runtime work and belongs
behind the later Host Adapter to the existing Go Office kernel.
