# 嵌套 UDT 标量字段的 ByRef 刷新顺序回归

日期：2026-12-07

## 背景与目标

上一轮覆盖了数组元素和单层 UDT 标量字段：先解析第一个 ByRef 实参，再由后续 ByVal 实参调用函数修改同一位置，最后检查被调过程读取到的是最新值。

本轮将同一时序推进到多层 UDT 字段代理，检查 `source.Payload.Value` 的代理链能否逐层回到根存储并读取最新字段，而不是保留中间 UDT 的旧值副本。

## 变更

新增 `internal/interpreter/byref_nested_udt_scalar_refresh_order_test.go`：

- 定义 `ContainerRecord.Payload As LeafRecord`，叶节点包含 Long 字段 `Value`。
- 第一个参数以 ByRef 传递 `source.Payload.Value`。
- 后续 ByVal 实参调用函数，将同一字段改为 7 并返回 6。
- 被调过程将 ByRef 目标增加 6，预期返回值和调用方最终字段值均为 13。

本轮只增加回归测试，不改变运行时实现。测试同时断言返回值和根 UDT 中的实际存储值，避免只验证参数局部视图。

## 验证

当前 GitHub Actions 的历史失败均显示 Runner 未分配（`runner_id=0`、`steps=[]`）。新增测试尚未获得真实 gofmt、编译或执行结果。不能把工作流状态解释为测试通过或代码失败。

验证顺序：
1. 新增嵌套字段用例与上一轮两个刷新顺序用例。
2. 既有 ByRef 刷新、嵌套 UDT 别名、UDT 数组字段回归。
3. `go test ./...`、`go test -race ./...`、`go vet ./...`。

## 后续

如果该测试在真实 Runner 上通过，再检查嵌套父 UDT 被整体替换时的代理链刷新，以及混合 ByVal/ByRef 参数中同一存储位置的值/引用语义。不要对 Host 属性代理引入无条件重读。
