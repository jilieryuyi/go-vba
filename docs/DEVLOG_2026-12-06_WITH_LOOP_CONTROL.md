# 2026-12-06 — With 与循环控制流回归

## 本轮变更

新增 `internal/interpreter/with_loop_control_test.go`，补充两条源代码级回归：

1. **With 位于 For 循环内，且每轮发生一次错误**：错误处理器通过 `Resume Next` 恢复执行。测试检查两轮错误均被处理、With 接收者仍然有效、循环体剩余语句各执行一次，并且最终 With 接收者栈为空。
2. **With 内执行 Exit For**：测试检查退出动作能够穿过 With 块终止所属 For 循环，循环后的语句继续执行，且 With 接收者栈不会泄漏。

提交：`a888f68ce181c939abe8aa6355438f9f81a782ea`

## 验证状态

- 已提交测试代码。
- **尚未验证测试执行结果**：本轮没有可用的本地 Go 工作区；此前 GitHub Actions 多次在 runner 分配前失败，不能据此声称测试通过。
- 后续应在可用 Go runner 上执行：
  - `gofmt -w internal/interpreter/with_loop_control_test.go`
  - `go test ./internal/interpreter -run 'Test(WithInsideForRepeatedResumeNextFaultsPreservesLoopAndReceiver|ExitForInsideWithRestoresReceiverAndStopsLoop)$' -count=1`
  - `go test ./...`
  - `go test -race ./...`
  - `go vet ./...`

## 后续工作

- 扩展 With + For Each 的 repeated-fault 与 Exit For/Exit Function 控制流组合。
- 覆盖嵌套 With、嵌套循环、Resume Next 后退出循环的组合。
- 对照 VBA 参考行为确认错误处理恢复点与循环控制变量的最终值。
- 不把 With 栈清理与循环恢复逻辑局限于测试层；若回归暴露缺陷，再按最小语义边界修复解释器。

Office 对象模型仍不属于语言运行时。本项目继续通过 Host Adapter 对接用户已有的 Go Office 内核。
