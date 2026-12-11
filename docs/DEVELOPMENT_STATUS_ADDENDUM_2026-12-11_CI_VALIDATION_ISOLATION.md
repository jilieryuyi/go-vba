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

## Follow-up diagnosis — Actions jobs never acquired runners

Run #22860 was retried (attempt 2) after the workflow isolation change. The GitHub Actions Jobs API reports both jobs completed as failures within approximately 2–3 seconds, with:

- `runner_id: 0`
- empty `runner_name`
- `steps: []`
- no job `logs_url`

The same result occurred on attempt 1. The job log endpoint returns `BlobNotFound`, and the run has no artifacts. This is materially different from a Go test failure: neither job reached a runner or executed a workflow step. The workflow is reported as active, and the run metadata identifies the expected `.github/workflows/ci.yml` file.

Therefore the current blocker is Actions runner/job startup or service provisioning, not an observed compiler or test failure. The workflow's independent stages and artifact upload cannot help until a runner starts. Do not interpret these runs as passing or failing Go code. Next validation requires a run where GitHub assigns a nonzero runner ID and produces step summaries; if the same startup failure persists, inspect repository Actions/billing/runner availability in GitHub settings or use an available self-hosted runner.


## Tracked follow-up

Created [issue #10](https://github.com/jilieryuyi/go-vba/issues/10) to track the runner-provisioning blocker and its acceptance criteria. The latest observed run is #22866; both jobs still have runner_id=0, empty runner names, no steps, and no logs/artifacts. This is an infrastructure blocker, not a Go test verdict.


## Follow-up diagnosis — runner startup failure reproduced on latest commit

After linking issue #10, commit `cf9dd1bb5c8a2bd0404256da89c89e90b286c6e4` triggered workflow run [#22867](https://github.com/jilieryuyi/go-vba/actions/runs/48714236613). Both jobs again completed as failures in approximately two seconds. The Jobs API returned `runner_id: 0`, empty `runner_name`, and `steps: []` for both Linux and Windows. No Go command ran, so this run provides no evidence about source correctness.

The workflow definition was re-read and checked: it is active, includes `push`, `pull_request`, and `workflow_dispatch` triggers, and uses the expected `ubuntu-latest` and `windows-latest` labels. Its Linux and Windows validation steps are configured to preserve per-stage results and diagnostics. The repository metadata reports admin/maintain/push permissions for the connected GitHub integration, but the integration does not expose the repository Actions permissions or runner-administration endpoints; those settings cannot be independently confirmed through this connection.

Issue [#10](https://github.com/jilieryuyi/go-vba/issues/10) tracks the required account/repository-side checks: Actions availability and usage limits, hosted-runner availability for this private repository, and self-hosted runner setup if needed. Do not alter or weaken test commands to work around a job that never obtains a runner.
