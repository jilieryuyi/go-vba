# ByRef recovery lease release retry regression

Date: 2026-12-09

Added an end-to-end interpreter regression for the lease-release stage after a successful Host restore. The first release returns a transient error. The queue must retain the task with RestoreCompleted=true and RecoveryLeaseHeld=true. A targeted retry must invoke the existing release closure again without reacquiring the lease or repeating the Host Write.

The test asserts acquire/write/release counts (1/1/1 after the first pass, then 1/1/2 after retry), the restored Host value, the ReleaseError classification, and final queue drainage.

This locks down the key exactly-once boundary: once the external ByRef restore succeeds, subsequent retries are cleanup-only. CI runner allocation is still required for execution.
