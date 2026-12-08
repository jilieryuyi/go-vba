# Mixed Host / UDT / array ByRef chain

## Change

Added `TestHostMemberUDTArrayNestedFieldByRefAliasChain` in
`internal/interpreter/host_udt_array_byref_chain_test.go`.

The test follows a single assignable expression across these storage layers:

`root.Child.Record.Items(0).Payload.Value`

- `root.Child` is a Host-provided nested object member.
- `Record` is a UDT exposed through a Host member.
- `Items` is a UDT array field.
- `Items(0)` selects an array element.
- `Payload.Value` traverses nested UDT fields.

The same final scalar location is supplied twice to a procedure as ByRef parameters. The procedure mutates the first alias and then reads/writes through the second.

## Expected invariants

- Both source occurrences resolve to the same logical storage location.
- Each explicit Host getter executes once; alias handling does not reevaluate the receiver chain.
- Both ByRef parameters observe the same mutation history.
- The modified UDT is committed through the Host setter once.

## Validation status

The regression, development-plan entry, and this log are committed. The GitHub Actions environment has repeatedly reported runner-allocation failures (runner ID 0 with no executed steps); this test is therefore not claimed as passing. Focused and full-suite execution remain required.


## Multidimensional extension

Added `TestHostMemberMultidimensionalUDTArrayNestedFieldByRefAliasChain`.

The test repeats the same mixed storage path with a two-dimensional UDT array field and explicit bounds `1 To 1, -1 To 0`. The source addresses `Items(1, -1)` twice as ByRef arguments. It verifies the two references alias the same nested scalar, the negative lower bound is respected, each explicit Host getter runs twice in total (once per source occurrence), and the Host UDT is committed once.

This is committed regression coverage, not a passing-test claim: Actions runners continue to terminate before job steps start.


## Assertion correction

A review against the existing duplicate-alias regression showed that the expected scalar value must be **6**, not 8. Starting at 2, the first ByRef assignment changes the shared location to 3; the second statement then reads 3 through both aliases and stores 6. Corrected both one-dimensional and multidimensional mixed-chain assertions accordingly. Also removed an unused local type reference from the first test, which would otherwise prevent compilation. These corrections are committed; CI execution is still required.


## Indexed external Property boundary

Added `TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain` to cover a distinct adapter boundary: a registered Automation indexed Property Get returns a UDT, and the caller passes a nested scalar field from that UDT to two ByRef parameters. The matching indexed Property Put is responsible for committing the changed UDT back to the same indexed location.

The test asserts two explicit receiver/Get evaluations, two write-through Property Puts for the two ByRef assignments, and a final nested scalar value of 6. The expected value follows the existing duplicate-alias semantics: starting at 2, the first assignment stores 3, then both aliases observe 3 and the second assignment stores 6.

During review, the multidimensional Host/UDT test's expected value was also corrected from 8 to 6. No test-pass claim is made until Actions runs actual test steps.


## Indexed Property Put failure during nested UDT ByRef write-back

Added `TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext`. It uses the same Automation indexed Property Get → UDT → nested scalar ByRef chain, but makes the matching Property Put return a structured Host error.

The regression checks that the error number reaches VBA's `Err.Number`, `On Error Resume Next` continues to the next statement, the failed Put is not retried, the original stored UDT remains unchanged, and interpreter execution/call stacks are restored. The test is committed but not yet claimed as passing; actual runner execution is still required.


## Multi-frame ByRef forwarding

Extended `TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain` so the two independently captured nested UDT-field aliases are forwarded through two additional VBA procedures before reaching the mutating procedure. All three procedure signatures use ByRef parameters.

The existing dispatch and storage assertions remain in place: two explicit receiver evaluations, two indexed Gets, two write-through Puts, and final value 6. This specifically exercises alias identity across nested procedure frames rather than only within a single call boundary. CI execution remains pending because the hosted runners have not started any job steps.


## Recursive forwarding across an external indexed UDT l-value

Strengthened `TestIndexedExternalPropertyUDTNestedFieldByRefAliasChain` again: the outer forwarding procedure now recursively calls itself with both l-value aliases still declared ByRef, using a ByVal depth counter. At the deepest activation it forwards the same references through the intermediate procedure into the mutator.

This combines recursion with the external indexed Property Get → UDT → nested scalar-field boundary. The test retains the original receiver/Get/Put counts and final shared value assertion. The change is committed as regression coverage only; Actions must execute actual Go test steps before it can be considered validated.


## Recursive frame unwind when an indexed UDT ByRef write-back fails

Extended `TestIndexedExternalPropertyUDTByRefPutFailureRespectsResumeNext` with a recursive forwarding procedure. Both nested UDT-field aliases cross three recursive activations before reaching the mutator; the caller's `On Error Resume Next` remains the handler for the failed indexed Property Put.

The existing assertions continue to require exactly one failed Put, preservation of the original stored UDT, delivery of the Host error number to `Err.Number`, continuation at the next caller statement, and clean execution/call stacks. This is committed regression coverage only. The latest Actions run still reports failed jobs with no executed steps, so no test-pass claim is made.


## Reuse the EvaluationContext after recursive ByRef failure

Extended the indexed UDT Property Put failure regression to reuse the same `EvaluationContext` after the first invocation is handled by `On Error Resume Next`. The test then makes the Host Property Put succeed and repeats the same recursive ByRef call.

The second invocation asserts fresh receiver/Get evaluation counts, exactly three total Property Put attempts (one rejected write followed by two successful writes), the expected final nested scalar value, and clean execution/call stacks again. This guards against stale frame, error-handler, or invocation-local reference state leaking across calls. Test execution is still pending a GitHub Actions runner that actually starts job steps.


