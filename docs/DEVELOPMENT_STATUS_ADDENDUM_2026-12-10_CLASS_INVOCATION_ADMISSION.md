# Development status addendum — Class invocation admission

Date: 2026-12-10

## Change

Added `TestClassInvocationAdmissionSeparatesDisposalAndTerminationPermit` to lock down the admission contract at the class-instance invocation boundary.

The regression verifies three distinct states:

1. Once disposal is admitted, ordinary invocations are rejected with `ErrObjectDisposed` and do not increment `activeInvocations`.
2. While `Class_Terminate` is active, an external/Host caller cannot borrow the termination exception; only the explicit termination-permitted entry point can enter.
3. The internal class call frame may make nested ordinary calls during termination.

This complements the Static admission tests: the Static registry may admit first-touch storage under the termination permit, but invocation admission remains the gate that prevents unrelated callers from entering a tearing-down instance.

## Commit

- `f795ef80c05baa35f4a95bec20b99ad93a917158` — invocation admission lifecycle regression.

## Verification status

The test is committed but has not been executed by a Go runner. Recent Actions runs have failed before runner allocation (`runner_id=0`, no steps). Do not interpret those runs as source-level test failures or passing checks.

Required validation remains:

- `gofmt`
- focused interpreter tests
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
- Windows native Automation tests

## Next audit

Continue checking that public Host member entry points acquire invocation admission before any state-dependent lookup, and that nested dispatch cannot accidentally convert an external call into an internal termination call. Preserve the existing single-threaded EvaluationContext contract; this change does not claim context-wide concurrent execution safety.


## Additional regression: disposal waits for active invocations

Added `TestClassDisposeDefersOneShotTerminateUntilActiveInvocationDrains`.

The test holds an invocation admission open, requests explicit object release, and verifies that disposal returns `ErrClassInstanceInvocationsInProgress` without consuming the one-shot `Class_Terminate` callback or marking the instance disposed. After the invocation drains, a second release must run termination exactly once and complete disposal.

This captures the lifecycle handoff contract at the public `EvaluationContext.ReleaseObject` boundary, rather than testing only the lower-level admission counter.

Commit:

- `9df15cab4e970dafeef470ec478f23edbffe2052` — active invocation disposal regression.


## Cross-layer regression: context Close retains dependencies

Added `TestContextCloseRetainsClassAndDependentEnvironmentsUntilInvocationDrains`.

This exercises the context teardown owner rather than only explicit `ReleaseObject`:

- Keep a Class invocation admission active and call `EvaluationContext.Close`.
- Verify Close reports the active invocation, leaves the context open/retryable, keeps the Class registered, retains its field Environment, and does not run `Class_Terminate`.
- Drain the invocation and retry Close.
- Verify the Class is terminated exactly once, its fields are released, its registry entry is removed, and the context completes teardown.

Commit:

- `087dbe7548235ebb5ddd033c366273679d3d7bf9` — context teardown active-invocation regression.


## Event admission while disposal is deferred

A further cross-layer edge case was found: when `EvaluationContext.Close` begins while a Class invocation is active, disposal returns early before `detachWithEvents` marks the event source closed. Without an admission guard, a fresh WithEvents callback could still start during the interval in which context teardown is already pending.

Updated `beginWithEventsCallback` to reject new callback leases once the owning context is closing. Already-admitted callbacks remain governed by their existing lease and must drain before disposal completes.

Extended `TestContextCloseRetainsClassAndDependentEnvironmentsUntilInvocationDrains` to assert that a new callback is rejected while the active invocation is holding disposal open.

Commits:

- `027b1862fcf707d1f3d7694528cec07126da4b18` — reject new WithEvents callback admission during context teardown.
- `7b8e06c789957222e3cb3ebb9bcf64eb2b54e44d` — regression assertion for the deferred-disposal window.


## Race-safety correction: publish context closing atomically

The new callback-admission guard initially read the plain `EvaluationContext.closing` field while `Close` wrote it. Since callback admission can occur on a host/event goroutine, that cross-goroutine read was not synchronized by the instance's `eventMu` and could race with context teardown.

Added `closingState atomic.Bool` as the concurrency-safe publication signal. `Close` stores it immediately after entering the closing state; `beginWithEventsCallback` uses an atomic Load before admitting a callback. The existing `closing` field remains for the context's established single-owner lifecycle bookkeeping. The regression now asserts that the atomic state is published when a deferred Close returns.

Commits:

