# Retry Cleanup for Partially Returned Owned Object Clones

Date: 2026-12-07

## Finding

The legacy `CloneAutomationObjectReference() (Object, error)` path discarded the returned object whenever the method returned an error. The method can return a non-nil wrapper together with an error after partially acquiring a native reference. In that case the wrapper was not tracked by the clone transaction, so a failed Release could not be retried.

This is the same ownership-boundary class as the previously fixed `RetainObjectReference() (lease, error)` case, but it affects the non-lease compatibility path.

## Change

- If `CloneAutomationObjectReference` returns both a non-nil object and an error, register the object as an owned leaf in the active `objectReferenceTransaction` before returning the clone error.
- The normal rollback path now performs Release in reverse acquisition order.
- A failed Release remains represented by `PendingObjectReferenceCleanup`; its Retry operation can complete the cleanup without releasing already-closed siblings twice.
- Nil object plus error retains the existing behavior.

## Regression

Added `TestCloneOwnedObjectReferencesRetriesPartialCloneReturnedWithError`:
- clone callback returns a non-nil partial wrapper and an error;
- the wrapper's first Release fails transiently;
- the error chain exposes both clone and Release errors and a pending cleanup handle;
- Retry succeeds;
- a subsequent Retry does not call Release again.

## Verification

- Runtime commit: `887e312af57df700fbeb3bedcdef19ff5dd9b6a0`.
- Test commit: `976d752ddc5fa027d865218c1cbe345b4afa9d7e`.
- Actions run `47679330910` reports both Linux Go 1.23 and Windows native Automation jobs as failed, but the Jobs API exposes `steps: null` and no log URLs; the run has no artifacts. This does not establish that the workflow reached the Go commands. No gofmt, go test, race, or vet pass is claimed.
