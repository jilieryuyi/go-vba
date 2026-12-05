# CI runner startup investigation — 2026-12-06

## Scope

Investigated the repeated failures of the Go 1.23 workflow after the nested ByVal object-forwarding regression test was added.

## Evidence

Workflow run: [47572172203](https://github.com/jilieryuyi/go-vba/actions/runs/47572172203)

The GitHub Actions jobs endpoint reports:

- Linux job `Test (Go 1.23)`: completed with failure.
- Windows job `Windows native Automation (Go 1.23)`: completed with failure.
- Both jobs have `runner_id: 0`, an empty `steps` array, and creation/start/completion timestamps within approximately two seconds.
- Neither job reached checkout, setup-go, formatting, tests, vet, or diagnostic artifact upload.

The workflow definition in `.github/workflows/ci.yml` is structurally ordinary: both jobs use GitHub-hosted runners (`ubuntu-latest` and `windows-latest`) and start with checkout. There is no evidence in this run that the Go source or tests were executed.

## Conclusion

This run is a runner/job provisioning failure, not a test failure. It provides no pass/fail evidence about the source tree. Do not attribute it to the nested ByVal implementation, and do not mark the regression as verified.

No workflow YAML change is justified by this evidence: changing test commands cannot repair a job that never receives a runner.

## Next actions

1. Retry the workflow on a later push or manual dispatch and inspect the jobs endpoint immediately.
2. If a runner is allocated, inspect the actual step output and uploaded `ci-diagnostics-*` artifact before changing code.
3. Keep implementation work moving independently of this infrastructure blocker; retain the explicit verification caveat until a Go 1.23 run executes.
