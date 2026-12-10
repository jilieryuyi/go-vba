# Recovery lease stale-marker validation regression

Date: 2026-12-10

## Change

The administrative stale-lease cleanup path now fails closed on malformed markers. It uses a strict JSON decoder, rejects unknown fields and trailing values/bytes, and validates the supported marker version, exact domain/operation/fingerprint identity, non-empty owner token, and the version-2 fencing epoch.

The previous implementation only validated the record when JSON unmarshalling succeeded. A truncated or otherwise malformed marker could therefore fall through to removal when the caller supplied a non-empty verification string. The verification string is now an additional operational precondition, not a substitute for marker validation.

## Regression coverage

- Truncated JSON is retained.
- Unknown fields and trailing JSON/data are rejected.
- Foreign operation identity, unsupported versions, missing owner tokens, and zero version-2 epochs are rejected.
- Rejected markers remain byte-for-byte unchanged.
- A structurally valid marker can still be removed after explicit out-of-band stale-owner verification.

## Remaining limitation

This change does not close the read-then-remove time-of-check/time-of-use race. Another process could replace the marker after it is read and validated but before it is removed. Do not describe the filesystem lease cleanup as race-free across processes. Closing that race requires a shared cross-process serialization primitive for Acquire and administrative cleanup, or a transactional lease store. The file-backed lease store also remains unsuitable as a general multi-host lock service without filesystem semantics that provide the required guarantees.

## Commits and validation

- `b0d253b`: strict fail-closed decoder and identity checks.
- `8cbad8d`: malformed-marker regression cases.
- `97333ba`: corrected JSON fixtures in the regression tests.

GitHub Actions was triggered for these commits, but the observed runs completed without starting a runner: both jobs report `runner_id: 0` and an empty `steps` array. The same runner-start pattern is present in earlier runs on this branch. Therefore this increment is committed but **not yet validated by a successful Go test run**. Do not interpret the Actions conclusion as a code-test failure or as a passing test result; runner-level execution did not begin.

Next validation: rerun `go test ./...` in a functioning Go 1.23 environment, then run the Windows native Automation suite. Separately, resolve the cross-process read/validate/remove race before describing administrative stale cleanup as atomic.

## Follow-up test-fixture correction

A follow-up review found two defects in the newly added test code: the epoch assertion referenced the wrong variable, and the "valid stale marker" test acquired a live lease before invoking an API whose precondition is that the owner has already stopped. The test now asserts epochs from the actual first and second lease values and writes a synthetic, structurally valid former-owner marker directly. This keeps the test aligned with the API contract.

Commit: `48ed3e3`.

The push-triggered Actions run for this commit (`48517277875`) also ended in failure, but GitHub returned no job steps for either runner. There is no usable Go compiler/test output in the available run metadata, so the repository still needs an actual local or hosted Go 1.23 execution. The test correction is committed; it is not represented as verified.

## Duplicate-key rejection hardening

Follow-up review identified that Go's standard JSON decoder accepts duplicate object keys (the later value wins), even with `DisallowUnknownFields`. Recovery lease records now pass through a duplicate-key scan before strict struct decoding. The same decoder is used by stale cleanup and active-owner validation, so the two security-sensitive readers interpret the marker identically.

Regression cases cover duplicate `version`, duplicate `token`, and duplicate `epoch` fields. The duplicate-key scan also requires a top-level JSON object and rejects trailing values/data.

Commits:
- `95159bd`: strict duplicate-key-aware record decoder used by stale cleanup and active validation.
- `7b06ddc`: regression coverage for duplicate ownership fields.

The read/validate/remove TOCTOU race remains open. This increment does not claim atomic stale cleanup, and it does not replace the need for a cross-process lock primitive shared by acquisition, release, and administrative cleanup.

## Raw JSON fixture correction

The duplicate-key regression tests initially used backslash-escaped quotes inside Go raw string literals. Those bytes were not valid JSON, so the cases did not isolate duplicate-key behavior. The fixtures now contain literal JSON quotes, and the test import order was normalized.

Commit: `bbff298`.

The correction is important: malformed-JSON rejection and duplicate-key rejection are now distinct test cases. CI has been triggered for this commit; results are pending and no passing test claim is made.

## Cross-process operation gate

The file-backed store now uses one stable gate path per domain/operation identity. Acquisition, owner validation, release, and verified stale cleanup all take this same gate before reading or changing the lease marker; fencing epoch allocation is consequently serialized with acquisition as well.

Platform implementations:
- Unix targets (Linux, macOS, FreeBSD, OpenBSD, NetBSD, DragonFly): non-blocking `flock`, retried with context cancellation.
- Windows: non-blocking `LockFileEx`, retried with context cancellation.
- Other targets fail closed instead of silently falling back to an unsafe lock-file protocol.

The gate file is persistent and is not removed during unlock. The kernel releases the advisory lock when the process closes the handle or exits, avoiding an orphaned O_EXCL gate marker. A small reference-counted in-process semaphore complements the OS lock, ensuring same-process callers serialize consistently even on platforms whose byte-range locking semantics are process-scoped.

Regression coverage verifies that Acquire observes gate contention and context cancellation, stale cleanup blocks behind the gate, and Release waits for the same gate. The existing competing-process test continues to cover process-level lease exclusion.

This provides serialization among cooperating processes using the same local/shared filesystem and gate path. It does not turn an arbitrary network filesystem into a distributed lock service: correctness still depends on that filesystem honoring the platform's advisory-lock semantics. The Host adapter must continue enforcing fencing token/epoch atomically at the actual mutation boundary.

Commits:
- `eecb327`, `0ae6679`: integrate a shared operation gate into lease transitions and retain its exact path in each lease.
- `4a9343d`, `8b03167`, `3a2f4e5`: add Unix, Windows, and fail-closed fallback lock implementations.
- `5511b2b`, `718b18d`, `c6b3bd5`: cover gate cancellation and serialization for Acquire, stale cleanup, and Release.
- `76b7df6`, `c514aa5`: add same-process keyed serialization and correct cancellation/refcount handling.
- `ee0adaa`, `e3131e3`: constrain platform build tags to implementations that are actually provided.

### Gate verification follow-up

The operation gate now also has a reference-counted, context-aware in-process semaphore. This is intentional: OS byte-range lock behavior can be process-scoped on Windows, so the local semaphore prevents same-process callers from accidentally treating the same process as an independent lock owner. The gate registry drops entries when the final waiter/holder exits.

The store canonicalizes its root directory with `EvalSymlinks`, reducing the chance that two store instances in one process address the same gate through different directory aliases.

Additional tests cover:
- stale cleanup blocking while another caller holds the operation gate;
- Release blocking on that same gate;
- a child process timing out while the parent holds the gate.

Commits:
- `76b7df6`, `c514aa5`: keyed in-process gate serialization and cancellation/refcount correction.
- `ee0adaa`, `e3131e3`: narrow platform build constraints and explicit unsupported-platform failure.
- `c6b3bd5`: Release serialization regression.
- `9b80108`: canonicalize the store root.
- `cecb588`: cross-process gate contention regression.
- `d43a256`: normalize Go imports.

Validation limitation: this environment cannot resolve `github.com` from the local shell, so a fresh checkout and local Go test run could not be performed here. GitHub Actions jobs for the pushed commits continue to return failed job metadata without step details or retrievable logs (the log endpoint reports BlobNotFound). The code is committed, but compilation, race tests, and native Windows execution remain unverified.
