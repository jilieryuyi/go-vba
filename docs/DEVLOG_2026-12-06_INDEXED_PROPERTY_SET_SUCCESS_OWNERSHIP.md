# Successful indexed Property Set getter-result ownership

Date: 2026-12-06

## Change

Added `TestIndexedPropertySetRetainsPropertyGetObjectAfterTemporaryRelease`
to `internal/interpreter/property_get_object_return_ownership_test.go`.

The test passes an object-valued Property Get directly into an indexed
Property Set. The setter stores the object in its own field. After the
assignment completes, the getter result and setter ByVal parameter are
temporaries and must be released, while the source variable, factory field,
and indexed sink field retain independent references.

The test verifies three durable references remain after assignment, reads the
object back through the indexed Property Get to prove it is still usable,
explicitly releases that readback temporary, verifies the three durable
owners remain, and finally checks AddRef/Release balance after context close.

## Verification

Commit: `ce5827574658f430ea12accdf7515f1f0203b24f`.

GitHub Actions run `47662837838` was queued at the time this log was written.
The Linux Go 1.23 test job and Windows native Automation job had not yet
completed. Their final outcomes must be checked before claiming validation.

## Next

- Extend successful retention coverage to replacement of an existing indexed
  object value, ensuring the displaced object's reference is released once.
- Compare Property Set and Property Let dispatch for object-valued getter
  expressions and ensure failed argument binding is atomic.
- Run focused/full/race/vet when the CI environment permits.

Office-specific document behavior remains outside this runtime work and will
be connected later through the Host Adapter to the existing Go Office kernel.
