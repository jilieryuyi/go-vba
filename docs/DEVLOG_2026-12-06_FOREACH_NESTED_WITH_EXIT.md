# 2026-12-06 — For Each 中 Exit For 穿越嵌套 With

## 本轮变更

在 `internal/interpreter/with_foreach_control_test.go` 新增 `TestExitForInsideNestedWithForEachRestoresAllReceivers`。

该场景在 For Each 枚举期间进入两层 With，并在内层执行 Exit For。验证：

- Exit For 终止所属 For Each 枚举，而不是只退出 With。
- 外层和内层 With 的对象成员均按前两项枚举值修改。
- 枚举器只初始化一次，不会因控制流恢复而重新创建。
- 循环后语句继续执行。
- With 接收者栈与单元格栈均被清理。

## 验证状态

代码已提交。GitHub Actions 结果需单独检查；此前 CI 多次在 runner 分配前失败（`runner_id=0`、`steps=[]`），不能据此认定测试通过。建议 runner 恢复后执行：

- `go test ./internal/interpreter -run 'TestExitForInsideNestedWithForEachRestoresAllReceivers$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 后续

继续覆盖 For Each 与多层 With 的错误恢复、Exit Do/Exit For 的目标循环解析，以及 Resume / Resume Next 后枚举器和作用域帧的状态一致性。

项目边界：GoVBA 实现 VBA 语言运行时；Office 对象模型通过 Host Adapter 对接用户已有的 Go Office 内核。
