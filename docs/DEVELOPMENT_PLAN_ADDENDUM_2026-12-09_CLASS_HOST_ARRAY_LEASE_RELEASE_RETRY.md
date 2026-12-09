# Development addendum — Class Host versioned-array Lease release retry

Date: 2026-12-09

## Change

Added `internal/interpreter/class_host_array_lease_release_retry_test.go` with `TestClassHostVersionedArrayCommitRetainsFailedLeaseReleaseForContextClose`.

The test exercises one logical Host array through two aliases: one supplies the argument Lease and the other supplies versioned snapshot/compare-and-write capability. The VBA Class method resizes and mutates the array through both aliases.

The injected Lease release fails after the versioned CAS has committed. The regression asserts:
- one Lease acquisition and one initial release attempt;
- one versioned snapshot and one CAS, with no legacy write;
- committed bounds and element value remain visible despite the release error;
- the failed release callback is retained by the EvaluationContext cleanup queue;
- a subsequent `EvaluationContext.Close` retries that exact callback, does not repeat the CAS, drains cleanup, and disposes the Class instance.

This pins the distinction between transaction publication and resource-release completion: a cleanup failure must not roll back or replay an already committed versioned array mutation.

## Validation

The test is committed to `main`. No local gofmt, compile, focused/full Go tests, race, vet, or Windows Automation result is claimed. Check the commit's Actions run and job diagnostics before marking it verified.
