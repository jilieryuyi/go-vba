# 2026-12-06 — CI diagnostic artifacts and runner-startup investigation

## Workflow change

Updated `.github/workflows/ci.yml` so both Linux and Windows jobs retain three diagnostic files:

- `gofmt.log`
- `go-test.log`
- `go-vet.log`

Each job uploads these files with `actions/upload-artifact@v4` under an `if: always()` step, with a 14-day retention period. Test and vet output is captured while preserving the command's exit status. The Windows formatting check uses PowerShell-native filtering rather than relying on shell-specific syntax.

## Runner investigation

The latest run for workflow commit `0b5bef2d` is `47571826195` (run number 8838). Both jobs failed within roughly two to three seconds of being marked started. The Jobs API reports:

- `steps: []`
- `runner_id: 0`
- `runner_name: ""`
- no job log URL

No artifacts were produced. This is evidence that the jobs did not reach their first workflow step or get assigned a runner; it is not evidence of a Go test failure. The new artifact steps therefore cannot help until GitHub starts a runner, but they will preserve diagnostics on the next run that reaches workflow execution.

## Verification limits

No local Go tests were run in this pass. The workflow YAML was reviewed after editing, but no successful Actions execution is available. Do not mark repository tests as passing.

## Next

- Retry the latest failed run and check whether a runner is assigned.
- If runner assignment succeeds, inspect the uploaded Linux and Windows diagnostics separately.
- Once CI is operational, run the full Go test and vet suites before changing interpreter behavior.
