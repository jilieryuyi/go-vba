# Class-instance COM reference cleanup

## Problem

`classInstance.finishDispose` detached event subscriptions and discarded the instance's field and Static-local Environment pointers. Those environments own their stored native COM reference graphs. Dropping the pointers without closing the environments could leave native COM references unreleased after explicit `ReleaseObject`.

## Change

- `finishDispose` now closes the field Environment and every Static-local Environment.
- Successfully closed Static environments are removed from the instance immediately.
- An Environment whose COM release fails remains attached. The instance is not marked disposed until all owned environments have closed successfully, allowing a later disposal call to retry the retained cleanup.
- `Class_Terminate` remains at-most-once. A retry after cleanup failure does not execute it again.
- Termination and cleanup errors are joined, preserving both failures.

## Regression coverage

- `TestClassInstanceDisposeReleasesFieldAndStaticCOMReferences` verifies that both field and Static-local COM references are released and repeated disposal does not release them twice.
- `TestClassInstanceDisposeRetriesFailedCOMReleaseWithoutRepeatingTermination` verifies that a failed Release retains the owning Environment and a subsequent disposal completes cleanup.

## Validation

The change has been committed, but no successful test run is claimed. The GitHub Actions lookup for the documentation commit returned no push workflow runs. Run `gofmt` and `go test ./...` in a working Go 1.23 environment, then run the Windows-specific Automation test suite on Windows.

## Remaining ownership work

Procedure activation cleanup is still pending. It must not be implemented by blindly closing a frame: a Function or Property Get may return a COM object owned by its return slot. The runtime needs an explicit return-value ownership handoff before frame cleanup. Borrowed ByRef aliases must remain non-owning. EvaluationContext/module reset and disposal also need an ownership audit.
