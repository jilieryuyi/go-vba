# 2026-12-06 — Exit For 穿越嵌套 With 的回归覆盖

## 本轮变更

在 `internal/interpreter/with_loop_control_test.go` 新增 `TestExitForInsideNestedWithRestoresAllReceivers`。

场景为 For 循环内部嵌套两层 With，在最内层执行 Exit For。测试检查：

- Exit For 退出正确的 For 循环，而不是只退出当前 With。
- 外层与内层 With 的接收者均正确恢复。
- 两个对象成员仅执行两轮修改。
- For 之后的语句继续执行。
- `withStack` 与 `withCellStack` 均无残留。

## 验证状态

本轮提交触发的 GitHub Actions 尚未检查完成；此前连续多次 CI 在 runner 分配前失败（`runner_id=0`、`steps=[]`），不能据此宣称测试通过。待本轮 Actions 结果可用后再核验；恢复后应运行：

- `go test ./internal/interpreter -run 'TestExitForInsideNestedWithRestoresAllReceivers$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 后续

继续补齐 Exit For / Exit Do 与嵌套 With、错误恢复 continuation 的交叉场景。若测试暴露执行状态恢复缺陷，优先修复解释器控制流实现，而非仅调整断言。

项目架构边界：GoVBA 实现 VBA 语言和运行时；Office 对象模型后续通过 Host Adapter 对接用户已有的 Go Office 内核。
