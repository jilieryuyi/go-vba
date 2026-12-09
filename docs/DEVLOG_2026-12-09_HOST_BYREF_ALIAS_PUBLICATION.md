# Host ByRef alias publication — 2026-12-09

## Change

The Host procedure invocation path now publishes staged alias values through `variable.publishStagedAliasSnapshot` instead of assigning directly to each alias cell's internal `value` field.

- Host procedure parameter cells are associated with their owning `EvaluationContext`, so retained cells enforce the same closing/closed guard as other context-bound proxies.
- The cell that initiated an assignment does not advance its revision a second time; `assignValue` has already advanced it.
- Other cells representing the same staged Host location advance their own revision when the shared staged value changes.
- Publication errors are returned through the write callback rather than silently ignored.

Commit: `31d262428387e0f089b9649e143d6f0b11801cfe`.

## Verification status

The change was committed directly to `main`. No local Go test execution was available in this workflow. The commit currently has no reported status checks, and the push workflow lookup returned no runs. Do not describe the change as tested or CI-passing.

## Required follow-up

1. Add an end-to-end Host procedure test with two distinct reference wrappers sharing one stable identity; verify both aliases observe the staged value and each revision advances exactly once.
2. Verify the writer cell's revision advances once, not twice.
3. Verify a retained parameter cell rejects publication after its owning context begins closing.
4. Exercise transaction-coordinator and non-transaction write-back paths separately. Do not assume this local staged-cell synchronization is the same as coordinator commit publication.
5. Re-run `gofmt`, `go test ./...`, and `go vet ./...` in an actual Go runner before marking the change verified.

## Architecture boundary

GoVBA remains the VBA language runtime. Office document and application kernel functionality stays in the user's existing Go Office kernel and is integrated later through a Host Adapter.
