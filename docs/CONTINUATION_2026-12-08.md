# GoVBA continuation log — 2026-12-08

This note supplements `DEVELOPMENT_STATUS.md`. It records the focused continuation commits from this session without rewriting the long-running status history.

## Host mutation batch recovery

- The repository already contains immutable, checksummed mutation-batch manifests, durable per-mutation receipts, idempotent publication, conflict detection, and read-only batch progress calculation.
- Hardened `LookupHostArgumentTransactionMutationBatchProgress` so it checks cancellation before calling a caller-supplied manifest store, immediately after manifest loading, and immediately after each receipt load. A canceled lookup returns an empty progress value rather than a partially accumulated snapshot.
- Added regression coverage for cancellation before the lookup starts and cancellation triggered during receipt loading.
- Commits:
  - `74d8d587d301dadacb9728e75ef445101ea7a828` — honor cancellation before reading batch progress.
  - `d7124e2862cdc020fa5cb67e890e4adffa126d7e` — pre-canceled lookup regression.
  - `e0aafc4b90eafa81b3ea18077014467d7a63a736` — discard progress after receipt-read cancellation.
  - `35bf9162463364d0a6686e0053abb65d9663cfa3` — cancellation-during-read regression.

## Validation

- GitHub Actions returned no workflow runs for the latest commit when queried through the repository integration.
- No Go compilation, unit-test, race, vet, formatting, or Windows Automation pass is claimed in this continuation.
- The recent repository history shows Actions runner initialization failures with empty step arrays; validation remains pending on a functioning runner.

## Next implementation batch

1. Add a batch-level recovery decision protocol that distinguishes incomplete, applying, applied, and conflict outcomes without implying cross-mutation atomic rollback.
2. Exercise cancellation and ambiguous outcomes at every durable boundary: manifest publication, receipt transition, Host Apply, and post-Apply observation.
3. Add cross-process contention and crash-restart tests for the complete manifest + receipt + adapter workflow.
4. Continue the language runtime work in parallel only after the recovery protocol's invariants are pinned down; do not rebuild the existing Go Office kernel. Office integration remains behind the Host Adapter.

- Follow-up test assertion cleanup: compare the progress counters and receipt length explicitly (the progress struct contains a slice and is not comparable). Commits: `3ee9a690113721422076ae9a3aefda928b7a2421`, `52a81272b4ee7db6565dbc90ced1000522271edb`.

## Latest CI observation

- Push run #16662 for commit `52a81272b4ee7db6565dbc90ced1000522271edb` completed as failure.
- Both jobs (`Windows native Automation (Go 1.23)` and `Test (Go 1.23)`) report `steps: null`; downloading either job log returns BlobNotFound. This is not evidence of a Go test failure and is not a passing validation result.

## Batch recovery state refinement

- Added an explicit `applying` batch status when one or more durable mutation receipts are in the Applying state.
- Status precedence is now: `conflict` first; otherwise `applying` when any mutation has an unresolved Applying receipt; otherwise `applied` only when every manifest sequence has an Applied receipt; all other combinations remain `incomplete`.
- This makes the critical crash-recovery distinction visible to callers: an Applying receipt is not proof of success or failure and requires fresh Host observation before retry.
- Added a progress regression that verifies one Applying receipt plus one missing receipt reports `applying`, then transitions to `applied` only after both receipts are terminal Applied.
- Commits: `2cc42618849d3023bbb963959d4c94f297b24e1e`, `b636bee6f3a1267535b6957add97587804769c53`.
- Validation has not yet been run successfully; CI runner/log availability remains unresolved.

## Audit cancellation boundary hardening

- `AuditHostArgumentTransactionMutationBatch` now checks cancellation before the registry read, immediately after the registry returns, after the manifest/receipt progress snapshot, and before returning a derived audit.
- If cancellation arrives during a caller-supplied registry read, the function discards the registry snapshot and returns an empty audit with `context.Canceled`; it does not continue into manifest/receipt I/O or expose a partial cross-store view.
- Added a regression using a registry wrapper that cancels immediately after `Get` returns.
- Commits: `87c7898c67bd49446bf79015563024962b52d44a`, `e721e4d7a7986b5f233bc359859f48acc05551f1`, `b82121e76aecb127b9871698609388e64f6fd241`.
- CI run #16670 failed with both jobs reporting `steps: null`; no test-step output was available, so this does not establish a source-level test failure or a successful test run.

