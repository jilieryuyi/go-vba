# CI validation-stage isolation — 2026-12-11

Updated `.github/workflows/ci.yml` so formatting, unit tests, race detection, vet, and Windows amd64/arm64 cross-compilation are independent validation stages. A formatting failure no longer short-circuits test execution; a unit-test failure no longer prevents race/vet/compile stages from being attempted. The workflow records each stage outcome in runner diagnostics, uploads logs even when checks fail, and applies a final aggregate failure after the stages have run. Windows native tests and vet use the same independent-stage approach.

Windows amd64 and arm64 cross-compilation are separate steps so failure on one architecture cannot suppress the other architecture's check.

## Commits

- `c44b412c689f2f869d8ed93d272cd8d9b38a3f0d` — isolate validation stages and preserve diagnostics.
- `807babe2bc731081bcb076534ed8d2340c08af89` — isolate Windows architecture compile checks.

## Validation status

The workflow definition was read back from GitHub after both commits. No new run result with actionable job steps or logs has been obtained yet. Prior Actions runs #22854 and #22855 returned completed failures with null step summaries and `BlobNotFound` for job logs. This change improves what the workflow will execute and retain when runners start; it does not establish that any Go test passed. The new in-flight Invoke regression and the complete quality matrix remain unverified.

## Acceptance criteria

- Each validation stage must have an independently observable outcome.
- Linux unit, race, vet, Windows amd64 compile, and Windows arm64 compile must all be attempted even if an earlier stage fails.
- Windows native unit tests and vet must both be attempted.
- CI must retain logs and runner diagnostics on failures.
- No test suite is considered passing until its actual execution result is available.
