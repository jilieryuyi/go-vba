# Session handoff: cross-process receipt publication serialization

Date: 2026-12-10

## Completed

- Added a separate-process regression for the file-backed receipt publication gate.
- Child process opens the same lease store and holds the OS-backed recovery gate while inside the publication callback.
- Parent attempts Lease Release and verifies that it cannot complete until the child publication callback exits.
- After publication and release, the successor acquires the operation with the next epoch.
- Added a dated development log.

## Commits

- `76b2fb6bf59cebae91d563e402fb1cdaf7f257cd` — cross-process publication gate regression.
- `15de05d31922a2197e80981f87087c9dc237488d` — development log.

Previous atomic publication implementation and handoff:
- `bee1b33fda63c62f9866b8ebbbc015acb4e9f0a4`
- `a2506c4eb51873098493f27a32229c467a369023`
- `5a996c373d883adbd3f3ebad472277c2b43b47d4`

## Validation status

No local Go test execution is available. Latest observed GitHub Actions runs for the prior commits ended before runner allocation (runner_id=0, zero steps). The newly added cross-process test has not yet been observed running on a CI runner. Do not claim it passed.

## Next steps

1. Inspect the new Actions run and confirm whether runners are allocated.
2. Execute the complete Go suite on Linux and Windows, including the native Automation job.
3. Make atomic receipt publication a documented/required capability for custom Lease Store implementations, while preserving deliberate compatibility tests for legacy test doubles.
4. Extend the test to race two separate recovery workers attempting receipt publication and verify that one stale epoch cannot publish after takeover.
5. Continue conflict-state crash recovery and dependency short-circuit tests.
