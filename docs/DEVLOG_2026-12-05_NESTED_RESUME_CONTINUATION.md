# 2026-12-05 开发增量：嵌套代码块中的 Resume Next 恢复

## 问题

过程级 `On Error GoTo Handler` 处理器位于过程语句列表，而错误可能发生在 `If` 等嵌套语句体。原执行器在嵌套 Execute 返回后只保存外层语句索引，因此 `Resume Next` 会跳过整个复合语句剩余部分，而不是继续执行故障语句所在嵌套块中的下一条语句。

## 实现

- 新增内部 `resumeContinuationError`，在错误从嵌套执行列表向过程级 handler 传播时，逐层保留当前块余下的语句。
- 多层嵌套按内层到外层顺序组合 continuation。
- 过程级 handler 执行 `Resume Next` 时，在原故障外层语句之后插入 continuation block，再恢复外层执行；标签索引同步调整，避免插入语句后 `GoTo` / `Resume label` 定位偏移。
- `Resume` 仍回到过程级故障语句（复合语句）重新执行；`Resume label` 直接跳转并丢弃保存的 continuation。
- 调用过程的错误处理策略仍由 procedure frame 保存/恢复；新增 continuation 状态也纳入相同生命周期隔离。

## 回归测试

新增 `TestOnErrorResumeNextContinuesInsideNestedBlocks`：在两层嵌套 If 的最内层触发错误，handler 执行 `Resume Next` 后，验证 inner、middle、outer 后续语句均执行，并验证 handler 已退出。新增 `TestResumeInsideNestedHandlerBlockReturnsToProcedureExecutionLoop`，验证 handler 自身位于 If 块中时 Resume 仍由过程级执行循环处理。

## 规范参考

Microsoft VBA Resume 文档说明：同一过程发生错误时，Resume Next 应恢复到故障语句之后；如果错误来自被调用过程，则恢复到调用该过程的语句之后。参考：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/resume-statement

## 提交

- Interpreter: `10f7435984078910e84f86c881072cb0f975a5c7`
- Nested-block regression test: `2d02a83efb40ad59de614393247ef87b626fb68e`
- Fault-position insertion correction: `a74701323905381ba1edb1d5c133a8f1d675a803`
- Continuation unwind correction: `f4df07ca330aa52b7b6716536541e624a5b44aea`
- Nested handler Resume routing: `f288a5264f3cdd96b1f93be1f06940fc4b447461`
- Nested handler Resume test: `74c98206af95ced2ce0f726fb3ab21039e5c33c2`
- Error mapping docs: `2201c02c1a8139b116666f8d859b455bb2b38b13`
- Go 1.23 workflow Runs #6400–#6403 reported failure. Jobs API returned no steps and no logs URL; the log endpoint returned no retrievable artifact. This does not establish whether the failure is checkout/setup, compilation, or a regression test. No local Go test result is available, so this change is not marked verified.

---
