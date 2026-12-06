# Opaque Host Let/Set argument ownership

Date: 2026-12-06

## Change

Non-Type-Library Host l-values created by `hostMemberCell` and
`indexedMemberCell` previously passed the caller's Variant directly to
`LetMember`, `SetMember`, `LetMemberWithArguments`, and
`SetMemberWithArguments`.

They now route writes through
`EvaluationContext.invokeHostMemberSetter`. The boundary creates independent
owned snapshots of the value and indexed arguments, invokes the Host callback,
and releases the call-scoped snapshots afterward. A Host adapter that retains
an argument must clone its owned object references before returning.

The cleanup boundary also preserves the original callback panic while keeping
failed COM Release cleanup retryable through the EvaluationContext.

## Regression coverage

- Direct Host member Let and Set both receive independent snapshots.
- Indexed Host member Let and Set both receive independent snapshots for both
  the index list and assigned value.
- Borrowed Environment values remain usable after all four setter paths.
- Callback errors and panics still release call-scoped snapshots without
  consuming the caller's borrowed value.

## Verification

Committed but not execution-verified. GitHub Actions continues to fail before
runner allocation (`runner_id: 0`, empty step arrays). No Go, race, vet, or
Windows Automation pass is claimed.

## Next

Give indexed Host l-value index snapshots an explicit owner and deterministic
disposal point. Then apply the same ownership review to Property Get l-values
and their captured argument graphs, including error and retry cleanup.
