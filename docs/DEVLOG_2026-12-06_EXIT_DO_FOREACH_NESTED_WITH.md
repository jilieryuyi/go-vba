# 2026-12-06 — Exit Do 穿越 For Each 与嵌套 With

## 本轮变更

新增 `TestExitDoInsideForEachAndNestedWithUnwindsBothLoopsAndReceivers`，验证外层 Do、内层 For Each、两层 With 同时存在时，从最内层执行 `Exit Do` 的控制流行为。

断言覆盖：
- Exit Do 直接退出拥有该语句的外层 Do，而不是仅退出内层 For Each。
- 当前枚举项之后不再继续执行，枚举器只初始化一次。
- 两层 With 对象仅处理已经执行的两个枚举项。
- Do 之后的语句正常执行。
- With 接收者栈、With 单元格栈以及 loop continuation 均无残留。

## 验证状态

已提交测试和文档。此环境未运行本地 Go 测试；CI 结果需以 Runner 实际执行的测试步骤为准，不能把 Runner 分配失败视为测试通过。

建议在 CI 可用后执行：

- `go test ./internal/interpreter -run 'TestExitDoInsideForEachAndNestedWithUnwindsBothLoopsAndReceivers$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 架构边界

GoVBA 负责 VBA 语言运行时。Office 对象模型与文档操作能力通过 Host Adapter 对接用户已有的 Go Office 内核，不在本项目重复实现。
