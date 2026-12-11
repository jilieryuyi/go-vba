# Static alias registration-sequence cleanup — 2026-12-11

## Finding

Context-owned procedure Static environments carry a registration sequence used as the final deterministic ordering key. A module Static reset can close an Environment that is also present in the Context-level Static registry. The shared cleanup path must remove the Context alias and its sequence together, but only after Environment.Close succeeds.

The production helper `removeStaticEnvironmentAliases` already removes both entries. The regression suite now explicitly locks down this metadata lifecycle through the module-reset entry point.

## Regression coverage

Extended `internal/interpreter/module_context_static_alias_cleanup_test.go`:

- On a transient shared-Environment Close failure, the Context alias and its original sequence remain registered for retry.
- When the retry succeeds through the module Static reset path, both the Context alias and sequence are removed.
- The immediate-success path also removes both entries.
- Existing assertions continue to verify that the shared Environment is released exactly once and failed cleanup is retryable.

Commit:
- `9876ce884912206ca295da33f26bb1532444665b`

## Validation status

The test change is committed, but no local Go execution is claimed. The latest Actions run observed during this continuation is #23265 (`48752269533`): both Linux and Windows jobs completed as failures before runner allocation (`runner_id=0`, empty steps). This is an infrastructure failure, not evidence of a compile or test failure.

## Next engineering work

1. Resume deterministic-order auditing for cleanup diagnostics, especially multiple aliases that share an Environment and parent-chain expansion.
2. Revisit Windows-native Automation integration on a functioning Windows runner; current runner failures do not validate STA/MTA or COM event behavior.
3. Keep the Static ownership rule unchanged: successful cleanup removes every alias and its ordering metadata; failed cleanup preserves all aliases and the original sequence for retry.
