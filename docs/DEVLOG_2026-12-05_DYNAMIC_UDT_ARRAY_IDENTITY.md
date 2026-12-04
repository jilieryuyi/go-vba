# 2026-12-05 开发增量：Host ByRef 动态 UDT 数组声明身份

- 新增 `TestStandardModuleHostByRefDynamicUDTArrayEraseThenReDimPreservesDeclarationIdentity`。
- 测试使用模块级 `Type Record` 声明，将带有 project-scoped UDT declaration identity 的动态数组通过 Host ByRef 传入标准模块过程。
- VBA 过程在同一次调用中执行 `Erase values: ReDim values(3 To 4)`，覆盖已分配动态 UDT 数组释放后重新分配的路径。
- 验证 Host 存储只读取一次、只写回一次；重新分配后的 Bounds、ArrayElementDefault、每个数组元素的 UDT 名称与声明 identity，以及 Host ArrayArgumentMetadata 均保持一致。
- 该用例补齐动态 Enum 数组身份生命周期测试的 UDT 对应场景，避免仅验证相同 Variant kind 或 UDT 名称而遗漏声明身份。
- 代码提交：`a296f7882dc3923461a68a0d723b00028073d2a2`。
- 验收：提交后尚未观察到对应 push workflow run；本轮未执行本地 Go 工具链。不得宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 已通过。
- 下一步：检查 ByRef 数组与 Variant 参数共享/冲突的边界，以及多个别名参数跨 `Erase` / `ReDim Preserve` 后的 UDT/Enum 元数据一致性。
