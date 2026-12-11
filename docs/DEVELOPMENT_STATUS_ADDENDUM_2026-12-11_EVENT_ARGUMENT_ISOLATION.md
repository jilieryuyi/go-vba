# External event argument isolation

Date: 2026-12-11

## Regression added

Added `TestContextSubscribeEventDefensivelyClonesNestedArrayArguments` to `internal/interpreter/context_event_callback_admission_test.go`.

The test subscribes to a host `EventSource`, fires an event whose argument contains a Variant array, and mutates the callback's received array. It then reads the original source-owned array and asserts its element remains unchanged. This verifies that the event callback receives an independent nested Variant-array copy rather than a shallow alias into the source's argument storage.

This test exercises the existing `Variant.Clone` behavior through the public `EvaluationContext.SubscribeEvent` boundary. It does not claim that object-valued event arguments acquire an independent host object lease; object references have separate ownership/lifetime contracts and remain an audit item.

## Commit

- `caa0d5b74e49ec66470042513e6a710c3b3f3f59` — add nested event argument isolation regression.

## Validation

No local Go execution was available. The latest known Actions runs still fail before runner assignment (`runner_id: 0`, empty steps); no formatting, compile, focused test, race, vet, or Windows pass is claimed.
