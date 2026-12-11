# ConnectionPoint Unadvise during in-flight Invoke — 2026-12-11

Added a Windows/amd64 integration regression in `internal/runtime/automation_connection_point_windows_test.go` for the complete sink-reference sequence:

1. Advise retains the native event sink reference.
2. A native Invoke enters and blocks inside its handler, holding its temporary Invoke reference.
3. Unadvise drops the connection point's retained reference and clears the subscription cookie.
4. The sink owner closes while Invoke is still in flight.
5. The test asserts the sink remains registered with exactly the temporary Invoke reference.
6. Releasing the handler lets Invoke return successfully and the final reference removes the sink state.

The fake connection point models COM's Advise/Unadvise AddRef/Release ownership explicitly. The test also closes the connection point after successful Unadvise and includes a deferred sink close for cleanup.

- Test implementation commit: `ed39e7e075c8656822a7e18f99f1a3281e60b961`.
- Cleanup hardening commit: `1efa56c1cff452d4a911143f0db24bb5edbdbe11`.
- Actions run `48705270983` (#22746), associated with the initial test commit, completed both Go 1.23 jobs as failures with `steps: null` and no log URLs. This is not evidence that formatting, compilation, or tests ran. The cleanup-hardening commit has no associated push run visible through the available workflow-run query.
- No local Go execution was available. The regression is authored but remains unexecuted and unverified.

Next: run the focused Windows native Automation test and full quality matrix when a runner is assigned; then add ByRef resource cleanup failure integration coverage for an event callback unwinding through Unadvise/Close.
