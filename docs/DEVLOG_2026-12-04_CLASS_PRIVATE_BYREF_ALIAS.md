# 2026-12-04 — Class-private declarations in Host ByRef alias preflight

- Added `TestClassHostByRefAliasPreflightSeparatesPrivateEnumAndUDT`.
- The test registers a class module that owns a Private Enum (`Mode`) and a UDT (`Payload`), then invokes a public class method through `InvokeMemberWithNamedArguments` with two ByRef parameters backed by the same Host argument-reference identity.
- The alias must be rejected before either Host reference read or write. This exercises the real class Host invocation preflight, not only the declaration-key helper.
- The test also installs a caller module scope and verifies that the temporary class declaration scope is restored after preflight.
- Commit: `c2145d2`.
- GitHub Actions run `47359638218` was queued when checked; no test result is available yet. No local Go toolchain result is available, so gofmt, targeted tests, `go test ./...`, and `go vet ./...` are not claimed as passing.
- Next: add the positive counterpart where two ByRef parameters declared with the same class-private UDT/Enum share one Host alias successfully, then extend the matrix to same-named private declarations in different class modules/projects.
- Follow-up CI check: run `47359638218` completed as failure, but Job `145133398518` reported `runner_id=0`, an empty runner name, and `steps=[]`; it did not expose Go compiler or test output. Treat this as an infrastructure/runner allocation failure, not evidence that the new test failed.

- Positive counterpart added: `TestClassHostByRefAliasAcceptsSamePrivateUDTDeclaration`. Two ByRef parameters declared with the same class-private `Payload` UDT share one Host reference; mutations through both names are expected to be visible in the shared staged UDT value, with exactly one Host read and one Host write. Commits: `7000b6e` (test), `2537bf9` (use the public `Variant.Field` accessor).
- CI follow-up: Runs `47359851072`, `47359874563`, and `47359923008` all completed as failure before runner allocation; their Go 1.23 jobs had `runner_id=0` and `steps=[]`. This provides no compiler/test output and does not establish a test-code failure. The test remains unverified until an observable runner executes it.

- Positive Private Enum counterpart added: `TestClassHostByRefAliasAcceptsSamePrivateEnumDeclaration`. Two ByRef parameters of the same class-private `Mode` declaration share one identified Host reference; the test checks one read/one write and preserves the Enum declaration identity in both returned arguments. Commit: `cd2deb0`. CI pending.

- Added `TestHostByRefAliasedLocationWriteFailureRestoresSingleOriginalSnapshot`: an identified Host reference passed to two ByRef parameters is snapshotted once; after the procedure mutates both aliases, an injected failure on the grouped commit must trigger one rollback and leave the original Host value intact. Expected counters: one read, two writes (commit attempt and rollback). Commit: `33fadb7`.

- Added `TestImplementsInterfaceViewHostByRefAliasesShareOneCallerLocation`. This exercises the public `HostObject` surface on an `Implements` interface view, not the concrete class pointer. Contract parameter names are deliberately different from implementation parameter names; both supplied names bind to the correct implementation parameters while preserving one aliased Host ByRef location. Expected one read/one write and final value 12. Commit: `3353af0`.
