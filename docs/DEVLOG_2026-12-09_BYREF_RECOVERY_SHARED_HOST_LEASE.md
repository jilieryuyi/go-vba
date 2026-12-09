# Shared Host state with independent ByRef recovery leases

Date: 2026-12-09

Added a regression where two distinct argument references address the same underlying Host state but each acquisition yields an independent lease token. The first token's release fails once while the second token releases successfully.

The batch must retain only the first task. Retrying it releases its retained token without reacquiring, rewriting shared Host state, or replaying the completed sibling. Assertions cover the shared value and aggregate acquire/write/release counts.

The test intentionally does not deduplicate leases by shared storage identity: the recovery-lease capability currently exposes acquisition and release ownership, not a stable resource identity. Independent tokens must therefore be tracked per recovery task unless a future explicit identity/aggregation contract is introduced.
