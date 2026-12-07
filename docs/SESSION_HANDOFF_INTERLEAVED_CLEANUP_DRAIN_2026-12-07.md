# GoVBA session handoff — interleaved cleanup drain — 2026-12-07

## Project invariants

- Repository: `jilieryuyi/go-vba`, branch `main`.
- Implement the VBA language/runtime in Go; do not recreate the user's existing Go Office kernel.
- Office integration is a future adapter layer.
- Keep batches substantial and add regression coverage. Do not claim tests passed unless executed.

## Latest commits

- `ea091f24a470a776f763ec0437d019c24665d33d`: interleaved mixed cleanup retry regression.
- `9415c1f65ea531a4cc373befc5ac36c2f5003903`: development log.

The test creates a mixed acquisition sequence (owner, clone, owner). The newest owner's first cleanup callback re-enters transaction cleanup, enqueues the same new clone cleanup twice, then returns a transient error. Assertions cover:
- Reentrant status is `(false, nil)`.
- Original detached batch preserves LIFO order.
- Duplicate clone enqueue is coalesced.
- Failed owner retains its original sequence.
- New clone and failed owner are processed in correct order on retry.
- Both pending queues and both sequence maps are empty after completion.
- Lifecycle status remains Committed and reports cleanup complete.

## Validation

No local Go toolchain execution was available. Run Go tests, race detector, vet, and Windows native Automation workflow when a runner is available.

## Next

1. Inspect transaction Commit/Rollback state transitions under cleanup errors and panic.
2. Add lifecycle tests ensuring committed business outcome is not reverted by cleanup retry and rolled-back outcome remains rolled back.
3. Review duplicate enqueue of an obligation while that exact obligation is detached/in-flight; current de-duplication scans queued entries, so an in-flight identity may be re-enqueued. Decide whether an explicit in-flight set is warranted and test before changing production code.
4. Then continue the interpreter call-frame ownership boundary.
