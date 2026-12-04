# 2026-12-05 开发增量：UDT 数组 Host 部分写回失败后的元数据恢复

- 新增 `TestStandardModuleHostByRefUDTArrayReDimPreservePartialWriteFailureRestoresDeclarationMetadata`。
- 通过 Host ByRef UDT 动态数组执行 `ReDim Preserve`，注入“Host 已接收新数组并更新 Bounds 后才返回错误”的部分写回失败。
- 验证解释器执行补偿写回后恢复原始数组 Bounds、原有 UDT 元素值、每个元素的 UDT declaration identity，以及 Host ArrayArgumentMetadata 的 ElementDefault、ElementTypeIdentity 和 Bounds。
- 该用例将已有 Long 数组的部分写入回滚覆盖扩展到 UDT 类型身份元数据，重点防止只恢复数组值却遗留新 Bounds 或类型声明信息。
- 代码提交：`316b7deb719320ec2fb417c52af760ec5fa44e5b`（随后通过 `b14030a` 修正测试使用的 Variant 字段读取 API）。
- 验收：尚未获得本地 Go 测试或 GitHub Actions 成功结果；不得标记为通过。
- 下一步：扩展 Enum 数组部分写回回滚，并验证共享 identity 的 UDT/Enum 别名数组只执行一次提交与一次补偿恢复。
