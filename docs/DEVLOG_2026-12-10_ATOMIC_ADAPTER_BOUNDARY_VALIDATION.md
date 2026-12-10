# Atomic fenced adapter boundary validation

Date: 2026-12-10

## Change

Hardened the bridge from the lease-backed mutation coordinator to the explicit Host idempotency contract.

The bridge now validates context state, operation request identity, and the complete before/after mutation contract before either observing or applying at the Host boundary. It validates Host-observed state conditions before returning them to the coordinator. It also checks cancellation after a Host apply call returns, so a caller does not mistake a possibly committed external operation for an unambiguous success.

## Regression coverage

- Nil and already-cancelled contexts are rejected before Host observation.
- Incomplete mutation descriptions are rejected before Host observation.
- Invalid Host-observed state digests are rejected.
- A cancellation triggered immediately after the Host apply callback returns is propagated while preserving the fact that the Host call occurred.
- Zero sequence and zero fencing epoch are tested independently with otherwise valid/invalid mutation inputs.
- Host-side errors remain unchanged.

## Recovery semantics

If cancellation races with a Host commit, the bridge returns the cancellation error. The durable mutation receipt remains in Applying until a subsequent recovery invocation uses a fresh context, re-observes authoritative Host state, and reconciles using the same stable idempotency key. The bridge does not claim to know whether an arbitrary Host commit happened.

## Validation

Tests and gofmt have not been executed in this environment. Focused/full tests, race, vet, and Windows Automation validation remain pending.
