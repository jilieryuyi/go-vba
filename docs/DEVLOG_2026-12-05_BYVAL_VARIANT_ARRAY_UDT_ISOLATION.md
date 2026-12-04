# 2026-12-05 开发增量：ByVal Variant 数组的嵌套 UDT 隔离

## 本次实现

- 在 `internal/interpreter/standard_procedure_byref_byval_test.go` 新增 `TestStandardProcedureByValVariantArrayDeepCopiesNestedUDT`。
- 通过 Variant ByVal 参数传递包含 UDT 元素的数组。
- 在被调用过程内部修改数组元素的 UDT 字段。
- 验证调用者数组中的 UDT 字段及其嵌套 UDT 字段保持原值。

## 语义边界

当前绑定规划明确拒绝将显式声明为固定类型数组的 ByVal 参数直接绑定（例如 `ByVal values() As Long`），并提示使用 Variant 参数实现值隔离。本测试覆盖该既有支持路径：Variant ByVal 参数承载数组值，验证 Variant 深拷贝边界不仅隔离顶层数组存储，也隔离嵌套 UDT 值。

本轮没有改变参数绑定规则，也没有宣称 VBA 所有数组 ByVal 形式均已支持。

## 提交

- `88e42583`：增加 Variant ByVal 数组嵌套 UDT 隔离测试。

## 验收状态

- 测试代码已提交，尚未在本执行环境运行 Go 编译或测试。
- 需要在 Runner 可用时执行 `go test ./internal/interpreter -run TestStandardProcedureByValVariantArrayDeepCopiesNestedUDT -count=1`，随后执行完整测试。

## 下一步

- 检查 Variant ByVal 数组参数的重新分配（ReDim / 整体赋值）是否仅影响局部参数。
- 覆盖数组中 Host 对象引用保持 identity、UDT 与对象字段混合的深拷贝语义。
- 继续检查 ByRef 数组跨过程转发和 Host 数组写回事务。
