# Recovery lease cleanup: remaining concurrency boundary

Date: 2026-12-10

The quarantine change binds deletion to the exact file moved into quarantine and prevents a cleanup operation from unlinking a replacement through the active pathname. It does not yet serialize multiple stale-cleanup callers with Acquire.

## Remaining race requiring a shared gate

Two cleanup callers can both read the same old marker. Caller A can quarantine and remove it; a new owner can then acquire the now-free active path. Caller B, still holding its earlier snapshot, can rename that new owner's marker into its own quarantine before comparing bytes. B will detect the mismatch and attempt a no-overwrite restore, but during that interval another Acquire may observe the active path as absent and create another lease. The restore then correctly refuses to overwrite the new marker, but the system has temporarily admitted competing acquisitions.

Therefore the current quarantine algorithm is a targeted pathname-safety improvement, not a complete concurrency protocol. Do not claim stale cleanup is race-free under concurrent cleaners and acquisitions.

## Required next design

Acquire, Release, and stale cleanup need a common operation-scoped cross-process gate around marker and epoch transitions. The gate itself needs explicit crash semantics; an abandoned gate must fail closed and require separately verified operator recovery rather than unsafe automatic expiry. The implementation should then test simultaneous Acquire/cleanup/cleanup interleavings across processes, including a crash while the gate is held.

Until that protocol is implemented and tested, the file-backed lease store should be described as a local coordination mechanism with manual recovery requirements, not a distributed lock service.
