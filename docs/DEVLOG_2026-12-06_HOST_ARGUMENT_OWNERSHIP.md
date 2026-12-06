# Host Member Argument Ownership and Result Handoff

Date: 2026-12-06

## Scope

This change closes the temporary object-reference ownership gap at the interpreter-to-Host method boundary. It applies to ordinary positional/named/dispatch member calls and registered Type Library Automation calls.

## Runtime contract

- `Variant.Clone` deliberately drops ownership metadata. Values returned by Environment reads are borrowed snapshots; the declaring Environment remains their owner. Before passing them to a Host member, the interpreter calls `runtime.CloneOwnedObjectReferences` and passes the independent owned snapshot. If expression evaluation itself produced an owned temporary (for example, a Function result), that temporary is closed after the independent snapshot is created; closing a borrowed Environment read is a no-op.
- `MemberInvoker`, `NamedMemberInvoker`, and `DispatchMemberInvoker` now document that argument Variant object references are borrowed for the duration of the callback. Adapters that retain arguments must clone their owned object references.
- A Host callback's returned Variant transfers its owned object references to the interpreter. The interpreter clones the result before releasing callback temporaries. This keeps a result valid even when it aliases one of the input arguments.
- Callback errors release any owned partial result and all argument snapshots. Successful calls return the independent result snapshot.
- Partial argument evaluation failures release already-created snapshots. A panic during evaluation or inside a Host callback also triggers cleanup without replacing the original panic value.

## Retryable cleanup

- Added `EvaluationContext.pendingVariantCleanup` for temporary Variant graphs whose Release fails.
- Temporary cleanup contains a panic raised by a COM Release callback and records it as a cleanup error, allowing the original Host invocation panic to continue unchanged.
- `EvaluationContext.Close` retries pending temporary Variant cleanup before closing parent environments. Failed items remain attached; successfully released items are pruned.
- Registered external Automation argument slots now own independent snapshots. Partial slot evaluation and setter RHS failures clean those snapshots.
- Indexed external Property Get l-values retain their original evaluated index values; each read/write dispatch receives a separate owned clone so dispatch cleanup cannot consume the persistent snapshot. Deterministic disposal of the persistent l-value snapshot itself remains open.

## Regression coverage

Added `internal/interpreter/host_member_ownership_test.go`:

- Host member result aliases an input argument; result remains valid after argument cleanup.
- Adapter error still releases temporary arguments.
- One-shot Release failure is retained and retried by context teardown.
- Host invocation panic remains the original panic while failed cleanup is retained.
- A COM Release callback panic does not replace the original Host invocation panic and is retried during context teardown.
- Registered Type Library dispatch returns its input object; the returned object survives argument cleanup and EvaluationContext.Close.

## Commits

- `96baecfa`: add Host member ownership boundary helper.
- `986cd744`, `26ede177`, `336829ef`, `a808a210`: track and clean ordinary Host call argument snapshots.
- `cc1d3b76`, `7b040299`: document borrowed argument / transferred result contracts.
- `1dc5f255`, `0ec4f620`, `84239e1e`: result cleanup, retry, and regression tests.
- `c0b943e8`, `70b2a30e`, `d5f9ae82`, `352d1196`, `a42dd707`, `48898e70`: registered Automation argument ownership and failure cleanup.
- `3994bfa6`, `aa67724f`, `c23d3b89`: contain Release callback panics, retry cleanup, and regression test.
- `7e44408e`, `b5a9bf49`, `7fe30ca0`: distinguish borrowed Environment reads from owned expression temporaries, retain independent snapshots for plain and external dispatch, and add end-to-end alias-return coverage.
- `533e6e12`: verify failed temporary cleanup remains retryable across multiple failed EvaluationContext.Close attempts.
- `533e6e12`: verify failed temporary cleanup remains retryable across multiple failed EvaluationContext.Close attempts.

## Remaining work

- Give persistent indexed external Property Get l-value argument snapshots an explicit deterministic owner/disposal point; they currently remain captured by the temporary variable proxy for the l-value's lifetime.
- Audit external Property Put/PutRef and ordinary Host Let/Set setter value ownership under every error and panic path.
- Audit Host adapters that retain request arguments; enforce the new documented clone contract in adapter fixtures.
- Run `gofmt`, focused tests, `go test -race -count=1 ./...`, `go vet ./...`, and Windows native Automation tests on a runner that exposes job steps and logs.

## Verification status

No passing test result is claimed. The latest observed Actions run (`47667680352`) reported both Go and Windows jobs as failed with `steps: null`; log retrieval remains unavailable. This is a verification/runner visibility blocker, not evidence that the tests passed or that the code failed to compile. No passing result is claimed.
