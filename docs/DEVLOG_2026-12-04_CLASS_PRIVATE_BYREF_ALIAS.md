# 2026-12-04 — Class-private declarations in Host ByRef alias preflight

- Added `TestClassHostByRefAliasPreflightSeparatesPrivateEnumAndUDT`.
- The test registers a class module that owns a Private Enum (`Mode`) and a UDT (`Payload`), then invokes a public class method through `InvokeMemberWithNamedArguments` with two ByRef parameters backed by the same Host argument-reference identity.
- The alias must be rejected before either Host reference read or write. This exercises the real class Host invocation preflight, not only the declaration-key helper.
- The test also installs a caller module scope and verifies that the temporary class declaration scope is restored after preflight.
- Commit: `c2145d2`.
- GitHub Actions run `47359638218` was queued when checked; no test result is available yet. No local Go toolchain result is available, so gofmt, targeted tests, `go test ./...`, and `go vet ./...` are not claimed as passing.
- Next: add the positive counterpart where two ByRef parameters declared with the same class-private UDT/Enum share one Host alias successfully, then extend the matrix to same-named private declarations in different class modules/projects.