## Cross-process mutation-batch recovery ownership

- Added `HostArgumentTransactionMutationBatchRecoveryLeaseStore` and a directory-backed implementation using operation-scoped lock files created with `O_CREATE|O_EXCL`. The lock key is derived from domain identity plus operation ID; the record binds the request fingerprint, process/host metadata, and a random ownership token.
- Added an opt-in coordinator constructor that requires a shared durable lease store. Both `RecoverPreparedBatch` and `RecordCommitDecision` hold the lease across their complete operation, including Host reconciliation, receipt auditing, and the irreversible Prepared -> CommitDecided transition. Existing constructor behavior remains backward compatible and does not claim cross-process serialization unless the lease-store constructor is used.
- Release verifies exact marker bytes before removal and syncs the containing directory. A replaced marker is never removed. Process crashes leave a stale marker and fail closed; there is no PID-based automatic reclamation. Explicit stale cleanup requires caller-supplied verification that the former owner is stopped.
- Added tests for same-process contention, child-process contention, crash-left marker cleanup, marker replacement, canceled acquisition, and coordinator integration.
- Commits: `2150ad706d517473b08a309f83bd9f1a8b34297e`, `5a2603714f0659b7221f7dc40c8ebb33cc8eeef9`, `b39ee672086a1352e790ef6364d255c7ea94cf6c`, `f70578037fe733617b448c82cec34ea814833b98`.
- Validation: no workflow run was returned for the final commit at the time of this update. Tests have not been executed in this environment. Cross-process safety assumes all writers use the same lease directory on a filesystem that provides reliable exclusive file creation and durable directory sync; this file lease is an operation mutex, not a fencing token understood by arbitrary Host adapters.

## Host-bound recovery ownership capability

- Added `HostArgumentTransactionFencedMutationAdapter`. A lease-backed coordinator now rejects adapters that implement only the legacy mutation interface.
- The coordinator binds the acquired lease's opaque ownership token to the adapter call and routes writes through `ApplyMutationWithLeaseToken`. Host implementations are required to validate the token against the currently active operation owner atomically with compare-and-apply; checking only in the GoVBA coordinator is explicitly insufficient.
- The file lease exposes its random per-acquisition ownership token through an optional provider interface. The token is unique, but is **not** a monotonic fencing epoch. This narrows the unsafe adapter contract and establishes Host-bound validation, but does not yet provide epoch-based fencing or protect against stores that cannot atomically validate current ownership at publication time.
- The test adapter implements the extended method and the coordinator integration test asserts that a non-empty token reaches the Host boundary.
- Commits: `e403799391b308d81627af71a628b66384bdd211`, `8b8a1bcb98e627126cb85b7d273526872ec318df`, `7435bf1a458c14b0bec5b27b3f6237eebf27f2af`, `cfcb5ebea3dd5178cd629f72ee21288864adb315`, `191f027f543ebff2accce049bcebc4fae24e863e`, `c193018bd83bd182e76a3e4ef3d3e27f2513c3b0`.
- Validation: tests have not been executed in this environment; no CI run has yet been observed for this batch.

## Persistent fencing epochs at the Host mutation boundary

- Extended the file-backed recovery lease record to version 2 with a per-operation `uint64` fencing epoch. Epoch allocation occurs only after the exclusive operation lock has been acquired. The counter is stored separately from the removable lease marker, written through a synced temporary file and atomic rename, and the containing directory is synced. A stale-lock cleanup therefore does not reset the epoch; failed/crashed acquisitions may consume an epoch, which is intentional.
- Added `HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider` and changed the fenced adapter contract to `ApplyMutationWithFencingEpoch(..., uint64)`. Lease-backed recovery now passes the persistent epoch to the Host mutation call.
- Added `ErrHostArgumentTransactionMutationStaleFencingEpoch` for Host adapters to report delayed stale-owner writes. The contract requires the Host to persist its highest accepted epoch and atomically compare the incoming epoch with that value in the same transaction as compare-and-apply. A local GoVBA check cannot provide fencing.
- Tests cover epoch 1 -> 2 monotonicity across normal release, persistence across verified stale-lease cleanup, corrupt counter fail-closed behavior, coordinator propagation, and rejection of a delayed epoch 8 after epoch 9 has been accepted by the Host test adapter.
- Commits: `eebf43e9a07e0a669534480247eceb3b0e6c99ba`, `1a77c41771ec8281732c6dc70712cc6cb349b112`, `325340c1fde7c90918271c3b9e9b4fefa2d8d27a`, `b8b106720c088ad543e23e1a36b953c4451d7702`, `dfb69641795fbc381ea4f29cb4fc3291f27b3358`, `e7c8f98a90180da43cfd2e42036dedc672138c02`, `5a64d802ee8382c270f49323dc08fe1b22e01b01`, `66ccf405848e8eb782bb69c4fcc76d29dc80199c`, `980a0d3dd7c746c577007dbe81e2312da44a8031`.
- Validation: source was reviewed through the GitHub file API, but tests have not been executed locally. No CI run has yet been observed for the final commit. File-backed epoch allocation assumes a single shared lease directory on a filesystem with reliable exclusive creation, atomic same-directory rename, file sync, and directory sync. The Host must independently persist and enforce its accepted epoch; the GoVBA lease file alone cannot fence a Host that ignores this contract.

