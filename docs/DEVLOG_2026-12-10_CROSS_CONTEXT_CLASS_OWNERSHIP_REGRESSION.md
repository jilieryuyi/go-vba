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
