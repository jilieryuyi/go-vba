# GoVBA continuation — COM event sink Invoke lease during Close

Date: 2026-12-11

## Change

Added `TestNativeAutomationEventSinkInvokeLeaseSurvivesConcurrentClose` to
`internal/runtime/automation_event_sink_windows_test.go`.

The test deterministically blocks an event handler after native Invoke has
entered it, closes the owning sink reference while the callback is still in
flight, and checks both sides of the lifetime boundary:

- the native sink state remains registered while Invoke owns its temporary
  callback lease, even after the owner calls Close;
- after the handler resumes and Invoke returns, releasing the final callback
  lease removes the native sink state.

This complements the existing test that a separately acquired temporary COM
reference survives Close. It specifically exercises the internal Invoke lease
used to protect callback metadata and native allocation lifetime.

## Validation status

This is regression coverage committed to the Windows/amd64 test suite. It has
not been executed in this editing pass. Recent GitHub Actions runs have failed
before assigning runners: both jobs report empty step lists, and therefore
provide no compilation or test evidence. Do not treat this test or the current
branch as verified passing.

Required validation remains:

- `gofmt -l .`
- focused Windows/amd64 event sink tests, including
  `TestNativeAutomationEventSinkInvokeLeaseSurvivesConcurrentClose`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- Windows amd64 and arm64 test-binary cross-compilation
- native Windows Automation CI

## Next

Continue with deterministic Unadvise-versus-in-flight-Invoke coverage at the
connection-point subscription layer. Verify that Unadvise does not release the
sink's final external reference before the callback has returned, including
handler error and panic paths. Preserve retryable cleanup ownership if native
release fails.
