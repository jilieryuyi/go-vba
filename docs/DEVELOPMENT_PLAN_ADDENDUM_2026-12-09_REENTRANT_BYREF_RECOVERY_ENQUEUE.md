# Development plan addendum — reentrant Host ByRef recovery enqueue

Date: 2026-12-09

## Tasks

- [x] Add an end-to-end batch recovery regression where a Host Write callback synchronously enqueues another compensation task.
- [x] Assert the active batch does not consume or execute work added after its initial batch snapshot.
- [x] Assert the newly enqueued task remains Pending and is completed by a later batch exactly once.
- [x] Add Context-level multi-instance failure aggregation and retry coverage.\n- [x] Specify cross-instance enqueue ordering: later instances can be serviced in the same pass; earlier instances retain newly published work for the next pass.\n- [x] Verify a class instance registered from a recovery callback is excluded from the current instance snapshot and handled on the next Context retry.\n- [ ] Run the focused recovery and Class_Terminate reentrancy tests on Go 1.23.
- [ ] Run `go test ./...`, `go test -race ./...`, and `go vet ./...`.
- [ ] Verify Linux and Windows Actions with actual job steps and logs.
- [x] Add an integration regression that invokes `newClassInstance` from a Host recovery callback, executes the real `Class_Initialize`, registers child-owned ByRef work, and verifies current-pass exclusion plus next-pass retry.
- [x] Add a real-constructor `Context.Close` handoff regression: a child with pending ByRef compensation blocks teardown, remains registered, rejects new construction while closing, and is disposed only after compensation retry.
- [x] Add a failure-path regression where the callback enqueues a new task and then returns an error; verify both tasks retain their independent states.
- [x] Add a panic-path regression where the callback enqueues a new task and then panics; verify conversion to `HostByRefCompensationPanicError`, Failed/Panic state, reentrant task retention, and successful retry of both tasks.

## Acceptance criteria

The callback may enqueue work while the recovery batch is executing, but the batch must process only the work selected at its start. New work must remain owned by the instance, preserve stable task identity and queue ordering, and be retryable on a later pass. No completed task may be replayed, and no new task may be silently dropped.

- [x] Add a real VBA Class_Terminate callback regression proving Context.Close rejects child construction and does not admit a new instance into the disposal registry snapshot.

- [x] Add a disposal-guard regression proving a reentrant ReleaseObject receives ErrClassInstanceDisposalInProgress and leaves the outer disposal retryable.
- [x] Add nested parent/owned-child lifecycle coverage asserting parent Class_Terminate precedes child Class_Terminate and both instances leave the Context registry.

- [x] Cover nested child `Class_Terminate` failure while parent field cleanup is in progress; verify the parent remains registered and retry completes cleanup without invoking parent `Class_Terminate` twice.

- [x] Extend nested failure coverage to a parent with two owned children: one child's `Class_Terminate` fails, while a healthy sibling must still be released in the same Environment.Close pass.

- [x] Add a three-level Parent → Child → Grandchild integration test through `EvaluationContext.Close`, asserting reverse-construction termination order and an empty class registry.
- [x] Add a three-level Context.Close failure/retry regression: Grandchild `Class_Terminate` records its execution then fails; Child and Parent still terminate, all instances are unregistered, the first Close reports the one-shot failure, and a second Close completes without replaying callbacks.

- [x] Cover mixed lifecycle ownership where a child is explicitly released while its parent still owns the field reference; parent field teardown and a later Context.Close must not replay the child's `Class_Terminate` or leave registered instances.
- [x] Cover the same mixed path when the child's one-shot `Class_Terminate` reports an error: the child still completes its own resource disposal, the parent remains independently releasable, and later parent/Context cleanup must not replay the failed callback.

- [x] Add a three-level leaf-to-root explicit release test: release Grandchild, then Child, then Parent, and finally Context.Close; assert callback trace remains exactly `GCP` and the registry is empty at each completed boundary.

- [x] Add a three-level failed-leaf retry regression: Grandchild `Class_Terminate` records then fails; retry its explicit release; subsequently release Child and Parent; verify callback trace remains exactly `GCP` and Context.Close is idempotent.

- [x] Add a three-level regression combining a one-shot failing `Class_Terminate` with an independently retryable Host ByRef compensation. Verify the instance remains registered while the compensation is pending, a failed compensation write retains the exact obligation, a later retry completes it, and the leaf can then be disposed without replaying its terminator.

- [x] Cover reverse ownership order: releasing Parent first traverses Child and Grandchild; a pending Grandchild Host ByRef compensation must retain all ancestors, and a later Parent release after recovery must complete the entire graph without replaying any lifecycle callback.
