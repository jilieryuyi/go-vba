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
