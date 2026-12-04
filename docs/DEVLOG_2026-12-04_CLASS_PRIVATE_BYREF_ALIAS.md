# 2026-12-04 — Class-private declarations in Host ByRef alias preflight

- Added `TestClassHostByRefAliasPreflightSeparatesPrivateEnumAndUDT`.
- The test registers a class module that owns a Private Enum (`Mode`) and a UDT (`Payload`), then invokes a public class method through `InvokeMemberWithNamedArguments` with two ByRef parameters backed by the same Host argument-reference identity.
- The alias must be rejected before either Host reference read or write. This exercises the real class Host invocation preflight, not only the declaration-key helper.
- The test also installs a caller module scope and verifies that the temporary class declaration scope is restored after preflight.
- Commit: `c2145d2`.
- GitHub Actions run `47359638218` was queued when checked; no test result is available yet. No local Go toolchain result is available, so gofmt, targeted tests, `go test ./...`, and `go vet ./...` are not claimed as passing.
- Next: add the positive counterpart where two ByRef parameters declared with the same class-private UDT/Enum share one Host alias successfully, then extend the matrix to same-named private declarations in different class modules/projects.
- Follow-up CI check: run `47359638218` completed as failure, but Job `145133398518` reported `runner_id=0`, an empty runner name, and `steps=[]`; it did not expose Go compiler or test output. Treat this as an infrastructure/runner allocation failure, not evidence that the new test failed.
