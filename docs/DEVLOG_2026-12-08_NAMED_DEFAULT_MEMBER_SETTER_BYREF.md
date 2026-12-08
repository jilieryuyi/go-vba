# Development log — named default-member setter ByRef forwarding

Date: 2026-12-08

## Change

Updated `namedDefaultMemberCell` so its Property Let/Set dispatch preserves each evaluated index argument's `runtime.ArgumentReference` when rebuilding the `runtime.NamedArgument` slice after Host-owned value staging.

The read path already forwards those references to `DefaultMemberInvokerWithArgumentReferences`. The write path previously rebuilt named arguments with only name and staged value, silently dropping the caller-storage reference before invoking the named Host setter. This made Get and Let/Set inconsistent for a named default-member argument whose index expression is itself ByRef-capable.

The change keeps the reference attached to its corresponding staged value; it does not change the value ownership/staging contract or add Office-specific behavior.

## Validation

- Code committed as `7fce9066d99f2c54048e82c25acd74c20ccf284`.
- A focused regression test for a named default-member Let/Set callback mutating an index ByRef reference is still required.
- Go tests, gofmt, race, vet, and Windows Native Automation remain unverified. The latest observed Actions run before this commit failed with both jobs reporting empty step lists.

## Next

Add a focused integration regression proving that a named default-member setter receives the original argument reference after staging and can write through it; cover both Let and Set where the host contract permits. Then run the focused test and full Go 1.23 Linux/Windows matrix.

## Architecture boundary

This is interpreter-to-Host argument binding behavior only. Office application/document integration remains deferred to a Host Adapter over the user's existing Go Office kernel.
