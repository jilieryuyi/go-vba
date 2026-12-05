# 2026-12-05 开发增量：固定 LastDllError 与 Err.Raise 的生命周期边界

## 背景

上一增量公开了 `EvaluationContext.RecordLastDllError` 与 `Session.RecordLastDllError`。本轮进一步固定该宿主状态与 VBA 自身错误属性之间的生命周期边界，防止后续错误处理改造将两类状态混为一谈。

## 语义约束

- 宿主调用 `RecordLastDllError` 时更新当前 Session 的 `Err.LastDllError`。
- `Err.Raise` 更新 Number、Description、Source、HelpFile、HelpContext 以及最近一次 Raise 记录，但不应隐式清除宿主提供的 LastDllError。
- 对 `Err.Number` 等普通属性赋值也不应修改 LastDllError。
- `Err.Clear` 是显式清理操作，会将 LastDllError 置零。
- 失败的 `Err.Raise` 必须保持整个 Err 状态原子不变；既有回归测试已将 LastDllError 纳入完整状态快照比较。

## 本轮变更

- 新增 `TestErrRaiseAndNumberAssignmentPreserveLastDllError`：通过 `On Error Resume Next` 执行 `Err.Raise`，随后写入 `Err.Number`，确认 LastDllError 仍保留宿主传入的 signed 32-bit 值。
- 更新 `docs/HOST_ADAPTER.md`，明确 LastDllError 不随普通 Err 属性写入或 Raise 隐式清零。

## 提交

- `6a9e9a4` — 增加 Raise/Number assignment 生命周期回归测试
- `5e89ea0` — 补充 Host Adapter 生命周期文档

## 验收

本轮未运行本地 Go 工具链。需在 CI 或本地执行 `gofmt`、定向测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...` 后再标记通过。
