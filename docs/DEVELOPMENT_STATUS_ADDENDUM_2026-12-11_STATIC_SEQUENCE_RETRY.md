# Static registration metadata and partial-reset retry — 2026-12-11

## Audit result

Reviewed every production reference to the Context-owned `staticLocals` and its registration-sequence side table. Normal creation assigns a sequence; successful Close deletion and successful shared-Environment alias removal delete the matching sequence; successful Context teardown resets the side table. Failed Environment cleanup deliberately retains its registry aliases and sequence so retry preserves its original ordering.

## Regression coverage

Extended `TestResetAllModuleStaticLocalsRemovesAllAliasesAfterPartialProgress` to seed distinct registration sequences for two Context-level Static aliases and verify:

- after partial progress, the successfully released Environment's alias and sequence are both removed;
- the failed Environment retains its alias and original sequence;
- after retry, both alias and sequence registries are empty.

This covers the metadata lifecycle alongside the existing multi-module/shared-Environment retry assertions.

## Commit

- `25342fcbc9a190f3ef0522350a5d278e4e3ee34b`: verify Static registration sequence cleanup across partial reset and retry.

## Validation

No local Go test result is claimed. The latest observed GitHub Actions jobs were not assigned a runner (runner ID 0, no steps); check the current run separately and report that infrastructure state accurately.

## Next

- Continue auditing diagnostic ordering for ties in module Static and other cleanup registries.
- Preserve the existing ownership rule: successful aliases are removed globally; failed cleanup aliases remain registered for retry.
