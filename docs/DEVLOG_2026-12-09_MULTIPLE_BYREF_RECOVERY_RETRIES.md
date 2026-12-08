# Multiple retained Host ByRef compensation retries

Date: 2026-12-09

Added `TestHostClassByRefMultipleCompensationsRemainRetryableAcrossFailures`.

The regression forces a third destination's publication to fail after the first two have committed. Both earlier restore callbacks fail, creating two retained recovery entries. The first explicit retry fails again for both entries; the second retry succeeds.

Assertions cover preservation of all initial commit/restore causes, exact pending counts (2 → 2 → 0), and restoration of all three caller locations to their original values. This verifies that a retry failure does not discard previously retained work and that a later retry drains the queue.

Validation remains pending a usable Go 1.23 CI runner. The recovery queue is still in-memory and does not provide crash durability or atomic multi-location publication.
