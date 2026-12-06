# 2026-12-06 — With + Do Until 的 Resume Next 与嵌套退出

## 本轮变更

在 `internal/interpreter/with_loop_control_test.go` 增加两项集成回归：

### 1. With + Do Until + Resume Next

后置条件发生除零错误，错误处理器执行 Resume Next。断言：

- 循环体只执行一次，不会错误地重新进入下一轮。
- With 对象成员修改只发生一次。
- Resume Next 后执行 With 作用域之后的语句。
- 错误处理器只执行一次。
- With 接收者栈和单元格栈均恢复为空。

### 2. 嵌套 With 内 Exit Do

在两层 With 内执行 Exit Do。断言：

- 两个 With 接收者在退出循环时均正确恢复。
- 两个对象成员仅按预期修改两次。
- 循环之后的语句继续执行。
- 不残留 With 运行时栈状态。

## 验证状态

测试已提交至 main。GitHub Actions 最近持续在 runner 分配前失败，任务显示 `runner_id=0`、`steps=[]`；因此当前没有可报告的测试通过结果。需在 runner 恢复后执行：

- `go test ./internal/interpreter -run 'Test(WithAroundDoUntilResumeNextSkipsPostConditionAndLeavesScope|ExitDoInsideNestedWithRestoresAllReceivers)$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 后续

继续验证 Exit Do/Exit For 穿越嵌套 With 的组合，以及错误处理器位于循环体内、循环体外时的 continuation 语义。若回归揭示运行时缺陷，再针对 continuation / scope unwind 实现修复。

项目边界不变：实现 VBA 语言与运行时；Office 对象模型通过 Host Adapter 接入用户已有的 Go Office 内核。
