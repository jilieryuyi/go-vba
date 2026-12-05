# 2026-12-05 开发增量：保留 HostError 外层包装错误链

## 问题

`runtime.MapError` 使用 `errors.As` 定位嵌套的 `HostError` 后，直接从 `HostError.Cause` 递归映射。若 HostError 外层还有 `fmt.Errorf`、`errors.Join` 或其他 Adapter 包装，这些包装节点会从最终 `RuntimeError` 的 Cause 链中消失，导致外层 sentinel / typed error 无法再通过 `errors.Is` 或 `errors.As` 检索。

## 修改

- 保留现有 HostError 元数据覆盖规则与嵌套 RuntimeError 映射行为。
- 当传入的 error 本身不是被定位到的 HostError 时，将原始外层 error chain 挂到映射结果的 Cause 上。
- 直接传入 HostError 时维持原有 Cause 行为，避免改变既有错误链结构。

## 回归测试

新增 `internal/runtime/errors_wrapped_host_test.go`：

- HostError 外层同时存在 fmt 包装与 errors.Join 时，验证 HostError Number/Description 仍优先，同时外层和 Host Cause 均可由 errors.Is 检索。
- HostError 无 Cause、外层存在 sentinel 时，验证外层错误链仍可检索。

## 提交

- 实现：`e347585`
- 测试：`2bbdd89`

## 验收状态

提交后查询 push workflow runs 未返回对应运行记录。本轮没有可用的本地仓库工作树与 Go 工具链验收结果；未运行 gofmt、定向测试、`go test ./...`、race 或 `go vet ./...`。因此新增测试和实现仍标记为待 CI / 本地执行验证，不宣称通过。
