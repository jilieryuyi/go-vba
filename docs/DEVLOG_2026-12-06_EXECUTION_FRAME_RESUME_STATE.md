# GoVBA 开发记录：执行帧显式关联 Resume 状态

日期：2026-12-06

## 本轮实现

进一步明确执行帧与过程级错误恢复状态之间的关系：

- `executionFrame` 增加 `resumeState *resumeExecutionState`。
- `newExecutionFrame` 显式接收恢复状态引用，不再在 Execute 内部临时绑定。
- `EvaluationContext.Execute` 创建帧时传入当前过程的 `&c.resumeState`。
- Execute 控制流循环中的恢复索引、Continuation、GoSub 快照及 With 栈读写统一通过 `frame.resumeState` 访问。

这里刻意保留指针语义：同一过程的嵌套 Block Execute 仍须共享该过程的恢复状态；过程调用边界仍由现有过程调用逻辑保存、清空和恢复状态。执行帧负责明确声明它依赖的恢复状态，而不是错误地为每个嵌套 Block 创建互不相干的恢复副本。

## 测试

新增测试确认执行帧保留构造时传入的恢复状态引用，且对帧恢复状态的修改会反映到过程状态对象。

## 尚未完成

- `resumeExecutionState` 的生命周期仍由 `EvaluationContext` 管理。
- `pendingGoSubFrames` 仍是兼容性交接字段。
- `resumeNext`、`errorLabel`、`handlerActive` 尚未合并进过程级执行状态对象。
- 循环 continuation 的闭包仍然捕获 EvaluationContext。

## 验证

CI 最近的两个 Job 均在无 steps 日志的情况下失败，尚无可用的 Go 测试结果。本轮不能标记为测试通过。后续需要在可用 runner 上执行 interpreter 定向测试及完整测试套件。
