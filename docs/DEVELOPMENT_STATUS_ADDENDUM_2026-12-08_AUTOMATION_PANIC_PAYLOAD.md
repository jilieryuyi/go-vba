# Development status addendum — Automation panic payload preservation (2026-12-08)

- [x] Preserve the original non-error panic payload from Automation clone providers in a typed error.
- [x] Keep error-valued panic payloads discoverable through errors.Is and errors.As.
- [x] Preserve reverse-order rollback when an earlier acquired COM reference panics during Release.
- [x] Retain failed rollback cleanup for explicit retry and verify successful retry is idempotent in regression coverage.
- [ ] Execute focused runtime tests and go test ./... on an allocated runner.
- [ ] Execute go test -race ./..., go vet ./..., and Windows native Automation tests.

Implementation: AutomationPanicError in internal/runtime/automation_value.go.
Regression: TestCloneOwnedAutomationValuePreservesNonErrorPanicPayloadAndRollbackRetry.

Commits: production 48e493d9f5eab1389b5758eead01e297da4c58d9; regression b230bce5b6108ba2c079d4133db3918c715eacb8.

## CI observation

The push workflow for the production commit (run 47868134279) failed before runner allocation. Both Linux and Windows jobs reported runner_id=0 and steps=[]. No Go formatting, compilation, tests, race detector, vet, or native Automation checks executed. This is an infrastructure startup failure and must not be represented as a source-level failure or a passing validation.

## Follow-up — nil-panic detection and regression coverage

- [x] Replace recover-value nil checking with an explicit normal-completion flag, so panic(nil) is recognized even under GODEBUG=panicnil=1.
- [x] Extend the test provider to emit arbitrary panic payloads, including nil and structured non-error values.
- [x] Add a subprocess regression that starts with GODEBUG=panicnil=1 and asserts the nil payload is retained in AutomationPanicError.
- [ ] Execute focused and full Go tests; CI has continued to fail before runner allocation (runner_id=0, no steps), so this batch remains unverified.

Commits: 597fb99e6ae8229698d5275d596cfae846075c76, 4acd7a062d7e6728286f263d96f6c9f87b2c1e19, 1fe7b64d15906af13a974c68efd0da2c50bf51e4, 68c653a3c58ceecc863ca531165c10f851755f44.

## Follow-up — cleanup callback panic(nil) preservation

- [x] Added AutomationResourceCleanupPanicError to preserve arbitrary native cleanup panic payloads.
- [x] Preserve errors.Is classification for ErrAutomationResourceCleanupPanicked and error-valued panic causes.
- [x] Replaced recover-result checking with an explicit completion flag in runAutomationResourceCleanup.
- [x] Added regression coverage for structured non-error payloads and a subprocess using GODEBUG=panicnil=1.
- [ ] Execute focused/full tests and race tests. Latest CI attempts have failed before runner allocation; validation is still pending.

Commits: 6aa04ab3b6f248e45ef6d6a90b58028f7aee019b, c2a16ddfa65c275fc7986f0684d3f32909311ef8.

## Follow-up — DispatchReference callback panic preservation

- [x] Added DispatchReferenceCallbackPanicError with operation context and original panic payload.
- [x] Protected identity callbacks and lifecycle validation with completion-state panic detection.
- [x] Added a regression for a nil panic from DispatchReferenceIdentity.
- [ ] Execute runtime tests and race tests; recent Actions jobs still fail before runner allocation.

Commits: 3403672397df0f3e0ab7cdb943fe78890617253d, 9a9123b760cf94d2d24341fd521757938a74ca73.

## CI retry observation — 2026-12-08

- Latest push run 47870002778 initially failed with runner_id=0 and no steps for both Linux and Windows jobs.
- Failed jobs were re-run (attempt 2); the retry is currently queued. No test result is available yet.
- Do not mark the runtime validation checklist complete until the retry allocates runners and publishes actual step logs.
