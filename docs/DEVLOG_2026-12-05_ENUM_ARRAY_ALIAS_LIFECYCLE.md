# 2026-12-05 开发增量：跨参数别名 Enum 数组生命周期

- 新增 `TestStandardModuleHostByRefEnumAliasesEraseThenReDimPreservesDeclarationIdentity`。
- 使用模块级 Enum `Mode`，通过两个独立 Host wrapper、同一稳定 ByRef storage identity，将同一个动态 Enum 数组传给两个 ByRef 参数。
- VBA 过程先执行 `Erase first`，再通过第二个别名执行 `ReDim second(2 To 3)`。
- 验证 Host storage 只读取/写入一次；Bounds、Host ArrayArgumentMetadata、ElementDefault、重新分配后的各元素和两个 updated argument snapshots 均保留同一 Enum declaration identity。
- 代码提交：`12031fecbb01bdf3b982ea106dc4feb0ef2cc4ab`。
- 验收：本轮未执行本地 Go 工具链；等待 GitHub Actions 结果。测试未获得成功结果前不得标记为通过。
- 下一步：覆盖 Enum/UDT 别名数组的 Preserve 与 Host 写回失败后的回滚，特别检查元数据是否与实际 Host 值一同恢复。
