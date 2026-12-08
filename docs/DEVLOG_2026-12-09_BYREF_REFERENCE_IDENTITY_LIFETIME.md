# P10-6 — retained ByRef reference identity and lifetime contract

Date: 2026-12-09

## Findings

- `ArgumentReferenceIdentity` is explicitly scoped to one invocation. It is an alias-detection token, not a durable locator and must not be re-sampled to redirect a retained compensation task.
- A pending compensation task stores the exact `runtime.ArgumentReference` object that failed restoration. Retry must continue through that retained object.
- This alone cannot prevent an adapter from mutating/rebinding the wrapper's underlying target. Therefore the reference contract now states that a reference retained by pending compensation must remain usable and bound to the same logical storage location until resolution. Adapters should use immutable-target reference wrappers and manage underlying storage lifetime independently.

## Regression

`TestHostByRefRecoveryUsesRetainedReferenceNotInvocationIdentity` changes the adapter's invocation identity after queuing a task, retries the task by ID, and verifies that the original retained reference receives the restore while a replacement reference remains untouched.

## Scope boundary

This does not create a process-wide identity registry and does not claim to pin Host storage automatically. `ArgumentReferenceIdentity` remains invocation-scoped. A future explicit recovery-lease capability would be required for adapters whose storage cannot naturally outlive the wrapper; the current interface has no such lease contract, so this change makes the existing lifetime obligation explicit rather than pretending a transient identity token can provide ownership.

## Commits

- Regression: `784b1ba0e5c2fd7c455b58fe7c42fa2e5d1cfe31`
- Reference lifetime contract: `34bcd474fd297204a1dd233c02f5c0f3689069df`

