# Concurrent successor/stale-owner fencing (2026-12-10)

## Change

Added `TestAtomicMutationAdapterConcurrentSuccessorFencesStaleOwner` to the atomic Host mutation adapter regression suite.

The test releases two workers simultaneously against the same operation and idempotency key:

- old owner: token `old-owner`, fencing epoch 1;
- successor: token `new-owner`, fencing epoch 2.

The only acceptable outcomes are:

1. Epoch 1 enters the Host transaction first, applies the mutation, and epoch 2 subsequently takes ownership and returns the recorded idempotent outcome; or
2. Epoch 2 enters first, applies the mutation, and epoch 1 is rejected as stale before it can use the deduplication record.

In both schedules the final Host owner must be epoch 2, the side effect count must remain exactly one, and the authoritative state must equal ExpectedAfter.

## Boundary

This is an in-process race against the serialized Host transaction contract model. It does not establish production Office Host durability, multi-process locking, or crash consistency. A real Host implementation must enforce token/epoch validation and idempotency lookup in the same durable transaction as compare-and-apply.

## Commit

- `39ce3f1` — add concurrent successor/stale-owner race regression.

## Validation

No passing result is claimed until a Go runner executes the focused test and race detector. GitHub Actions results must be inspected for actual job steps and logs; a run without steps/logs is non-diagnostic.

## Next

Exercise lease revocation/expiry between observation and atomic apply, then inject Host commit success followed by receipt journal publication failure and recover from the Host's durable idempotency outcome.
