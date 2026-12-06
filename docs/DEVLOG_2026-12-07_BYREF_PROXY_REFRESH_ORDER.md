# ByRef 代理在后续实参副作用后的值刷新回归

日期：2026-12-07

## 背景

过程调用的显式实参按源码顺序求值。一个 ByRef 实参完成 LValue 解析后，后续实参表达式仍可能通过另一次过程调用修改同一存储位置。ByRef 绑定保存的是存储位置，不是实参初次求值时的不可变值快照；被调用过程建立激活帧时，参数声明验证和初始值必须与该位置的当前状态一致。

此前的刷新覆盖了动态数组、UDT 数组字段和嵌套 UDT 数组元素字段。本轮补充普通标量代理路径，避免测试只覆盖数组形状变化。

## 本轮变更

新增 `internal/interpreter/byref_proxy_refresh_order_test.go`：

- `TestByRefArrayElementRefreshesAfterLaterArgumentMutation`：第一个实参绑定 `values(0)`，后一个实参函数将该元素改为 7；被调用过程按 ByRef 读取并增加 6，预期结果为 13。
- `TestByRefUDTScalarFieldRefreshesAfterLaterArgumentMutation`：第一个实参绑定 `counter.Value`，后一个实参函数将字段改为 7；被调用过程按 ByRef 读取并增加 6，预期结果为 13。

本轮只增加回归测试，没有改变解释器运行时行为。测试针对已有 `refreshByRefValue` 选择性刷新契约：本地数组元素和 UDT 字段代理可以安全重读；Host Property Get / indexed dispatch 代理不能在帧入口无条件重读，以免重复触发外部代码。

## 验证状态

- 测试文件已提交；当前尚无本地 Go 工具链执行结果。
- 必须由可用 CI Runner 执行格式检查、解释器测试、全量测试、Race Detector 和 Vet 后，才能将这些测试标记为通过。
- 若 Actions 再次出现 runner 未分配或 job steps 为空，应记录为基础设施未验证，不能等同于测试通过或代码失败。

## 后续

1. 在有 Runner 时先运行两个新增用例及已有 ByRef 刷新回归。
2. 运行 `go test ./...`、`go test -race ./...`、`go vet ./...`。
3. 若通过，再扩展到嵌套 UDT 标量字段及混合 ByVal/ByRef 别名场景；不要为了覆盖率而无证据地扩大代理重读范围。
