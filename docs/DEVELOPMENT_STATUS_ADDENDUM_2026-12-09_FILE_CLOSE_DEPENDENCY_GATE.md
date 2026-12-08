# Development status addendum — file-close teardown dependency gate

Date: 2026-12-09

## P10-15 — implementation

Implemented in the interpreter:

- EvaluationContext.Close now stops dependent Variant, frame, l-value, Static, and Environment teardown when CloseAllFiles reports any failed stream close.
- Failed file numbers remain registered through CloseFileNumber, so a later Close retries the same stream rather than reopening it.
- CloseAllFiles continues attempting every file number and aggregates all close errors with errors.Join instead of returning only the first failure.
- Added deterministic retry-close test streams and coverage for:
  - independent file handles still being closed after another handle fails;
  - only failed handles remaining registered;
  - retry closing the retained stream;
  - pending procedure frames and module Environment object references remaining alive until file closure succeeds.

## Validation

The changes are committed, but no local Go test/build execution is available through the connected GitHub operations. GitHub Actions must be checked before claiming the new tests pass. The tests do not simulate a real OS file lock or Windows Automation server; they verify interpreter ownership and retry semantics with deterministic in-memory streams.

## Remaining P10-15 work

- Verify the full matrix of file close failure combined with pending Host lease/enumerator/transaction cleanup.
- Verify a close callback that re-enters interpreter cleanup and registers additional obligations cannot cause premature closure.
- Inspect Static cleanup failure and ensure the corresponding Static Environment remains reachable on retry.
- Run focused and full Go 1.23 Linux/Windows suites, race, vet, and gofmt on functioning runners.
