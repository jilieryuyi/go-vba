# 2026-12-05 开发增量：ByVal Variant 数组 ReDim 隔离

## 本次实现

- 在 `internal/interpreter/standard_procedure_byref_byval_test.go` 新增 `TestStandardProcedureByValVariantArrayReDimIsLocal`。
- 调用者传入一维动态数组，过程参数声明为 `ByVal values As Variant`。
- 被调用过程对 Variant 中承载的数组执行 `ReDim` 并修改元素。
- 验证调用者原数组的元素值与 UBound 均不变。

## 覆盖范围与边界

此前已覆盖 Variant ByVal 数组元素中的嵌套 UDT 字段修改隔离；本轮增加数组结构替换隔离，检查 ReDim 不会把被调用过程的维度变化写回调用者。

这与显式声明的 typed array ByVal 参数路径不同：本测试只覆盖 Variant ByVal 承载数组的路径，不改变参数绑定规划对 typed array ByVal 的现有限制。

## 提交

- `087ef098`：增加 Variant ByVal 数组 ReDim 局部隔离测试。

## 验收状态

- 测试已提交，尚未在本执行环境运行 Go 编译或测试。
- 需要在 Runner 恢复后运行：
  - `go test ./internal/interpreter -run 'TestStandardProcedureByValVariantArray(ReDimIsLocal|DeepCopiesNestedUDT)$' -count=1`
  - `go test ./...`

## 下一步

- 验证 Variant ByVal 数组整体赋值与数组返回值的局部性。
- 扩展混合 UDT/Host 对象数组元素的 identity 测试。
- 继续追踪 Host ByRef 数组的写回失败与回滚边界。
