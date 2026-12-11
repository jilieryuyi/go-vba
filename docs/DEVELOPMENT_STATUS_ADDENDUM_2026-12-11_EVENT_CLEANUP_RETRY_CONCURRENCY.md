# Native event-source cleanup retry serialization — 2026-12-11

## Change

Serialized `NativeAutomationEventSourceCleanupError.RetryCleanup` with a per-error mutex. This error can be retained by subscription rollback and later retried during Context teardown; without serialization, concurrent callers could race while Unadvise, ByRef cleanup, connection-point Release, and sink Close mutate the same retained owners.

After all cleanup stages succeed, the error now clears its retained Apartment reference along with the subscription, connection point, and sink. If any stage fails, the still-owned resources remain available for a later retry.

Added `TestNativeAutomationEventSourceCleanupErrorSerializesConcurrentRetries` in `internal/runtime/automation_connection_point_windows_test.go`. Sixteen concurrent retry callers share one cleanup error; the regression asserts one connection-point Release, final sink/point closure, owner-reference clearing, and Release affinity to the source STA.

## Commits

- Implementation: `13b70d2aa94df8c02364c36f9d837efdc0045f21`.
- Regression: `8e87370bb824cfa9c9b152b882ec28c1c18c5350`.

## Validation

The regression is committed but has not been executed locally. Previous Actions jobs for this repository have repeatedly failed before exposing job steps or logs; do not interpret those failures as Go test results. Formatting, compilation, focused Windows execution, full tests, race detector, and vet remain unverified.

## Next

- Obtain actionable Windows Actions logs and execute the focused cleanup retry regression.
- Run the full Go 1.23 quality matrix, including Windows native Automation.
- Continue with the higher-level `NativeAutomationEventSource.SubscribeAutomationEvent` ByRef cleanup retry test after validation infrastructure is available.
