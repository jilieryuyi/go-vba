# 2026-12-04 — Host array declaration identity preflight

- Extended `validateHostArrayArgumentMetadata` to validate the declaration identity of Enum and UDT array elements, in addition to the existing subtype, rank, fixed/dynamic, and object element checks.
- Enum and UDT names alone are not sufficient across referenced VBA projects. When the active declaration resolver can provide an identity, Host metadata must carry the exact same `ElementTypeIdentity`; missing or foreign identities are rejected before Host storage is read.
- This change only tightens the existing metadata preflight contract. It does not claim that Host-owned ByRef arrays are now invokable; `InvokePublicProcedureWithHostArguments` still explicitly rejects that path.
- Commit: 36f7485.
- No local Go toolchain execution was available in this session. The change is not test-verified yet; run focused Host array metadata tests, `go test ./...`, and `go vet ./...` when a usable runner is available.
- Next: add resolver-backed Enum/UDT identity mismatch tests, then design the Host ByRef array read/stage/write lifecycle. Do not remove the current unsupported-path guard until array declaration metadata, actual storage shape, aliasing, and transactional write-back are all validated.
