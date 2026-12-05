# 2026-12-05 开发增量：HostError 多重 Cause 的 VBA 映射

## 背景

Office 内核或其他宿主适配器可能同时掌握一个标准平台错误（例如文件权限拒绝）和额外的提供程序诊断原因。使用 `errors.Join` 组合这些 Cause 后，GoVBA 必须既正确分类 VBA 错误号，也不能丢失宿主提供的元数据和诊断链。

## 本轮变更

- 新增 `TestMapExecutionErrorPreservesHostMetadataAcrossJoinedCauses`：HostError 的 Cause 同时包含 `fs.ErrPermission` 与提供程序诊断错误，验证映射为 VBA 错误 70，并保留 Description、Source、HelpFile、HelpContext 以及两个 Cause。
- 新增 `TestMapExecutionErrorDoesNotReplaceExplicitHostNumberForJoinedCause`：HostError 显式提供错误号 440，Cause 中包含可映射为 35 的 `ErrUnknownProcedure` 和额外诊断错误，验证宿主显式错误号优先，两个 Cause 均可检查。
- 更新 `docs/HOST_ADAPTER.md`，明确 HostError 多重 Cause 的映射优先级和诊断保留约定。

## 语义约束

1. HostError Number 非零时，宿主指定的 VBA 错误号与描述具有权威性。
2. HostError Number 为零时，运行时可从 Cause 链识别标准 VBA 错误号。
3. HostError 的来源及帮助元数据在分类时保留。
4. errors.Join 中的所有 Cause 必须继续支持 errors.Is / errors.As 遍历。

## 提交

- `4060b01` — 增加 joined HostError 映射回归测试
- `6e78c2b` — 补充 Host Adapter 错误映射文档

## 验收

本轮未运行本地 Go 工具链。需在 CI 或本地执行 `gofmt`、定向测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...` 后再标记通过。
