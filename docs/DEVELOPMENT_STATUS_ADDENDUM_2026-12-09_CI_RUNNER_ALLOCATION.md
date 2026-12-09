# GoVBA CI runner allocation incident — 2026-12-09

## Affected commits

The commits below triggered the existing .github/workflows/ci.yml workflow:

- 21eec5c3cdf1e625fcd953ea28c484048587fcb3 — Context.Close partial Host ByRef recovery test.
- 750303dc87ae48bae0a48e0e6bc20d1b135dc914 — corresponding development status note.

## Observed result

The latest run was 48333200957:

- Workflow: Go
- Workflow URL: https://github.com/jilieryuyi/go-vba/actions/runs/48333200957
- Both Linux and Windows jobs concluded failure.
- Both jobs reported runner_id: 0, empty step lists, and completed within a few seconds.
- A rerun was requested; attempt 2 produced the same runner-less failure.

This is evidence that the jobs failed before a runner started. It is not evidence that Go compilation, tests, formatting, race detection, or vet failed. No test step ran in the reported job records.

## Validation status

- GitHub source files and commits are present.
- CI execution is currently blocked before job steps by runner allocation/initialization.
- Do not mark the newly added tests as passed or failed based on these runs.
- Recheck Actions availability and obtain a run with non-empty job steps before using CI as code validation.

## Next action

Once a runner starts, inspect the gofmt, go test, go test -race, and go vet steps separately. If those steps expose source failures, fix those before expanding lifecycle coverage.