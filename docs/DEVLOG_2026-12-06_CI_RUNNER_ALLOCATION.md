# 2026-12-06 — CI runner allocation diagnosis

## Evidence

The latest push run for `f57919a7cbd9d81119ca84a54a1b5ee74ebd4d91` is run `47562509390`.

Both jobs were created and marked failed within approximately two seconds:

- Linux job `145806792232`: `runner_id=0`, empty runner name, `steps=[]`
- Windows job `145806792044`: `runner_id=0`, empty runner name, `steps=[]`

This is materially different from a test command failing after a runner starts. There is no recorded checkout, setup-go, formatting, test, or vet step. The job log endpoint also has no log object.

## Diagnosis boundary

The available Actions metadata establishes that neither job reached an observable step and that no runner identity was assigned. It does not establish why GitHub failed to assign a runner. Do not classify this as a Go source regression, a Windows Automation failure, or a specific billing/permissions problem without an explicit runner error message.

The workflow definition already includes `workflow_dispatch`, so a manual trigger does not add a new diagnostic capability by itself.

## Engineering decision

- Keep source changes separate from infrastructure diagnosis until the CI runner can execute jobs.
- Do not mark tests as passed based on missing steps or logs.
- Once Actions can allocate runners, use the existing Linux job as the first full validation gate: `gofmt -l .`, `go test ./...`, and `go vet ./...`; then validate Windows-specific Automation behavior on the Windows job.
- If the runner allocation problem persists, inspect repository Actions settings and the GitHub Actions usage/billing or policy notices in the repository owner account. Those account settings are not readable through the repository file interface used for this diagnosis.

## Runtime development boundary

GoVBA remains an independent VBA language runtime implemented in Go. It must not recreate the user's existing Go Office kernel. Office integration remains a later Host Adapter concern.
