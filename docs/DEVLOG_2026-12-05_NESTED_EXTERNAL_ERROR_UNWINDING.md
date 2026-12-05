# 2026-12-05 开发增量：嵌套外部调用错误展开

## 本轮目标

将外部 Dispatch 的错误路径推进到嵌套过程和活动错误处理程序场景，验证 HostError 不会绕过 VBA 过程级错误状态机，也不会错误地重入当前活动 Handler。

## 实现与回归覆盖

在 `internal/interpreter/external_registry_test.go` 新增 `TestNestedExternalDispatchErrorSkipsActiveMiddleHandler`：

1. 叶过程调用已注册 Type Library 的外部 `Refresh` 方法。
2. 宿主返回带有 Number、Description、Source、HelpFile、HelpContext 和 Cause 的结构化 HostError。
3. 中间过程先因 VBA `Err.Raise` 进入自己的 Handler，再从活动 Handler 中调用叶过程。
4. 叶过程的外部 Dispatch 失败后，错误不能重入中间过程的活动 Handler，而应向外传播到外层过程的非活动 Handler。
5. 外层 Handler 检查错误号、来源和描述，并通过 `Resume Next` 恢复后续执行。
6. 验证过程调用栈和变量环境恢复。

更新 `docs/HOST_ADAPTER.md`，明确 Adapter 不负责实现 VBA handler 搜索，也不得吞掉或改写嵌套调用的 HostError。

## 提交

- `f312dce` — 新增嵌套外部 Dispatch 错误展开测试
- `9dd32dc` — 将测试断言保持为接口安全形式
- `0792b2c` — 记录 Host Adapter 的嵌套错误传播规则

## 验收状态

未运行本地 Go 工具链。仍需执行 `gofmt`、定向测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...`。CI workflow 运行记录需在提交后查询；没有记录时保持待验收状态。
