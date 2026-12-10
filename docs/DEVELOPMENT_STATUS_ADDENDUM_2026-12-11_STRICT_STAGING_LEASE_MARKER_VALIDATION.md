# Development status addendum — strict stale staging lease marker validation

Date: 2026-12-11

## Problem

The explicit stale-lease cleanup path decoded the marker with `json.Unmarshal`, but only validated its fields when decoding succeeded. A malformed/truncated marker therefore bypassed all ownership checks and could still authorize orphan cleanup and marker deletion when the caller supplied a non-empty verification string.

That contradicted the fail-closed recovery contract: operator verification is necessary, but it does not turn an unreadable or structurally invalid marker into a safely attributable lease.

## Change

`RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease` now refuses cleanup unless the marker:

- Decodes as the expected JSON structure.
- Uses supported version 1.
- Contains a positive PID.
- Names the exact canonical staging root being cleaned.
- Contains the expected 32-character lowercase hexadecimal lease token.
- Contains a parseable RFC3339Nano creation timestamp.

Malformed, incomplete, foreign-root, unsupported-version, and invalid-token/timestamp markers remain untouched. PID liveness is still not inferred; explicit external verification remains mandatory.

## Regression coverage

- Partial marker plus operator verification: rejected and bytes preserved.
- Empty/incomplete marker: rejected.
- Unsupported version: rejected.
- Missing PID: rejected.
- Foreign root: rejected.
- Invalid token: rejected.
- Invalid timestamp: rejected.
- Well-formed marker with explicit verification: removes only recognized orphan temp entries and the marker.

## Commits

- `758aeb25facc75c302d8d4fc7e2c62bbd5c7b911` — fail-closed marker validation.
- `5e5a368ef38abfbcc8e044246b82647f8d938b51` — regression tests.

## Validation

Not run locally in this session. No gofmt, build, unit-test, race, vet, Windows cross-compile, or Windows runtime pass is claimed. The latest Actions result must be inspected for actionable runner logs before treating the change as validated.

## Next

Run the targeted stale-marker tests on Linux and Windows, then the complete test/race/vet matrix. Continue with strict marker schema handling and recovery crash-boundary tests only after obtaining actionable CI output.
