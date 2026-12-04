# 2026-12-05 开发增量：Enum 数组 Host 部分写回失败后的元数据恢复

- 新增 `TestStandardModuleHostByRefEnumArrayReDimPreservePartialWriteFailureRestoresDeclarationMetadata`。
- Host ByRef Enum 动态数组执行 `ReDim Preserve`；测试适配器先接收新数组并更新 Bounds，再模拟写回返回错误。
- 验证补偿写回恢复原始 Bounds、Enum 元素数值及类型名/声明 identity，同时恢复 Host ArrayArgumentMetadata 的 Enum ElementDefault、ElementTypeIdentity 与 Bounds。
- 与 UDT 对应测试互补，覆盖两种具名声明数组在部分写回失败后的元数据恢复。
- 代码提交：`17cb2260ffab603682a89d37a5fb94a6bf16c9a7`。
- 验收：未执行本地 Go 工具链；CI 尚未确认成功，不得标记为通过。
- 下一步：在共享 ByRef storage identity 的 UDT/Enum 多别名参数上执行 Preserve 并注入部分写回失败，验证同一 Host 位置只提交/补偿一次且所有 updated snapshots 与恢复后的原始值一致。
