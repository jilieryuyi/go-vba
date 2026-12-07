# Resume label unwinds nested For Each and With scopes

Date: 2026-12-07

## Coverage

Added `internal/interpreter/resume_label_unwinds_nested_foreach_with_test.go`.

The regression raises an error inside a `With` scope nested in a host-backed `For Each`, handles it with `On Error GoTo`, and executes `Resume Finished`. It asserts that execution jumps to the requested label rather than replaying the failed statement or resuming the enumerator; the loop tail is skipped, the enumerator is created only once, the saved With receiver stacks are empty, and one-shot continuation/retry/GoSub recovery state is discarded. The original Err number, source, and description remain observable.

Commit: `35b8c8cf`.

## Verification

Not verified locally. No successful gofmt, compile, focused test, full test, race, vet, or Windows Automation result is claimed. The repository's recent Actions runs have repeatedly failed before allocating runners (`runner_id=0`, no job steps); this test needs a runner-backed result.

CI run `47784758314` (#13270) completed with both Windows native Automation and Go Test jobs failing before any steps were created (`steps: null`, `logs_url: null`). A failed-job rerun request was accepted; this is not yet a passing validation result. Root cause remains unknown.
