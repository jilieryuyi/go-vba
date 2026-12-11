# GitHub Actions runner evidence — 2026-12-11

## Latest observed run

- Commit: `dba43edf6101c3f338843ed62097e51dfe8a430d` — `docs: attach latest event isolation CI runner evidence`.
- Workflow run: `48702143752` (run number `22704`).
- Workflow: `Go`.
- Both jobs completed with conclusion `failure`:
  - `Windows native Automation (Go 1.23)`, job `149704122975`.
  - `Test (Go 1.23)`, job `149704123296`.
- The available Jobs API response returned `steps: null` for both jobs and no job log URLs. The job-log endpoint therefore cannot provide source-level diagnostics through the current connection.

## Evidence boundary

This run does not establish that checkout, Go setup, formatting, compilation, tests, race detection, vet, or Windows Automation executed. It is not valid to classify the result as either a source-code test failure or a passing validation run. No test pass is claimed.

## Required next actions

1. Restore actionable Actions execution evidence: non-null job steps and retrievable logs for both jobs.
2. Once jobs execute, run the focused lifecycle and event-callback tests, then the complete Go 1.23 matrix: `gofmt`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and Windows native Automation.
3. Preserve any real source-level failure logs and fix the underlying issue; do not weaken tests or skip checks to obtain a green workflow.
4. Continue implementation audits independently of the runner issue, but keep every unexecuted test explicitly marked unverified.


## Retry status

The failed jobs were re-queued once using GitHub Actions' failed-job rerun operation. The latest-attempt Jobs API now reports both jobs as `queued`:

- Windows job: `149705307937`.
- Go test job: `149705308499`.

The retry also completed with both jobs failed. The latest-attempt Jobs API still returned `steps: null` and no log URLs for job IDs `149705307937` and `149705308499`. Re-running the jobs did not restore actionable execution evidence. Validation remains pending; no Go command result or test pass can be claimed.
