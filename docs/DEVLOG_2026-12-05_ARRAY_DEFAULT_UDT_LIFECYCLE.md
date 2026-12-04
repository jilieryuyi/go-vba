# 2026-12-05 开发增量：动态数组嵌套 UDT 默认值的 Clone / ReDim 生命周期

## 本次实现

- 在 `internal/runtime/variant_test.go` 新增 `TestArrayDefaultDeepCopySurvivesCloneAndReDim`。
- 覆盖动态数组尚未分配时保留的 UDT 元素默认值：默认值包含 Long、嵌套 UDT、String，以及 Host 对象引用。
- 修改传入构造器的原始 UDT 后，验证数组保存的声明默认值不受影响。
- 克隆未分配数组，再通过克隆数组执行 ReDim，验证嵌套 UDT 默认值、字段值及声明内容仍然完整。
- 验证 ReDim 后的元素保留 Host 对象引用 identity，而不是复制对象实例。
- 验证两个数组元素拥有独立的 UDT 值存储：修改一个元素，不影响另一个元素。

## 提交

- `eec6b3f6`：增加动态数组 UDT 默认值 Clone / ReDim 生命周期测试。
- `5db44984`：调整测试路径，确保从克隆后的未分配数组执行 ReDim。

## 验收状态

- 测试代码已提交；当前执行环境未运行 Go 编译器或测试命令。
- 仓库 Actions 近期存在 runner 分配前失败：Job 返回 `runner_id=0`、空 runner name、空 steps。不能把该状态解释为源码测试通过或测试断言失败。
- 本项仍需在可用 Go 环境执行 `go test ./internal/runtime`，之后执行 `go test ./...`。

## 下一步

- 继续检查数组默认值在 Erase、ReDim Preserve、ByVal 参数复制和 Host ByRef 回写中的声明身份保持。
- 将数组元素默认值、数组元素值、对象引用 identity 三类语义分别建立回归测试，避免将深拷贝误实现为对象实例复制。

## ReDim Preserve 补充覆盖

- 新增 `TestReDimPreserveUsesNestedUDTArrayDefaultForNewElements`。
- 先修改已有 UDT 数组元素，再扩展最后一维；验证旧元素值保留。
- 验证新增元素从声明默认值初始化，包含嵌套 UDT 字段与 Host 对象引用 identity。
- 该测试把普通 ReDim 与 ReDim Preserve 的默认值生命周期分开验证。
- 代码提交：`0c816f3d`。
