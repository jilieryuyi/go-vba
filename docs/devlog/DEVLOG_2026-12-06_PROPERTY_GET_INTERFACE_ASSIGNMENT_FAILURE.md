# Failed Property Get interface assignment

## Test

Added `TestInterfaceAssignmentFromPropertyGetFailurePreservesDestination` in commit `fdd12ca6`.

The test assigns an object-valued Property Get result to an interface-typed variable whose existing value is a valid implementation. The getter returns an unrelated class instance, so the assignment must fail. The test verifies that the original interface object remains stored and that the getter can be evaluated again after the failure.

## Why this case

This is a deterministic failure produced by normal VBA assignment/type-compatibility rules, rather than an artificial injected runtime error. It establishes destination preservation for a rejected object assignment. It is adjacent to, but not a substitute for, aggregate array/UDT rollback coverage.

## Verification

No local Go toolchain is available. The new test is committed but not execution-verified. CI must allocate a runner and execute the test before it can be considered passing.

## Next

Find a supported array or UDT assignment mismatch that fails during assignment and leaves the prior destination unchanged. Add ownership counters where possible, then run focused tests, full suite, race, formatting, and vet when runner capacity is available.
