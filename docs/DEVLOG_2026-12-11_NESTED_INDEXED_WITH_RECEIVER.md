# Nested indexed With receiver evaluation

Added `TestWithNestedIndexedPropertyReceiverEvaluatesEachGetterOnce`.

The fixture composes three real VBA class modules:
- a root object exposing a `Child` object-valued Property Get;
- a collection object exposing an indexed object-valued `Item(index)` Property Get;
- a leaf object with a writable `Value` member.

The tested receiver is `root.Child.Item(NextNestedWithIndex())`. Independent counters prove that the index expression, outer Property Get, and indexed Property Get each execute exactly once. The test then verifies that the With body mutates the leaf object and that all With/call/execution stacks are restored.

This extends the indexed receiver matrix beyond a single accessor to a chained property path. The existing failure test continues to cover a failing indexed getter; the next useful addition is a failure at the intermediate outer getter and explicit object-lease accounting across both success and failure.

## Validation

The change is committed, but this pass did not execute the Go test suite locally. CI must be treated as authoritative; recent Actions runs have reported failures without exposing step logs, so no passing result is claimed.
