# 2026-12-05 开发增量：外部 Dispatch 错误进入 VBA Err 与 Resume Next

## 本轮目标

把上一轮的 HostError Cause 映射验证推进到实际 Type Library 外部成员调用路径，确认宿主 Dispatch 失败不是只在独立映射函数中正确，而是能进入 VBA 过程级错误处理。

## 实现

在 `internal/interpreter/external_registry_test.go` 新增 `TestExternalDispatchHostErrorFlowsThroughResumeNextAndErrObject`，覆盖完整调用链：

1. 注册包含 `IFailingDispatchWidget.Refresh` 的 Type Library。
2. 将实现 `runtime.DispatchMemberInvoker` 的宿主对象注入 VBA 变量。
3. 宿主调用返回 `runtime.HostError`，错误号为零，Cause 由 `errors.Join(fs.ErrPermission, diagnostic)` 组成。
4. VBA 执行 `On Error Resume Next` 后调用 `widget.Refresh`。
5. 验证错误映射为 VBA 错误 70，且宿主 Description、Source、HelpFile、HelpContext 保留。
6. 验证调用后的 VBA 语句继续执行。
7. 验证 `Err.Clear` 清除公开 Err 属性。

## Host Adapter 文档

更新 `docs/HOST_ADAPTER.md`，明确外部 Dispatch 返回错误如何进入当前 VBA 语句的错误处理路径，并说明适配器不应吞掉错误或自行修改解释器 Err 对象。

## 提交

- `37f4151` — 外部 Dispatch HostError / Resume Next 集成回归测试
- `eb0a2f4` — 调整测试断言，使其匹配 Err 状态实际公开契约
- `37bb18e` — 外部 Dispatch 错误处理适配器文档

## 验收状态

本轮没有本地 Go 工具链执行结果。必须运行 `gofmt`、定向测试、`go test ./...`、`go test -race ./...`、`go vet ./...`。GitHub Actions workflow 查询无运行记录时，不得将本轮标记为测试通过。
