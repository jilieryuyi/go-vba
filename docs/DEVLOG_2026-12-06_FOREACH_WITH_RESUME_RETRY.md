# 2026-12-06 — For Each + nested With 的 Resume 重试

## 本轮变更

在 `internal/interpreter/with_foreach_control_test.go` 新增 `TestNestedWithForEachResumeRetriesFaultWithoutRecreatingEnumerator`。

测试在 For Each 循环中进入两层 With，在内层成员赋值表达式中触发除零异常。错误处理器修复 divisor 后执行 Resume。断言：

- Resume 重试原失败语句，而不是重跑整个循环体。
- 两个对象成员都按每个枚举项正确累加。
- 循环体前后计数均为 2，处理器只执行一次。
- For Each 枚举器只创建一次，Resume 不会重建枚举器。
- 两层 With 接收者栈与单元格栈正常清理。
- 成功恢复后不保留陈旧的 loop continuation。

## 验证状态

代码已提交。需检查本次 GitHub Actions；此前 runner 多次在任务启动前分配失败，若仍为 `runner_id=0` / `steps=[]`，则不能视为测试通过。建议恢复后执行：

- `go test ./internal/interpreter -run 'TestNestedWithForEachResumeRetriesFaultWithoutRecreatingEnumerator$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 后续

继续验证 Resume Next 在多层 With 中跳过错误语句后的枚举器推进，以及错误处理器自身再次出错时的 handler/continuation 状态隔离。

项目架构边界不变：GoVBA 实现 VBA 语言运行时；Office 对象模型通过 Host Adapter 对接用户已有的 Go Office 内核。
