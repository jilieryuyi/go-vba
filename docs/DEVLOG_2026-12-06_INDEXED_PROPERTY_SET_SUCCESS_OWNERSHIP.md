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

## Indexed Property Set replacement ownership

Date: 2026-12-06

Added `TestIndexedPropertySetReplacementReleasesDisplacedObject` in commit
`f5d4ec53920e37188876d62e1ec878e3fb0eff2b`. The test first stores one host
object in the factory and indexed sink, then changes the factory to a second
object and assigns that second getter result into the indexed property. It
asserts the displaced object is left with only its source-variable reference,
while the replacement has independent source, factory, and sink references.
Both objects must have balanced AddRef/Release counts after context teardown.

Actions run `47663006876` failed before runner allocation on both Linux and
Windows: both jobs report `runner_id=0` and `steps=[]`. No Go tests executed;
validation remains pending.

## Property Let / Property Set indexed dispatch

Added `TestIndexedPropertyAssignmentDispatchesLetAndSetByValueForm` in
commit `3404bae06df4513db276db7764ebd2d52930d536`. The class exposes both
`Property Let Child(index, newValue)` and `Property Set Child(index, newValue)`.
The test performs an ordinary scalar assignment and an object `Set` assignment,
then verifies each accessor's independent call counter is exactly one.

Actions run `47663114393` failed before runner allocation for both Linux and
Windows jobs (`runner_id=0`, `steps=[]`); no Go test commands ran.

## ByRef Property Set binding failure cleanup

Added `TestPropertySetByRefObjectBindingFailurePreservesIndexAndReleasesObject`
in commit `3ead324f1f7e341535fa9be6453c06e44db9a3b2`. The indexed Property Set
has a ByRef Long index and a ByRef object value whose declared class is
incompatible with the supplied host object. The test confirms binding fails
before the setter body runs (the caller's index remains unchanged), the
expression's temporary object reference is released (only the source variable
remains), and context teardown balances AddRef/Release.

Actions run `47663255125` failed before runner allocation on both Linux and
Windows (`runner_id=0`, `steps=[]`). No Go test command ran; validation remains
pending.

## Resume Next after ByRef binding failure

Added `TestPropertySetByRefBindingFailureResumeNextAllowsValidRetry` in
commit `80eb42c50b466e372dce5bd7d1e91286c1673cdc`. It first supplies an
incompatible host object to a ByRef object parameter under `On Error Resume Next`,
then retries with a correctly typed class instance. The test asserts only the
valid invocation mutates the ByRef index and increments the setter call count,
and the rejected host object's temporary reference is released.

A follow-up cleanup in commit `2542f8cb533c8f804568ad85718e079b0553fda0`
removed an over-specific assertion about the exact error metadata while keeping
the observable continuation, call-count, index, and ownership assertions.

Actions run `47663379804` failed before runner allocation on Linux and Windows
(`runner_id=0`, `steps=[]`); no Go tests ran.

## Nested ByRef failure from indexed Property Set getter temporary

Added `TestIndexedPropertySetGetterTemporaryNestedByRefErrorUnwinds` in
commit `97ad365967ad954521b998dfce75e93fc550de1a`, then initialized its
continuation marker in follow-up commit
`bc144598e72a89a8a0b02fddd9e6a16cb0e5e9ad`. An object-valued Property Get is
passed as the ByRef value argument of an indexed Property Set. The setter
forwards that value to a nested ByRef helper, which clears it and raises VBA
error 761. The test checks Resume Next continuation, Err metadata, restored
procedure frames, survival of the factory's backing field, and final reference
balance. It also reads the factory property after recovery.

Actions run `47663532989` failed before runner allocation on Linux and Windows
(`runner_id=0`, `steps=[]`); no Go test command ran. The new scenario therefore
remains unverified by execution.

## Normal return after nested ByRef clearing of a getter temporary

Added `TestIndexedPropertySetGetterTemporaryNestedByRefNormalReturn` in
commit `7993c132aeab7e647de1482f6867ecd5dd0347fb`. This is the normal-return
counterpart to the nested setter error-unwind regression: the indexed setter
forwards an object-valued Property Get temporary to a nested ByRef helper,
which sets its parameter to Nothing and returns normally. The test checks that
the factory's backing field still returns an object, only source and backing
field references remain after the call, and all references balance on context
close.
