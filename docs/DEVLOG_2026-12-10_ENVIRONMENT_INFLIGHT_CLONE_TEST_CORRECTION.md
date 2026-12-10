# Environment in-flight clone cleanup regression correction — 2026-12-10

## Correction

The initial version of `environment_inflight_clone_cleanup_close_test.go` referenced test helpers that were not defined in the interpreter package. Replaced those references with self-contained test fixtures:

- A local `ObjectReferenceOwner` returns a lease together with an injected Retain error.
- The lease fails its first Release (to create a pending rollback handle), blocks its second Release, and counts all attempts under a mutex.
- The test obtains the real `PendingObjectReferenceCleanup` through `runtime.CloneOwnedObjectReferences`.

## Expected behavior under test

1. The clone transaction fails and its rollback Release also fails, producing one pending cleanup handle.
2. An independent goroutine starts retrying that handle and blocks inside Release.
3. The Environment adopts the same pending handle and calls Close.
4. Close must report `runtime.ErrObjectReferenceReleaseInProgress` and preserve the queued handle.
5. After the independent retry completes, a second Close drains the completed handle without another Release.

## Validation status

The corrected test is committed as `cae9d3b07d49e9227d8368972dc93184e5523ec1`. It has not been executed locally here. The preceding GitHub Actions run had empty job-step arrays and its log endpoint returned BlobNotFound, so that failure did not expose a compiler or test diagnostic. A fresh Actions run is required to validate this correction.
