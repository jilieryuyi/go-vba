# VB_UserMemId integer-value parity — 2026-12-20

## Finding

Semantic analysis (`internal/semantic/default_members.go`) accepts only integer literal values for `VB_UserMemId`, including decimal, hexadecimal, and octal integer forms. Runtime class registration (`internal/interpreter/class_runtime.go`) previously accepted floating literals and compared their parsed float value with zero. This allowed `0.0` to be treated as a default member while semantic analysis rejected the same metadata, and allowed fractional nonzero values through runtime validation.

## Changes

- [x] Changed runtime `attributeNumber` to accept integer literals only.
- [x] Added decimal integer parsing plus hexadecimal (`&H`) and octal (`&O`) forms, with integer suffix handling and overflow rejection.
- [x] Retained unary plus/minus handling.
- [x] Added cases to the existing `internal/interpreter/class_runtime_test.go`: floating zero rejected, fractional value rejected, hexadecimal zero accepted, and octal zero accepted.
- [ ] Run focused class runtime tests and `go test ./...`.
- [ ] Check Linux and Windows Actions jobs; recent runs remain queued without execution logs.

## Status

Runtime and semantic validation now agree on integer-only `VB_UserMemId` values for the covered literal forms. This is a targeted consistency fix, not a claim of complete MS-VBAL coverage. Overall 100% coverage remains open.
