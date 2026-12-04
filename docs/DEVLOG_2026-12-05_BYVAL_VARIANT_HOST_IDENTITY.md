# 2026-12-05 开发增量：Variant ByVal 数组中的 Host 对象 identity

## 本次实现

扩展 `TestStandardProcedureByValVariantArrayDeepCopiesNestedUDT`：

- UDT 元素除普通字段和嵌套 UDT 外，增加一个 Host 对象引用字段。
- ByVal Variant 数组传入过程并触发 UDT 字段修改。
- 调用返回后检查调用者的 UDT 值仍保持原值。
- 同时检查 Host 对象引用仍指向原始对象，验证复合值深拷贝不会错误复制 Host 对象本身。

## 语义边界

Variant 的值复制应递归隔离数组和 UDT 等复合存储；Object 子类型则保留引用 identity。这样既避免 ByVal 参数修改复合值时污染调用者，又不会把 Host 对象伪装成独立副本。

本轮增加的是解释器参数传递集成测试。它并不代表 Host 对象属性/方法调用及其副作用已经具备事务回滚能力。

## 提交

- `43e1939b`：验证 ByVal Variant 数组深拷贝保留 Host 对象 identity。

## 验收状态

尚未获得 Go 测试执行结果。建议运行：

- `go test ./internal/interpreter -run 'TestStandardProcedureByValVariantArray(DeepCopiesNestedUDT|ReDimIsLocal)$' -count=1`
- `go test ./internal/runtime -run 'TestCloneDeepCopiesNestedUDTAndArrayButPreservesObjectIdentity$' -count=1`
- `go test ./...`

## 后续

继续覆盖 Variant ByVal 数组的整体重新赋值、ByRef 别名一致性，以及 Host 数组写回失败的恢复行为。
