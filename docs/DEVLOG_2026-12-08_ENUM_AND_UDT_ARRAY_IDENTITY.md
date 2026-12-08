# Development log — Enum identity and unresolved UDT array safety

Date: 2026-12-08

## Changes

- Added a project-analysis regression test for a qualified Public Enum that shares its short name with a Private Enum in the consumer. The explicit alias must resolve to the library declaration, while an unqualified reference remains local.
- The test also verifies that the canonical Enum identity is present in the semantic type registry and its backing symbol retains the declaring project identity.
- Fixed UDT array descriptor construction: a valid array rank/bounds shape no longer turns an unresolved qualified element type into a successfully resolved Variant field. The array shape and storage classification remain available, while `TypeResolved` stays false and the original resolution error is retained.
- Added a regression test for an unknown project alias on a dynamic UDT array field.

## Commits

- Qualified Enum identity test: `6a0d7d21ede8ea0faf4dd063fc3dc4408a0fda65`
- Preserve unresolved UDT array element state: `8957870dc3f824245dc087c22a9de9b413094979`
- Unknown-alias array regression test: `a831cb0a68e52bc741abec00abd74ff58f3b6353`

## Validation

No local Go test execution was available. The code has not been verified by gofmt, compile, unit tests, race tests, or vet in this session. CI results are recorded in the session handoff when available.
