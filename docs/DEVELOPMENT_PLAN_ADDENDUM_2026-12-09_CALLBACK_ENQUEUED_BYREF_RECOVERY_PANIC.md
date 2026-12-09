# Development addendum — callback-enqueued ByRef recovery followed by panic

Date: 2026-12-09

- [x] Add a regression test where a Host ByRef restore callback enqueues a second recovery obligation on the same class instance and then panics.
- [x] Assert the active task remains Failed with panic metadata and its attempt count is preserved.
- [x] Assert the callback-enqueued task remains Pending, is not attempted in the interrupted pass, and retains FIFO position.
- [x] Assert a later retry completes both obligations without losing either task.
- [ ] Obtain executable Go test output for the focused test and full suite.

Implementation commit: `eb7c8bd338a8eddf2fff180aa6b1d79cd4de7fe7`.

CI run: https://github.com/jilieryuyi/go-vba/actions/runs/48244012882

CI observation: both Go 1.23 jobs terminated before any job steps were reported (`steps=[]`, runner ID 0). This is an infrastructure/runner-startup failure signal, not evidence that the Go test passed or failed. Keep the code unverified until a runner executes the workflow.

Acceptance: a panic must not erase work published by the callback that panicked; only the in-flight task is marked Failed, and newly published tasks remain retryable on a subsequent pass.
