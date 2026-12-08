# Property index argument binding identity — 2026-12-09

## Scope

Continues P10-4 by testing canonical identity after Type Library parameter binding. This is regression coverage only; no production behavior changed.

## Added coverage

- Named index arguments are canonicalized into declaration order, independent of source named-argument order and casing.
- An omitted Optional index slot and an explicitly supplied Missing slot produce the same bound identity.
- Different concrete values in the same Optional index parameter remain distinct identities.

## Commit

- 4fcd2ea7c53d4d398bcdbe005ae1fd8ce4c033a0 — canonical named/Optional argument identity tests.

## Verification

No GitHub Actions run has yet been observed for this commit. The test source is committed; compile/test status remains unverified.

## Next

Inspect proxy revision invalidation and cleanup across normal completion, dispatch errors, error-handler recovery, EvaluationContext reset, and disposal. Preserve fail-closed behavior whenever an index cannot be represented by a stable identity.
