# 2026-12-06 — With 与 Do 循环控制流回归

## 本轮变更

扩展 `internal/interpreter/with_loop_control_test.go`，新增两条源代码级回归：

1. **With 内执行 Exit Do**：验证退出动作穿过 With 作用域后终止所属 Do While，循环后的语句继续执行，并且 With 值栈与存储单元格栈均恢复为空。
2. **Do While 中的 With 遇到重复错误并 Resume Next**：验证每轮错误处理后，循环条件、循环变量、With 接收者和剩余语句仍保持正确关联；两轮错误均被处理，目标成员累计值为 3。

## 验证

- 测试已提交，等待 GitHub Actions 对最新提交执行。
- 此前 Actions 的失败发生在 runner 分配前（`runner_id=0`、`steps=[]`），因此不能视为 Go 测试失败，也不能视为测试通过。
- 后续应在可用 runner 上执行 `go test ./internal/interpreter -run 'Test(ExitDoInsideWithRestoresReceiverAndStopsLoop|WithInsideDoWhileRepeatedResumeNextFaultsPreservesLoopAndReceiver)$' -count=1`，再执行 `go test ./...`、`go test -race ./...` 和 `go vet ./...`。

## 后续

继续覆盖 With 与 Do Until、Do 循环后置条件、Exit Function/Exit Sub 以及多层循环嵌套的交互。只有在回归测试暴露语义缺陷时才修改解释器，避免为测试而引入不必要的运行时分支。

本项目仍专注于 VBA 语言解析、解释执行与运行时。Office 对象模型由后续 Host Adapter 对接用户已有的 Go Office 内核，不在本轮重建。