## Mutation receipt fencing epoch propagation and audit

- Added `RecoveryFencingEpoch` to `HostArgumentTransactionMutationReceipt` as an optional JSON field so existing non-lease receipt flows remain compatible.
- Lease-bound adapters expose their active epoch to the mutation reconciler. New Applying receipts persist that epoch before Host mutation. When a new recovery owner resumes an existing Applying receipt, it first advances the receipt to its newer epoch; subsequent Applying/Applied/Conflict transitions retain the epoch.
- The append-only receipt journal now rejects per-receipt epoch regression. It permits an Applying receipt to advance to a higher epoch, but terminal Applied/Conflict receipts remain immutable.
- Batch progress lookup validates that receipt epochs do not decrease in manifest sequence order. This detects inconsistent histories such as an earlier mutation recorded by epoch 5 followed by a later mutation recorded by epoch 4.
- Added tests for receipt epoch persistence through coordinator recovery, epoch 1 -> 2 upgrade of an interrupted Applying receipt, per-receipt regression rejection, and cross-sequence regression detection.
- Also corrected the epoch counter's operation-key encoding to use the exact same Domain + NUL + OperationID key as the lease marker.
- Commits: `bfbcab9d8951ebad5150db76f9dd3337dfd15416`, `0124e7ce41cf394b4eeba16b900089ebfb24c825`, `a5ae9a5b11dbe8c60352aa89b8c580a53d4b101f`, `56dde9e6e5e5f046ae61b2db8a6b245952eda8ad`, `d66982452ab9fff2ecade2aec6348208fee0ff52`, `36e4fb859aa73be956a843816c92cfffbdcb0ea5`, `9f6f8111d0042f645cb424ae7e388d8febae50f2`, `0f3f823b5a4bd0a65d82e10233cf3b2e0dafa63e`, `831c8015f12e6d4d31e145087be7b544c967ffdc`, `857793408efe5c704fd1b1f22c6ee318527a91e8`, `f4fd52527a3b9256ea43bcabaa5711288fa24c0e`.
- Validation: code and test changes were inspected through GitHub file reads. Tests have not been executed locally, and CI results have not yet been obtained. Receipt epochs are a durable per-mutation history and consistency signal; the Host adapter remains the authoritative fencing enforcement point and must atomically reject stale epochs in the same transaction as the Host mutation.

## Operation-level fencing high-water enforcement and commit decision ownership

