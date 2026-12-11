# Retryable terminal cleanup for STA shutdown

Date: 2026-12-11

## Problem

A preflight count followed by a separate STA close operation was not an atomic shutdown boundary. An already-accepted STA callback could create and enqueue a failed event ByRef cleanup after the preflight retry completed but before the worker exited.

## Implementation

Commits:

- `83b7922` — add a shutdown marker to apartment tasks (shared task type; MTA tasks remain ordinary tasks).
- `0df0b47` — serialize STA Close calls and enqueue a terminal cleanup task while closing admission under the STA mutex.
- `1966989` — cover a queued callback that creates a failed ByRef cleanup after Close has begun.
- `bdd871a` — reopen admission before notifying Close that terminal cleanup failed, avoiding a retry race.

The STA worker drains all tasks accepted before the terminal task, then executes the retained ByRef cleanup retry on the owning thread. If it fails, the worker reopens task admission and keeps pumping; a later Close can enqueue another terminal cleanup attempt. If it succeeds, the worker exits.

## Scope and ownership contract

This closes the race for callbacks already accepted by the STA task queue. It does not make it safe to close an STA while external COM event sources are still advised and can begin new native Invoke calls. Callers must unsubscribe event sources and release connection points/sinks before closing the source apartment. The event source contract and callback-entry ownership still need a separate audit.

## Regression coverage

`TestNativeAutomationSTACloseDrainsByRefCleanupCreatedByAcceptedTask` holds an accepted STA task, starts Close, then lets the task create a failed cleanup lease. It verifies the terminal task drains that lease before shutdown.

Existing shutdown retry and cross-STA isolation tests remain relevant.

## Validation

No local Go execution was performed in this environment. CI must establish formatting, Go tests, race tests, vet, Windows cross-compilation, and native Windows Automation results. No passing status is claimed.


## Native Invoke admission leases

A second race was identified at the COM callback boundary: a native Invoke could acquire its sink state before shutdown, but not yet have submitted its synchronous STA task when Close closed task admission. The STA terminal task could otherwise run before that callback finished its caller-owned ByRef cleanup.

The STA now tracks active native event callback leases under the same mutex used to close task admission. Invoke acquires the lease before reading or wrapping caller-owned ByRef arguments and releases it only after its deferred argument cleanup has run. The terminal shutdown task refuses to stop the apartment while any such lease remains; Close returns a retryable error and the worker reopens admission. A callback that arrives after admission closes is rejected before it creates apartment-owned ByRef cleanup obligations.

Commits:

- `f5d802c` — add active event callback accounting and make terminal cleanup refuse shutdown while callbacks remain.
- `59c142b` — acquire/release the callback lease at the native Invoke boundary.
- `85a4fbe` — test that Close remains retryable while a callback lease is active.

This is a synchronization guard, not a replacement for orderly Unadvise. Event sources still must be unsubscribed before apartment shutdown.


## Sink initial-reference release is retryable

The Go wrapper's `NativeAutomationEventSink.Close` previously marked the sink closed and cleared its pointer before calling the ABI callback wrapper `nativeEventRelease`. That wrapper intentionally converts callback panics to a zero COM return, so the Go owner could lose its only retry handle while the release had not completed.

Close now has an explicit in-progress state. It prevents new `AddRefPointer` calls, performs the checked owner release, and only clears the Go pointer/marks the wrapper closed after the checked release succeeds. On error it preserves the pointer and restores retryability.

Commits:

- `5db1154` — use checked release and preserve sink ownership on failure.
- `d855346` — isolate the checked Go-owner release boundary for deterministic fault injection.
- `43ed746` — test failed Close retention and successful retry.

Validation remains pending; the fault-injection test has not yet been executed locally or confirmed by CI.


## Temporary event-sink references are tracked through release

A second ownership gap was found after making the sink's initial reference retryable: `AdviseEventSink` acquired a temporary `AddRefPointer` lease and released it through a void `ReleasePointer` method. A callback panic during Release could therefore be swallowed, leaving an untracked native reference.

The temporary-reference contract now has explicit accounting:

- `AddRefPointer` increments the Go wrapper's outstanding-lease count only after native AddRef succeeds.
- `ReleasePointer` returns an error, records each failed reference independently (multiple AddRefs may share the same pointer), and decrements the outstanding-lease count only after the release attempt finishes.
- `Close` refuses to run while temporary leases are outstanding or being released.
- `Close` retries pending temporary releases before dropping the initial owner reference.
- Pending releases are removed one at a time only after successful Release, preventing a later retry from double-releasing earlier successes.
- STA and MTA `AdviseEventSink` now propagate both Advise and temporary Release errors while preserving any returned subscription for cleanup.

Regression coverage includes Close-vs-outstanding-lease, failed temporary Release followed by Close retry, and partial pending-queue drain failure followed by retry.

Commits:

- `33666c1` — retain failed temporary sink releases.
- `f19d9a7` — propagate temporary release errors from STA/MTA Advise.
- `456e2d2` — account for outstanding leases and make pending drain incremental.
- `a803eef`, `4b673a2` — add retry and partial-drain regression tests.
- `7fe5687` — clarify the release contract.

Validation is not yet confirmed. The Windows-specific tests have been added but have not been executed locally; CI status must be checked separately.


A follow-up hardening pass also reserves a temporary lease under the sink mutex before invoking Release. This rejects duplicate concurrent releases of the same AddRef, rejects pointers that do not belong to the sink, and prevents a second caller from consuming the same COM reference. Added regression coverage for duplicate ReleasePointer calls.

Additional commits:

- `5415a0e` — reserve each lease before release and reject duplicate consumption.
- `cd3d759` — test duplicate temporary release rejection.
- `d393037` — validate that the released pointer belongs to this sink.
