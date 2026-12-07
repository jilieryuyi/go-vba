# 2026-12-07 — Concurrent owned-reference snapshot coherence

## Coverage

Added `internal/runtime/automation_owned_reference_concurrent_read_write_test.go`.

One writer performs 500 sequential writes where each value equals the expected post-write cell version. Four concurrent readers repeatedly capture owned snapshots. Every returned snapshot must pair its value with the version captured under the cell lock; no reader may observe a value from one publication with another publication's version.

The test also checks the final value/version pair and closes every independently owned read snapshot.

## Verification

Regression test committed. Execution remains unverified while GitHub Actions jobs fail before runner allocation; a queued workflow should be monitored for an actual runner-backed test result.
