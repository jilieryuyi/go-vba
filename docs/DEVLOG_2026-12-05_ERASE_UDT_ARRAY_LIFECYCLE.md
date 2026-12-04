# 2026-12-05 开发增量：Erase 的 UDT 数组生命周期

## 本次实现

- 在 `internal/runtime/variant_test.go` 新增 `TestEraseArrayPreservesNestedUDTDeclarationDefault`。
- 固定数组 Erase：验证不释放维度与边界，所有元素恢复为声明时的 UDT 默认值。
- 动态数组 Erase：验证释放分配状态，访问旧下标返回 `ErrArrayNotAllocated`。
- 动态数组 Erase 后再次 ReDim：验证原始声明默认值仍然保留，嵌套 UDT 字段重新初始化。
- 覆盖 UDT 项目级 identity、嵌套字段以及 Host 对象引用 identity，确保值类型深拷贝不会错误复制 Host 对象。

## VBA 语义边界

本轮针对 runtime 层 `EraseArray(fixed bool)` 的既有契约建立回归测试：fixed=true 重置元素但保留数组分配；fixed=false 释放动态数组分配但保留元素默认值。此处不将该接口扩展为解释器层的声明推断；固定/动态属性仍由声明元数据提供。

## 提交

- `eed2c292`：增加固定与动态 UDT 数组 Erase 生命周期测试。

## 验收状态

- 测试已提交；尚未在本执行环境运行 Go 编译或测试。
- 最近 Actions 的失败均需检查 Job 是否真正分配 Runner；若 `runner_id=0` 且 steps 为空，属于调度/Runner 基础设施失败，不能作为源码测试结论。

## 下一步

- 补充 Erase 对 Enum 数组、Object 数组及嵌套数组默认值的覆盖。
- 继续检查 ByVal 数组参数复制和 Host ByRef 写回的声明元数据保留。
- 在可用 Runner 上运行 `go test ./internal/runtime`、`go test ./...`。

## Enum / Object 数组补充覆盖

- 新增 `TestEraseArrayRetainsEnumAndObjectElementContracts`。
- Enum 数组 Erase 后验证数值重置为默认值，Enum 名称与声明 identity 仍保留。
- Object 数组 Erase 后验证元素恢复为 Nothing；随后仍拒绝标量赋值、接受对象引用赋值。
- 代码提交：`2bde1bac`。
