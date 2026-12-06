# GoVBA 开发记录：移除 EvaluationContext 的 GoSub 暂存字段

日期：2026-12-06

## 本轮实现

GoSub continuation 的临时交接状态从 `EvaluationContext` 移入过程级 `resumeExecutionState`：

- 删除 `EvaluationContext.pendingGoSubFrames`。
- `withPendingGoSubFrames` 改为在 `resumeState.pendingGoSubFrames` 上建立作用域，并在正常返回、错误和 panic 时恢复外层值。
- 新增 `takePendingGoSubFrames`，由 Execute 创建执行帧时一次性转移待交接的 GoSub 返回帧。
- 转移过程复制切片并清空源状态，避免后续嵌套 Execute 意外重复继承相同的 Return 地址。
- 更新作用域测试，并增加一次性交接测试。

## 生命周期说明

GoSub 返回地址仍由具体 `executionFrame.goSubReturnStack` 执行；过程级状态中的 pending 列表只是跨嵌套 Execute 边界的一次性交接槽，不再是 EvaluationContext 的独立控制流字段。过程调用边界通过整体替换/恢复 `resumeExecutionState` 隔离递归调用。

## 尚未完成

- `loopContinuation` 仍然是闭包，捕获 EvaluationContext；需要进一步确保恢复时使用的是原过程激活的状态，而不是之后被递归调用替换的状态对象。
- `resumeContinuationError` 仍需审查 GoSub/With 状态快照是否足够完整。
- 仍需在 runner 上执行 interpreter 定向测试和完整测试套件。

## 验证

本轮未获得可用的本地 Go 测试结果。GitHub Actions 的近期运行显示失败，但没有可用步骤日志，暂不能确定失败原因，也不能宣称测试通过。
