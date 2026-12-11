# Event Sink in-flight handler-error regression — 2026-12-11

## Change

Added `TestNativeAutomationEventSinkInvokeErrorReleasesTemporaryReferenceAfterClose` alongside the existing panic-path regression.

The test blocks an event handler, closes the owning Go sink while native `IDispatch::Invoke` still holds its temporary reference, then allows the handler to return a concrete error. It verifies:
- the sink remains registered with exactly the in-flight Invoke reference after owner Close;
- Invoke returns E_FAIL and exposes the handler error in EXCEPINFO;
- the final temporary reference is released and the sink registry entry disappears.

Both in-flight tests now use `sync.Once`-guarded release functions deferred by the test. A failed assertion or timeout therefore cannot strand the callback goroutine waiting forever on its test gate.

## Commits

- Handler-error lifecycle regression: `b81a83ea2b1e614f9711914bb0c8540aa4f93db7`.
- Ensure callback gates are released on all test exits: `a8dbbe76463ffec987a495a75d496063291c2df2` and `525b2e4d453b664c792461438f66d4e7f4d44e28`.

## Validation

Actions run `48704805488` (#22740) failed both jobs. The Jobs API returned `steps: null`, no logs URL, and the job-log endpoint returned BlobNotFound (404). Thus there is no evidence the runner reached checkout, Go setup, gofmt, compilation, or tests. No pass is claimed. The workflow definition itself requests gofmt, full tests with coverage, race detection, vet, and Windows amd64/arm64 cross-compilation; native Windows tests also run in the Windows job when the runner starts.

## Next

- Add an end-to-end ConnectionPoint test that coordinates Unadvise with a callback already inside Invoke and verifies sink references through callback completion.
- Add a callback ByRef cleanup-failure integration case, checking that the native caller's storage is not used after Invoke returns and all retained cleanup work remains reachable.
- Diagnose why Actions jobs are failing before exposing any steps/logs; do not weaken quality gates to obtain a green badge.
- Resume broader VBA compatibility after this lifecycle boundary is proven.