## Recoverable operation fingerprint namespace coverage

Added a table-driven regression for the Host invocation fingerprint. In addition to the existing metadata and target-location checks, it independently changes the coordinator identity, transaction domain, operation kind, module name, and procedure name; every change must produce a distinct non-empty fingerprint.

This protects the idempotency key boundary: a coordinator must not treat the same caller-supplied OperationID as the same logical operation when its execution namespace or target procedure differs. The fingerprint intentionally does not include opaque adapter handles or mutable ByRef values; callers supply deterministic metadata for semantic request inputs outside the invocation identity envelope.


## Mutation recovery cancellation boundary

Fixed a write-side cancellation gap in `ReconcileHostArgumentTransactionMutation`. When a durable `Applying` receipt already exists, the Host observation can block or outlive the caller's cancellation. The executor now rechecks `ctx.Err()` immediately after the observation and before any subsequent receipt publication or `ApplyMutation` call. Cancellation leaves the durable receipt in `Applying`; a later recovery attempt must re-observe Host state before deciding whether to retry.

Added `TestMutationExecutorDoesNotApplyWhenContextIsCancelledDuringObservation`, which cancels the context from inside `ObserveMutation` and verifies that no Host write is attempted and the durable receipt remains recoverable.


## Receipt-publication race cancellation recheck

A second cancellation boundary existed in the initial-receipt race path. If a worker lost the first `Applying` receipt publication race, it reloaded the winning receipt and performed a fresh Host observation. That second observation could also outlive cancellation. Added the same cancellation guard after this re-observation and before any conditional Host apply.

Added `TestMutationExecutorDoesNotApplyWhenCancelledDuringReceiptRaceReobservation`. The test store simulates another process winning the initial durable receipt publication; the adapter cancels the context during the required second observation. The executor must return `context.Canceled`, issue no Host apply, and leave the durable receipt in `Applying`.

The cross-process write-safety boundary remains the adapter's conditional `ApplyMutation` contract: the Host itself must atomically compare ExpectedBefore/ExpectedAfter and make the mutation idempotent. Receipt publication alone is not a distributed lock and does not serialize external Host side effects.


## Host mutation compare-and-apply contract

Clarified the adapter boundary in `HostArgumentTransactionMutationAdapter`: `ApplyMutation` must implement atomic compare-and-apply against authoritative Host state, not a separate Observe-then-write sequence. It may publish only from `ExpectedBefore`, must treat `ExpectedAfter` as an idempotent no-op, and must reject every third state. Adapters should derive `HostArgumentTransactionMutationIdempotencyKey` and use it with their durable Host-side deduplication facility. The receipt journal is a recovery record, not a distributed lock.

Expanded idempotency-key regression coverage to verify that the key changes across transaction domains and request fingerprints, in addition to operation identity and mutation sequence. This ensures the adapter's durable deduplication scope cannot accidentally collapse semantically distinct Host operations.


## Batch commit-decision cancellation boundary

Found a cancellation window in `RecordCommitDecision`: the coordinator audits the operation registry, immutable manifest, and all mutation receipts before making the irreversible `Prepared → CommitDecided` transition. Cancellation could arrive during the final durable receipt read, after the audit had effectively completed but before the registry compare-and-transition. The coordinator now rechecks `ctx.Err()` immediately at the decision boundary and refuses to publish the commit decision for a cancelled caller.

Added `TestBatchCommitDecisionDoesNotPublishAfterAuditCancellation`. It first recovers a fully Applied batch, then cancels the context from the final receipt-store read during the commit audit. The test verifies `context.Canceled` and that the registry remains `Prepared` with no recorded commit decision.


## Concurrent batch commit-decision winner recovery

Hardened `RecordCommitDecision` against a concurrent worker winning the registry compare-and-transition after this worker completed its Applied-batch audit. A failed CAS now triggers a fresh audit against the registry, immutable manifest, and durable receipts. The call is treated as successful only when the fresh snapshot is consistent, every mutation remains Applied, and the registry is already `CommitDecided` or `Committed` with its irreversible decision marker recorded. Other races and inconsistent snapshots remain errors.

Added `TestBatchCommitDecisionReconcilesConcurrentCASWinner`, which simulates a registry transition becoming durable while its caller receives a conflict response. The coordinator must reload and verify the durable winner rather than incorrectly reporting that the commit decision failed.


## Manifest publication cancellation semantics

Aligned the file-backed batch manifest store with the receipt journal's ambiguous-publication contract. Once the immutable manifest link is published, the directory sync is always completed; after that durability attempt, the store now rechecks the caller context and reports cancellation rather than silently returning success. This preserves the important distinction between a failed pre-publication operation and a possibly durable publication whose caller must reload before retrying.

Added `TestFileMutationBatchManifestStoreReportsCancellationAfterPublicationSync`: the injected directory-sync hook cancels the context after publication, the save reports `context.Canceled`, and a fresh context can reload the exact manifest and complete an idempotent durability retry.


## Validate recovery dependencies before publishing the manifest

Fixed an API-boundary side effect in `ReconcileHostArgumentTransactionMutationsWithManifest`: it previously persisted the immutable manifest before the downstream reconciler discovered a missing receipt store or Host adapter. The entry point now validates context, manifest store, receipt store, and adapter—and checks cancellation—before creating or publishing any manifest.

Added `TestReconcileMutationBatchValidatesDependenciesBeforeManifestPublication` for both missing dependencies. Each case asserts the call returns `ErrInvalidHostArgumentTransaction` and leaves the manifest store untouched.
