# 2026-12-06 — With 作用域与 Do Until 后置条件恢复

## 本轮变更

扩展 `internal/interpreter/with_loop_control_test.go`，新增：

`TestWithAroundDoUntilResumeRetriesPostConditionWithoutRepeatingBody`

测试将 Do Until 循环放在 With 作用域内部，令后置条件在首次求值时发生除零错误，再由错误处理器修正除数并执行 Resume。验证重点：

- Resume 从失败的后置条件继续，而不是重复执行循环体。
- 循环体中的普通变量修改只发生一次。
- With 接收者在错误处理器跳转与 continuation 重放期间仍可用。
- 执行完成后 With 值栈和单元格栈均无残留。

## 验证状态

- 测试已提交到 main。
- 尚无可用的 Go 测试执行结果。最近 GitHub Actions 在 runner 分配前终止（`runner_id=0`、`steps=[]`），属于 CI 基础设施状态，不能据此判断新增测试通过或失败。
- 后续在可用 runner 上运行：
  - `go test ./internal/interpreter -run 'TestWithAroundDoUntilResumeRetriesPostConditionWithoutRepeatingBody$' -count=1`
  - `go test ./...`
  - `go test -race ./...`
  - `go vet ./...`

## 后续

继续覆盖 With + Do Until 的 Resume Next 行为、Do 循环前置条件与后置条件的组合，以及 Exit Do 穿越嵌套 With 时的控制流边界。只有确认存在语义错误后才修改解释器实现。

GoVBA 仍以 VBA 语言运行时为边界；Office 对象模型后续通过 Host Adapter 对接用户已有的 Go Office 内核。
