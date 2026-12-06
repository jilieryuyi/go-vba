# Indexed Property Set getter-result ownership

Date: 2026-12-06

## Change

Added `TestIndexedPropertySetFailureReleasesPropertyGetObjectTemporary` to
`internal/interpreter/property_get_object_return_ownership_test.go`.

The test initializes a factory object's backing field with a host object, then
uses `factory.Value` as the object value in an indexed Property Set:

```vb
On Error Resume Next
Set sink.Child(1) = factory.Value
continued = 1
```

The indexed setter raises before retaining the value. The test checks that the
caller resumes, Err metadata and procedure-frame state are restored, and the
getter result plus setter's ByVal parameter are released. The source variable
and factory field remain the only live owners before context teardown, after
which AddRef and Release counts must balance.

## Verification

Commit: `f9877c82129bccd13d95e2437635d9c6e957d51d`.

GitHub Actions run `47662684034` ended before runner allocation. Both Linux
and Windows jobs report `runner_id=0` and `steps=[]`; no Go test command ran.
This is not a test pass or a code-level test failure. Runtime validation is
still pending.

## Next

- Cover successful indexed Property Set consumption of a getter result and
  verify the setter's retained reference outlives the temporary argument.
- Cover indexed Property Let/Set dispatch distinctions and failed binding
  cleanup with object-valued getter expressions.
- Run focused/full/race/vet when runner allocation works.

Office-specific document behavior remains outside this runtime work and will
be connected later through the Host Adapter to the existing Go Office kernel.
