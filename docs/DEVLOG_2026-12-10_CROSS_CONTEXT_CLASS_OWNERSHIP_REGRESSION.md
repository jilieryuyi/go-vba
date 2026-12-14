# Cross-Context Class ownership regression — 2026-12-10

## Added coverage

Added `TestMultipleForeignEnvironmentsIndependentlyBlockDeclaringContextClose` to `internal/interpreter/foreign_class_owner_test.go`.

The regression constructs one Class instance in a declaring EvaluationContext and stores it in two independently managed receiving Environments. It verifies the lifecycle in three stages:

1. With both receiving Environments alive, declaring `Close` returns a typed blocker reporting two foreign owners and two references; the Class remains alive.
2. After the first Environment closes, retrying declaring `Close` still returns a blocker reporting one owner and one reference; the Class remains alive.
3. After the second Environment closes, the foreign-owner registry reaches zero and retrying declaring `Close` disposes the Class.

This covers independent lease release and guards against an early teardown after only one foreign owner has relinquished its reference.

## Validation status

The test has been committed but has not been executed locally. The GitHub Actions run for this commit again failed before assigning a runner: both jobs expose no steps, and the job metadata reports no runner ID/name. This is not evidence of a Go test assertion failure. Do not mark the regression as passing until a runner executes the workflow and produces logs.

## Runtime boundary

This remains a VBA runtime ownership/lifecycle concern. It does not add Office document-model functionality; Office integration remains an adapter to the existing Go Office kernel.

## Receiving Context teardown order

A second regression, `TestForeignOwnerContextCloseReleasesOnlyItsOwnClassReferences`, now closes the actual receiving EvaluationContexts rather than directly closing their Environments. Two receiving Contexts store the same Class instance. Closing the first releases exactly its own lease; the declaring Context remains blocked at 1/1 and the instance stays alive. Closing the second releases the final lease, after which retrying the declaring Context Close disposes the instance.

This verifies the public Context teardown path and its ordering with the foreign-owner registry, not only the lower-level Environment.Close path.

The receiving-Context regression also exercises the opposite teardown ordering: the declaring Context first calls Close while both foreign owners remain (2/2), then a receiver closes (1/1), and the declaring Context retries while the second receiver is still alive. Only after the second receiver closes (0/0) may the declaring Context finish disposal. This covers the retry barrier across multiple Close passes in the public lifecycle API.

## In-flight foreign release barrier

Added `TestDeclaringContextCloseCannotPassForeignLeaseWhileReceiverReleaseIsInFlight`. The receiving Context releases its final foreign Class reference. The Class_Terminate callback completes, but an owned field object's Close is deliberately blocked. While the underlying Class disposal is still in flight, the declaring Context attempts Close and must still observe the foreign owner at 1/1. Only after field cleanup completes may the receiving lease close, drop the foreign pin to 0/0, and allow the declaring Context's retry to finish. The test also asserts Class_Terminate is not replayed.

This exercises the precise interval between the underlying lease's start and the foreign wrapper's successful completion; the owner pin must cover the entire disposal, not merely the reference-count decrement or Class_Terminate callback.

## Panic-safe foreign lease retry

Added `TestForeignClassOwnerPinSurvivesFieldCleanupPanicAndRetry`. A receiving Context owns the final foreign Class reference, whose Class instance contains an owned field object that panics on its first `Close` and succeeds on retry. The first receiving Context teardown must retain the foreign owner pin (1 owner / 1 reference); the declaring Context must remain blocked. Retrying the receiver cleanup must finish the field release, leave `Class_Terminate` at exactly one invocation, release the foreign pin (0/0), and permit the declaring Context to close.

This complements the existing synthetic foreign-lease panic test by exercising the complete path through Class field Environment cleanup, Context.Close retry queues, and the foreign owner wrapper.

## Concurrent receiving Context teardown with a single cleanup panic

Added `TestConcurrentForeignReceiversKeepOnlyFailedOwnerPinnedAfterCleanupPanic`. Two independent receiving Contexts concurrently release references to the same declaring-Context Class instance. Its final field release panics exactly once. The test requires exactly one receiver teardown to complete and exactly one to remain retryable; the successful receiver's owner pin must be removed while the failed receiver's pin remains (1 owner / 1 reference). Retrying only the failed receiver must finish the field release, keep Class_Terminate at one invocation, drop ownership to 0/0, and permit declaring Context teardown.

This combines concurrent lease decrement, final-reference disposal, panic recovery, per-receiver owner-token accounting, and retry. It specifically guards against either leaking the already-completed receiver pin or dropping the still-pending receiver pin.
