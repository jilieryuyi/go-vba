# GoVBA 开发记录：递归 Property Get 的 ByRef index 错误展开

日期：2026-12-06

## 本轮实现

新增 `internal/interpreter/property_get_recursive_byref_error_unwind_test.go`，测试 `TestIndexedPropertyGetByRefIndexSurvivesRecursiveErrorUnwind`。

场景从调用者读取带 ByRef index 参数的索引 Property Get 开始。访问器把 index 转发给递归过程；递归过程每层先修改 index，最深层再通过 Err.Raise 抛出错误。调用者启用 On Error Resume Next 接管错误。

## 覆盖语义

- Property Get 的 ByRef index 必须指向调用者原始变量；
- ByRef index 经访问器转发到多层递归过程后仍保持同一别名；
- 最深层抛错不会回滚此前已经完成的 ByRef 写入；
- 访问器未能返回属性值时，调用者赋值目标保持原值；
- Err.Number、Source、Description 正确保留；
- Resume Next 后调用者继续执行，过程帧和 handler 状态恢复。

## 验收预期

初始 index 为 40，递归深度为 3，每层自增一次；即使最深层抛错，调用者最终仍应观察到 index 为 43。属性结果接收变量保持初始值 -1，后续语句继续执行。

## 验证状态

已提交测试和开发记录。当前尚未取得 Go 测试实际执行结果；CI 必须等 Runner 分配并执行测试步骤后才能判定。
