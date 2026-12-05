# 2026-12-05 开发增量：Enum/UDT 共享 ByRef 数组部分写回回滚

## 问题

已有测试覆盖 Enum/UDT 数组通过两个 ByRef 别名执行 ReDim Preserve，并在后续标量参数提交失败时执行一次共享数组回滚；也覆盖了非具名数组共享别名在 Host 数组本身部分写入失败时的补偿。但缺少两类具名声明数组（Enum、UDT）在同一故障场景下的组合验证。

## 实现

在 `internal/interpreter/host_procedure_transaction_test.go` 新增：

`TestHostProcedureTypedArrayAliasesPartialPreserveWriteFailureRollsBackOnce`

分别构造 Enum 与 UDT 数组：
- 同一个 Host 数组存储由两个不同的 ByRef wrapper 暴露。
- VBA 过程通过第二个参数执行 `ReDim Preserve` 并修改新增元素。
- Host 第一次写回先改变数组值和元数据，再返回错误，模拟部分提交。
- 补偿写回恢复原始数组与元数据。

## 验证断言

- Host 物理存储只读取一次、写入两次（一次失败提交、一次补偿）。
- 第一个 wrapper 承担唯一的 Read/Write；第二个 wrapper 不重复访问存储。
- 两个 wrapper 的身份各采样一次，共享元数据只采样一次。
- 补偿后 Bounds、ElementDefault、ElementTypeIdentity 和原始数组元素全部恢复。
- Enum 元素保留声明名称及 identity；UDT 元素保留类型名称、identity 和字段值。
- 成功补偿不应报告 Host storage 可能不一致。

## 验收状态

本轮提交：
- `4f7a147` — 增加 Enum/UDT 共享 ByRef 数组部分写回回滚测试。

未取得真实 Go 测试执行结果前，不标记测试通过。需要 CI Runner 正常执行 `gofmt`、`go test ./internal/interpreter`、`go test ./...` 与 `go test -race ./...`。