- `bae1b1b20dc00a1520f86fcadc500426e698881a` — atomic closing state field.
- `6e8a7c5fcac5c06d682aa927c0b6b8f2744b0af4` — publish state at Close entry.
- `9cd0bb5634356040c1330508538f0f5cb8047337` — callback admission reads atomic state.
- `27ceb78ade771413e02872fba92569d7f1db240e` — regression assertion.


## Complete the atomic closing-state read path

A follow-up audit found that the atomic publication introduced for WithEvents admission needed to be used consistently by the other cross-component admission paths as well. Replaced remaining reads of the plain `EvaluationContext.closing` flag in:

- context open/reset admission (`ensureOpen` and module Static reset);
- Class construction and object-reference retention;
- Class invocation admission and teardown callback dispatch;
- WithEvents binding and commit admission.

The legacy `closing` field remains as owner-thread lifecycle bookkeeping; concurrent admission decisions now consult `closingState`. The atomic state is cleared only after successful full teardown. Regression coverage also checks that a fully closed context does not retain the closing signal.

Commits:

- `9551ed32` — module Static reset admission.
- `50e5aafa` — ensureOpen and completed teardown state.
- `fe50b474` — Class lifecycle admission.
- `281286a7` — WithEvents binding admission.
- `f3c2f97d` — assert atomic closing signal clears after successful teardown.

Validation remains pending until GitHub Actions assigns runners; a workflow result with no runner and no steps is not a test execution.


## Make teardown nesting observable without a data race

The closing-state audit exposed a second related shared value: `teardownDepth`. It was incremented by teardown callback dispatch and read by Class/WithEvents admission checks. Those accesses could cross goroutines, so converting only the closing flag would still leave the admission decision race-prone.

Changed `teardownDepth` to `atomic.Int32`, using atomic Add/Load for callback nesting and admission checks. Updated the panic/error restoration tests to use the atomic counter API.

Commits:

- `df4a7b77` — atomic teardown depth field.
- `f59f9c14` — atomic ensureOpen depth read.
- `c423e518` — atomic Class admission and callback nesting.
- `9dba06db` — atomic WithEvents depth reads.
- `3993fbd2`, `a6d19c4c`, `f4d68660` — teardown-depth regression test updates.

- `d63c74f5` — initialize the atomic closing signal in teardown-depth unit tests.


## Publish completed-context state atomically

The lifecycle audit found that `EvaluationContext.closed` was still read by Class object-reference retention while Context.Close wrote it after teardown. The context is documented as single-threaded for its lifecycle APIs, but object-reference admission is protected by the Class instance lock and may be reached from Host/event goroutines. Reading the plain completion flag there was not safe.

Added `closedState atomic.Bool` as the final-completion publication signal. Context teardown stores true only after all cleanup phases and registry release succeed. Class construction and object-reference retention consult the atomic state; lifecycle retry/open checks also use the atomic signal. The existing `closed` field remains as owner-thread bookkeeping.

Regression coverage now asserts:
- a fully completed Context publishes `closedState=true`;
- a blocked/retryable Close does not mark the Context completed;
- object-reference retention rejects a Context whose completion signal is already published.

Commits:

- `39646ac4` — add atomic completed-context state.
- `3a0662f9` — use and publish atomic completion state in lifecycle paths.
- `4907d463` — use atomic completion state in Class admission.
- `87201469` — assert atomic completion in active-invocation teardown test.
- `0a865000` — assert atomic completion after WithEvents binding teardown.
- `8582f710` — reject object-reference retention after completed Context.


## Atomically claim Context.Close ownership

The previous `closeActive` flag was a plain bool. It guarded reentrant Close calls, but two independent callers could both observe false and enter teardown concurrently. This is especially dangerous because teardown callbacks can block while external Host code continues to run.

Changed `closeActive` to `atomic.Bool` and made `Close` claim teardown ownership with CompareAndSwap. The claim is released with a deferred Store on every exit path, including a blocked/failed cleanup attempt, preserving retryability. The completed-context check is repeated after acquiring the claim so a caller racing with the final teardown returns idempotently rather than starting a second pass.

Other guards that inspect the close claim now use atomic Load. Added a deterministic test with a blocking retained Host cleanup callback: while the first Close owns teardown, a second Close must return `ErrEvaluationContextCloseReentrant`; after the callback drains, the first Close completes once and publishes completion.

Commits:

- `e85a06c1` — make the Close ownership flag atomic.
- `9fa2958d` — claim teardown with CompareAndSwap and release on every exit.
- `ce57aa4c` — use atomic Load in Static reset admission.
- `0d346a25` — concurrent Close single-owner regression test.

This change serializes concurrent `Close` calls. It does not make all EvaluationContext execution/lifecycle APIs goroutine-safe; the existing serialization contract for execution and Static reset remains in force.