- Exposed `CurrentFencingEpoch` from the file-backed lease store. It reads the durable per-operation counter and fails closed on malformed counter data.
- Added an epoch-guarded receipt-store decorator used only by lease-backed recovery. Receipt publication must carry the exact current operation epoch and must validate the active lease marker's domain, operation, fingerprint, owner token, and epoch. This rejects writes after release, after a replacement owner is installed, or from an obsolete epoch. The guard checks immediately before delegating to the append-only receipt journal.
- Lease-backed coordinator construction now requires both durable high-water lookup and active lease validation capabilities. The lease-bound adapter still sends the epoch to the Host's atomic mutation boundary.
- Irreversible Prepared -> CommitDecided publication now revalidates the active lease capability and current operation high-water immediately before the registry compare-and-transition. The returned audit reports the epoch of the commit-decision owner; ordinary audits report the maximum epoch represented by their receipts.
- Added tests for wrong/released lease owner rejection, stale receipt epoch rejection, current-epoch receipt acceptance, and an end-to-end lease-backed recovery followed by a separately leased commit decision (receipt epoch 1, commit-decision owner epoch 2).
- Commits: `26206ced1bb52a13397ed0b7f48af68ef6c64d9a`, `b7ec6486de9d5b0de42c87948dc792e000079734`, `b672bc3313184769ca436b0fffe57ba5943c0941`, `d66338981c05f18a245322bbaae546627e013252`, `503650fdfd484230a4eee6a96b894c52edf17923`, `b4b7a2e8afb7b69db57e31963a64c850d3c8bbe4`, `bce7854dc76ed1e08f9b0abd6f47986fd9ae8523`, `ade5534ed8274311021f9f442252debcd6bae75b`, `1deabeb11b5923015b6e7f360618937147b15e74`, `6ab86234725d4a855c46852a756bc75f9fbd2f02`, `0b5c25bbcd0c0d5842ff0c0859506ca7488d6e46`, `161c7a18385459315f3776a6619997a9d9293c8d`, `5a3f99a9011dab9cafe07f4ba524dbbe580ad970`, `37d7e0d0a41ba7de49e0d3d0c2fd4c03b4f35e15`, `47fd16e4f0799663eb6e1e64acfaf9b7d061dada`.
- Important boundary: the receipt guard is a coordinator-side durable ownership check, not a substitute for Host-side atomic fencing. There is no cross-filesystem atomic transaction between the lease counter and receipt journal; the Host must continue to enforce the epoch in the same transaction as each Host mutation. A malicious or non-cooperating writer that bypasses the coordinator/store contract is outside this guard's protection.
- Validation: files and test changes were reviewed through GitHub reads. No local Go test execution has been performed. GitHub Actions run 48078779171 (including a retry of failed jobs) reported both Go 1.23 jobs as failed before exposing any steps; job summaries had `steps: null`, and log retrieval returned Azure `BlobNotFound`. This is an infrastructure/log-availability failure, not evidence of a source compilation or test assertion failure. The commit therefore remains unverified by CI.

## Registry-persisted recovery fencing epoch

- Added `RecoveryFencingEpoch` to `HostArgumentTransactionResolution`. The field is additive in the durable JSON record, so pre-existing records decode with epoch zero.
- Added `HostArgumentTransactionFencedOperationRegistry` and implemented atomic epoch-aware transitions in the memory, file-snapshot, and WAL registries. A fenced transition requires a positive epoch, rejects any epoch lower than the record's persisted high-water mark, and persists the accepted epoch in the same registry record/event as the state change.
- Lease-backed recovery coordinator construction now requires this registry capability. Its Prepared -> CommitDecided transition uses the epoch-aware API after revalidating the active lease token and lease-store high-water mark. It no longer falls back to ordinary Registry CAS when a recovery lease is configured.
- WAL history validation rejects recovery-epoch regression, including after replay and compact-baseline/tail validation. Mutation-batch audit now takes the maximum epoch across both mutation receipts and the durable operation resolution.
- Added a WAL close/reopen test proving CommitDecided and Epoch 12 survive restart and a delayed Epoch 11 transition is rejected. Extended the lease-backed integration test to assert that Commit Decision's epoch is present in the Registry resolution, not only the returned audit.
- Commits: `a63c335c0380a30b8331a001606ec16471ad3ef0`, `6aa7e5288a490feab491d7b45e2411508be251ef`, `7e4c6de6a7cc4b1f1cc3f6e1971836735f8cf961`, `2f48a2908c77f3f406957956884e36e0177e2cd5`, `0d34660eacf2b0b9f1bf5e746755505961bcb6ca`, `6b7f2bed595df1082e7a9cfb72a2f3cd4a12e5ed`, `092d0b7a8e373a0e9d27dc363c5a2068c0a1fce3`, `09133174ee8b1de04da35890eaabe53bfc33e574`, `48fc7f1ad5d750a02f1bc06be9a4bec6cdcb4090`, `b0ecc36a0bd49269018c02cb7435fb2edfee51fa`.
- Validation remains pending: no local Go toolchain execution has been performed in this session. The repository's recent GitHub Actions runs have been failing at runner/job initialization with unavailable logs; source-level pass/fail has not been established.
- Scope boundary: this makes Registry state transitions epoch-aware and durable; it does not make an arbitrary external Host write atomic with the Registry WAL. The Host adapter must still compare the incoming epoch against its own durable high-water mark in the same transaction as the Host mutation.

### Recovery epoch publication at lease acquisition

