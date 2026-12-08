# Development log — indexed Host write outcomes

Date: 2026-12-08

Added execution-level tests for indexed Host Property Let outcomes. The fake Host object exposes Item(index) through MemberInvoker and IndexedMemberLetWriterWithOutcome. For both ReDim and Erase, Item(1) publishes the replacement and then reports an error. The transaction must recognize that the failed call committed, compensate Item(1), then compensate Item(0), and restore both original arrays.

Expected call order: `0#1,1#1,1#2,0#2`.

Commit: `c8823d215f121cb5a37d62f2033121b8e8f39043`.

No Go test execution output is available; tests are not claimed to pass.
