# GoVBA 开发记录：递归 Err.Clear 与过程错误处理作用域

日期：2026-12-06

## 本轮实现

新增 `TestRecursiveErrClearDoesNotDisableParentErrorHandler`，在三层递归中同时验证 Err 对象生命周期与过程级错误处理策略的作用域。

每层过程都安装自己的 `On Error GoTo Failed`。子过程先递归执行并处理自身错误，在 handler 中记录错误编号、执行 `Err.Clear`，然后 `Resume Next` 返回父过程。父过程随后继续执行并抛出自己的错误。

## 关键断言

- 三个递归激活帧分别处理自己的错误；
- 子过程执行 `Err.Clear` 不会关闭父过程的错误处理程序；
- 父过程返回后仍能处理自己的错误；
- 每层 handler 恰好执行一次；
- 最外层完成后 Err.Number 为 0；
- 最后记录的错误编号为 731，说明最外层错误路径确实执行；
- 所有过程调用帧与执行深度恢复。

该测试与 `TestRecursiveProcedureActivationsKeepErrorHandlersIsolated` 配套：前者验证递归帧 handler 隔离，当前测试进一步验证共享 Err 对象被子过程清理后，父过程的 handler 策略仍然有效。

## 验证状态

测试已提交 GitHub。当前没有本地 Go 测试执行结果；近期 Actions jobs 在 Runner 分配前失败且没有步骤日志，不能据此声称测试通过。
