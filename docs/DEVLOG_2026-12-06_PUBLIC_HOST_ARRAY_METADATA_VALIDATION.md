# Public Host array metadata validation

Added an exported validation entry point on `HostArrayArgumentMetadata`.

Host adapters can now validate declaration metadata before returning it from `ArrayMetadata`, without invoking a VBA procedure. The method delegates to the same runtime validation rules used by the interpreter, so public adapter preflight and invocation-time validation do not drift.

Regression coverage includes:
- Allocated and unallocated dynamic arrays.
- Fixed arrays without bounds.
- Invalid inclusive bounds.
- Object element metadata with missing type name or declaration identity.
- Defensive copying of bounds through `Clone`.

Validation status: GitHub Actions run 8748 completed with failure for both jobs, but the jobs endpoint returned no step details or logs. The failure cannot currently be attributed to these changes, and the tests are not confirmed passing.
