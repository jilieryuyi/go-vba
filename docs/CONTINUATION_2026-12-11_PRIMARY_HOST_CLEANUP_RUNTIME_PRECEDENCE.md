# GoVBA continuation — primary HostError precedence over cleanup RuntimeError

Added `TestMapErrorPrimaryHostErrorWinsOverLaterRuntimeCleanupError` in `internal/runtime/errors_wrapped_host_test.go`.

The regression complements the opposite precedence case:
- The primary operation is a typed Office `HostError` (4605, Document is locked).
- Deferred cleanup produces a later typed VBA `RuntimeError` (91).
- The mapped VBA-facing error must retain the primary host metadata, including Source, HelpFile, and HelpContext.
- Both the operation provider cause and cleanup cause must remain reachable through `errors.Is`.
- Both typed errors must remain discoverable through `errors.As`.

This defines both directions of the operation-versus-cleanup precedence matrix without discarding secondary diagnostics.

## Validation status

No Go test execution is available from this editing pass. The latest observed Actions jobs have no step summaries and no downloadable logs, so their failure is non-diagnostic. Do not treat this regression as passing until the focused runtime tests and full suite execute on a functioning runner.

## Next

Continue auditing transaction cleanup handoff and nested error aggregation together. In particular, preserve the immutable operation outcome while retryable cleanup obligations may later succeed.
