# 2026-12-05 开发增量：ByVal Variant 数组整体赋值隔离

## 本次实现

新增解释器集成测试 `TestStandardProcedureByValVariantArrayWholeAssignmentIsLocal`：

- 调用者持有一个边界为 `0 To 0` 的 Variant 数组值。
- 另一个变量持有不同边界 `5 To 6` 的数组。
- 将调用者数组以 `ByVal values As Variant` 传入过程。
- 被调用过程执行 `values = replacement`，整体替换参数中的数组值。
- 调用返回后检查调用者数组的元素与 UBound，确保参数整体赋值没有写回调用者。

## 与既有覆盖的关系

该测试与 Variant ByVal 数组元素修改、嵌套 UDT 深拷贝、ReDim 局部性共同覆盖三种不同操作：

1. 修改复合值内部元素；
2. 替换数组存储与边界；
3. 将参数整体赋值为另一个数组。

它不覆盖 ByRef Host ArrayArgumentReference 的写回事务；后者需要基于现有接口单独构造可注入失败的 Host reference 测试。

## 提交

- `6b5012dc`：增加 ByVal Variant 数组整体赋值隔离测试。

## 验收

未获得 Go 编译或测试运行结果。Runner 近期未分配（runner_id=0、steps=0），不能据此判断测试通过。建议执行：

- `go test ./internal/interpreter -run 'TestStandardProcedureByValVariantArray(WholeAssignmentIsLocal|ReDimIsLocal|DeepCopiesNestedUDT)$' -count=1`
- `go test ./...`

## 下一步

检查 Host 数组写回实现的 staging、commit 与错误路径，针对实际接口补充失败注入测试；不要将单个 Host Write 失败误认为已有批量事务保证。
