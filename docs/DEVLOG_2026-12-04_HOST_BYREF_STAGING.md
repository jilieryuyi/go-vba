# 2026-12-04 — Staged Host ByRef writes and rollback

## Behavior

- Read each supplied ByRef reference before parameter type binding, and bind from that live snapshot. A stale adapter-provided `Value` field can no longer override caller storage or cause an unrelated conversion error.
Named host member calls now stage writes to supplied ByRef references for the duration of the VBA procedure.

- Each reference is read once before invocation. The same snapshot initializes the typed parameter cell and is retained for rollback, avoiding a second-read race with mutable host storage.
- The parameter cell reads from its staged value and updates that staged value when VBA assigns to the parameter.
- No caller-owned storage is changed while the VBA procedure is executing.
- If the VBA procedure returns an error, staged values are discarded.
- On successful procedure completion, each referenced argument is written once.
- If a host write fails, the runtime attempts reverse-order restoration of all references committed in this call, including the failing target in case its Write partially mutated storage. Rollback failures are appended to the returned error.

This is best-effort rollback, not a universal cross-store transaction guarantee. The generic `ArgumentReference` contract cannot make multiple independent host stores atomically commit. Adapters requiring strict atomicity should implement transactional storage behind their references or coordinate the transaction at the adapter boundary.

## Regression coverage

- A failing reference read is reported before the VBA procedure starts; the test checks that the procedure's observable call counter remains zero.
- ByVal parameters do not read or write a supplied reference, and a ByRef reference is snapshotted exactly once.
`TestHostPropertyGetByRefWriteFailureRollsBackEarlierReferences` makes the second reference reject its commit and verifies that the first reference is restored to its original value.

## Commits

- Staging: `766c9f179ccd434cc6ca5837ae21b7b50e93dccd`
- Roll back the failing target too: `de5036ca48ea3a7e6573d5cd5d5ddbfc0f057720`
- Regression test: `a4f48c3e56c3211a5757ba834e254c9af1e1e4f9`
- AST test declaration fix: `4124e1071c292a2bc2fbc326f19d015db028d124`

## Validation

No successful Go test result has been obtained for this change. GitHub Actions results must be checked separately; repository commits alone do not establish test success.
