# Stable classification for Automation cleanup panics

Date: 2026-12-07

## Change

Added the exported runtime sentinel `ErrAutomationResourceCleanupPanicked`.

The resource cleanup boundary now classifies every recovered panic with this sentinel. When the panic payload implements `error`, the original payload is joined into the returned error so callers can independently use `errors.Is` against both the cleanup-panic category and the original cause. Non-error panic payloads retain their diagnostic text.

This keeps panic recovery retryable while making cleanup failure classification stable for Host Adapters and callers that need to distinguish a native cleanup panic from an ordinary returned error.

## Regression coverage

Added tests for:

- An error-valued panic during scope cleanup: both the sentinel and original cause remain discoverable.
- Failed cleanup remains owned and retryable; a later successful retry completes exactly once.
- A non-error panic payload is also classified with the sentinel and retains a diagnostic message.

## Validation status

The tests are committed but have not been executed locally in this session. The latest observed Actions run before this change failed before runner allocation: both Linux and Windows jobs reported runner ID zero and contained no test steps. A fresh Actions result for this commit is required before claiming test success.
