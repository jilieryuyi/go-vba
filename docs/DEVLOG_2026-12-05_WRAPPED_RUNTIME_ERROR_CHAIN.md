# 2026-12-05 开发增量：保留 RuntimeError 外层包装链

## 问题

MapError 在通过 errors.As 找到被 fmt.Errorf / errors.Join 包装的 RuntimeError 后，会复制内部 RuntimeError 并返回。此前只复制 CallStack，没有保留 RuntimeError 外层的包装节点，导致 Adapter 添加的操作上下文和外层 sentinel 无法通过 errors.Is 检索。

这与此前修复的 HostError 外层包装链属于同一类问题。

## 修改

- 对直接传入的 *RuntimeError 维持原有复制语义。
- 对包装在其他 error 内部的 RuntimeError，将原始外层 error chain 保留为返回 RuntimeError 的 Cause。
- 使用安全的 *RuntimeError 类型断言识别直接输入，避免对不可比较的 error 动态值执行接口比较。

## 回归测试

新增 `internal/runtime/errors_wrapped_runtime_test.go`：

- fmt.Errorf + errors.Join 组合包装时，保留外层 sentinel 和 RuntimeError 内部 Cause。
- slice-backed、不可比较的自定义 error 作为外层包装时不 panic，且仍可由 errors.Is 检索。
- 确认 CallStack 仍是独立副本，不与原 RuntimeError 共享可变切片。

## 提交

- 实现：`1e44dc8`
- 测试：`2ac99d5`

## 验收

本轮未获得可用的本地 Go 测试环境；GitHub push workflow 查询尚未执行最终验收。因此 gofmt、定向测试、全量测试、race 与 vet 均标记为待验证，不宣称通过。
