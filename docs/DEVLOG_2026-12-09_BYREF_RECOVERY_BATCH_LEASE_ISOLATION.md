# Batched ByRef recovery lease release isolation

Date: 2026-12-09

Added a multi-task regression for partial completion when one recovery lease release fails. The first task restores its Host value but cannot release its lease; the second task completes its restore and release successfully.

The expected queue contains only the first task, with RestoreCompleted and RecoveryLeaseHeld preserved and ReleaseError classified. A subsequent batch retry releases only that retained lease. Assertions ensure neither Host write nor the already-completed second lease is replayed.

This verifies that a release failure is isolated to its own recovery task and that successful sibling cleanup is pruned from the live queue.