- Extended `HostArgumentTransactionFencedOperationRegistry` with `AdvanceFencingEpoch`. Each lease-backed `RecoverPreparedBatch` and `RecordCommitDecision` now validates the active lease token and lease-store high-water mark, then durably publishes the acquired epoch to the Registry before reading/reconciling receipts or attempting the commit decision.
- Implemented epoch publication in Memory, File snapshot, and WAL registries. WAL stores it as a same-state event; WAL history validation permits only a strictly monotonic epoch-only metadata change and continues rejecting other same-state metadata changes.
- The WAL regression now verifies Prepared at Epoch 12 is persisted before the CommitDecided transition, and rejects a delayed Epoch 11 publication and transition. The coordinator integration assertion verifies the Commit Decision result carries Epoch 2.
- Commits: `2dd01049ad2f90db6d6863f9fe72b4a25c5aaa23`, `19a24a036756862751ccb6a6ad139a32a25faf9c`, `18c612925cb7a6946a54872330418da880b77d37`, `bd17d07931618359dd4aef447aae877bdbbe7b97`, `8e9bffb1c670a56cfe70e14d878d81e78f5b6ea3`, `5eaf554e3baa188102f847271ae45ba6793d5e7d`, `6b2c1fe01355ceff05f6ee23e7773d08f7f68bd3`.

- Latest CI check for this batch: push run #16742 (`48080648053`) completed as failure. Both Go 1.23 jobs returned empty step arrays (`steps: []`) and no job logs URL. This is consistent with the repository's recent runner initialization/log-availability failures; it does not provide source-level test results.

## Close legacy Registry transition bypass for epoch-owned operations

- The previous epoch-aware API still had a bypass: once an operation had a positive persisted recovery epoch, callers could invoke the legacy `CompareAndTransition` or legacy Unknown -> Aborted evidence resolver. The Memory and WAL implementations now reject these legacy writes with `ErrHostArgumentTransactionMutationReceiptStaleEpoch`; File inherits the Memory guard through its atomic snapshot wrapper.
- The fenced transition API now requires an exact match with the Registry's already-published operation epoch. It no longer accepts a caller-supplied epoch greater than the persisted high-water mark; only the explicit epoch-publication step can advance the mark.
- Added `ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch` to the fenced Registry contract and implemented it for Memory, File, and WAL. The operation must be Unknown, the epoch must exactly match, authoritative abort evidence is validated, and the evidence/state/epoch are published together.
- Added cross-implementation conformance coverage proving that legacy state transitions and legacy abort resolution are rejected after epoch ownership begins, stale epoch 6 cannot transition an operation published at epoch 7, and epoch 7 cannot commit after epoch 8 takes over. The current owner at epoch 8 can complete the same Unknown -> Committed transition. Fenced Unknown -> Aborted is likewise accepted only at the current epoch.
- Added compile-time assertions that all three built-in Registry implementations satisfy the expanded fenced contract.
- Commits: `faa066c7c0a1d73e401c2da60a4afa25a42f7a10`, `122205ac84343dfad1b2c599a220400669c13f85`, `d00092b23610e872464f1c59afe60c64e343286d`, `043715c7bb7a2340733905157786ee3bf8cb91d0`, `726caf94b210c6d50107c343b7ad1ab7bd06b829`, `e35bda362601045a560e69ae73c4bb1db735e8c0`, `7bf3ff6728fa66634998d97a4c3b201a97998635`.
- Important behavior: the generic `HostArgumentTransactionRecoveryCoordinator` still uses legacy transition calls and therefore fails closed for an operation whose Registry record has a positive fencing epoch. A future lease-aware recovery coordinator entry point must validate the live lease/token/high-water before invoking the fenced APIs for CommitDecided -> Unknown, Unknown -> Committed, or evidence-backed Unknown -> Aborted. No generic coordinator fallback is permitted.
- Validation: source and conformance test changes were inspected through GitHub reads. No local `go test` execution was performed; recent GitHub Actions runs have returned failed jobs without any executed steps/logs, so source-level test status remains unverified.

- Follow-up review caught and fixed a WAL-only mismatch: the first WAL implementation still accepted an epoch greater than the published high-water, unlike Memory. WAL now also requires exact equality, and conformance coverage explicitly rejects both stale Epoch 6 and unpublished future Epoch 8 when the Registry high-water is 7.
- Additional commits: `a658a906f76ff6d429033a996bd1dd03c9ea8069`, `c36a6df83c9d069d257f4b310dff85baa917a79c`.
