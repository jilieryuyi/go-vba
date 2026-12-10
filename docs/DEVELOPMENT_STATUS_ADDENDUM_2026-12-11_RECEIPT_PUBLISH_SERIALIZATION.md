# Development status addendum — 2026-12-11 concurrent receipt publication serialization

## Change

Added `TestPublishReceiptWithActiveRecoveryLeaseSerializesConcurrentPublishers`.

The test starts one fenced receipt publisher and deliberately blocks inside its callback while it holds the operation recovery gate. A second publisher is then observed waiting at the same gate. The test verifies that the second callback cannot run until the first callback returns and releases the gate, after which the second publication completes successfully.

This exercises the serialization property that protects the sequence:

1. acquire operation recovery gate;
2. validate the active lease marker, ownership token, and fencing epoch;
3. invoke the receipt publisher while still holding the gate;
4. release the gate.

The regression is designed to catch accidental movement of the callback outside the protected critical section.

## Commit

- `2089d88cf49a0df89bd31e309a4f29dbeb4f8b12` — concurrent fenced receipt publisher serialization test.

## Validation

Committed to `main`. Recent Actions runs have repeatedly failed before runner allocation (`runner_id=0`, zero executed steps). The new test is not claimed as compiled or passing. Run the focused test and race detector when a runner is available.

## Next

Exercise receipt publication against lease release and stale-marker cleanup, then continue auditing recovery directory identity and durable filesystem operations.
