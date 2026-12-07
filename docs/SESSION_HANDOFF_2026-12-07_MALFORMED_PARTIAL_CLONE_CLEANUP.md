# Session handoff — malformed partial Automation clone cleanup

Latest additional regression: `internal/runtime/automation_value_partial_clone_contract_test.go` (commit `154c09d8159cf3b839c61558fb174d979d458622`).

It verifies cleanup retention when a provider returns a non-nil, closeable but contract-invalid clone together with an error, and its first Close fails.

The production fix remains in `internal/runtime/automation_value.go` (commit `2fbfecc06a1d1cb0b51dc7c9a8bee14202c00553`).

Next: continue auditing native Windows VARIANT/SAFEARRAY conversion, especially re-entrant COM Release callbacks while native SAFEARRAY locks are held. Do not claim tests passed until real job steps/logs or a local Go runner are available.
