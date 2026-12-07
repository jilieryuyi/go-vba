# Event handler panic containment (2026-12-07)

## Implementation

Added `invokeEventHandler` in `internal/interpreter/events.go`. It converts a panic raised by a host-side event callback into a contextual Go error (`event handler panic: ...`) so a plugin/host callback panic does not escape the interpreter's event-dispatch boundary as an uncontrolled panic. If the panic value implements `error`, the wrapper uses `%w` so callers can still inspect the original cause with `errors.Is` / `errors.As`.

`RaiseEvent` continues to stop dispatch on the first handler error, preserving the existing fail-fast behavior. The source object is not implicitly disposed by a callback panic.

## Regression coverage

Added `TestRaiseEventConvertsHandlerPanicToError` in `internal/interpreter/events_dispatch_test.go`. It verifies:
- panic becomes an ordinary returned error;
- an error-valued panic retains its identity for `errors.Is` / `errors.As` (test: `TestInvokeEventHandlerPreservesPanickedErrorIdentity`);
- later handlers in the same dispatch are skipped;
- the event source remains alive.

## Commits

- Implementation: `7e4b9f099b2af93798fbc8337f66929261cf043d`.
- Test: `3cbab01304258f9c2636eaa0b224c1020f67fc0e`.
- Test import correction: `9b09eee27ccccddc170418036dba6bc4b9fc72f7`.
- Error identity preservation: implementation `50c54b255a4118230f929e98d069a8b0210db4f4`, test `f3036d4fff1ff8159efaddbf3efed98a5afafe05`.

## Verification

Workflow lookup for the test commit: [{"id":47783226207,"name":"Go","status":"completed","conclusion":"failure","run_number":13241,"jobs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47783226207/jobs","logs_url":"https://api.github.com/repos/jilieryuyi/go-vba/actions/runs/47783226207/logs","workflow_id":434664864}]. A workflow run, if present, must be inspected for job-level results; no local Go test or race run was performed in this tool session.
