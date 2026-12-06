# GoVBA 开发记录：合并过程级错误处理策略

日期：2026-12-06

## 本轮实现

将过程级错误处理策略并入 `resumeExecutionState`：

- `resumeNext`、`errorLabel`、`handlerActive` 不再作为 EvaluationContext 的独立字段。
- `On Error`、`Resume`、错误分派和过程调用边界统一读写 `c.resumeState`。
- 过程调用入口以一个新的 `resumeExecutionState{}` 初始化当前过程状态。
- 过程调用退出时一次性恢复先前的完整状态对象，不再分别保存和恢复策略字段与恢复游标。
- 对应测试改为直接验证过程级状态对象。

执行帧仍通过 `frame.resumeState` 引用当前过程的状态对象。嵌套 Block Execute 与过程级执行循环共享同一恢复状态；递归过程调用则在调用边界切换到新的状态对象，并在返回时恢复调用者对象。

## 设计边界

这次合并的是错误处理策略与恢复数据的生命周期，不是把整个 EvaluationContext 塞进执行帧。运行时环境、模块、Err 对象等仍由 EvaluationContext 管理；执行帧显式引用它所服务的过程级恢复状态。

## 尚未完成

- `pendingGoSubFrames` 仍是 GoSub continuation 的兼容性交接字段。
- `loopContinuation` 仍通过闭包捕获 EvaluationContext，后续需要明确其所属过程激活及执行帧生命周期。
- 还需要验证递归过程中的错误处理策略不会串扰，以及 Resume Next 在多层嵌套循环中的恢复行为。

## 验证状态

本轮没有可用的本地 Go 工具链执行结果。GitHub Actions 最近的运行仍显示失败，但当前接口没有提供可诊断的步骤日志；因此不能据此判断是代码失败还是 runner/环境问题，也不能将测试标记为通过。
