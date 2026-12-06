# 2026-12-06 — For Each + 嵌套 With 的错误处理器重入

## 本轮变更

新增 `TestNestedWithForEachResumeRetryReentersHandlerWithoutLosingEnumerator`，覆盖循环体内异常经 `Resume` 重试后再次失败、重新进入同一错误处理器、修复状态后再次 Resume 的组合路径。

验证点：
- 首次 Resume 再次遇到除零异常时，错误处理器可以重新进入。
- 第二次 Resume 成功重试原语句，不丢失 For Each 当前枚举项。
- 循环体前后计数均为 2，避免重试导致循环体重复执行或跳过。
- 两个 With 接收者的成员结果均正确。
- 枚举器只创建一次。
- With 接收者栈、单元格栈及 Resume continuation 状态在成功后清理。

## 验证状态

本轮提交了回归测试，但当前执行环境没有本地 Go 测试能力，不能将测试描述为已通过。应在 CI Runner 恢复后执行：

- `go test ./internal/interpreter -run 'TestNestedWithForEachResumeRetryReentersHandlerWithoutLosingEnumerator$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 架构边界

GoVBA 继续专注 VBA 语言运行时（解析、语义、解释执行、错误处理及语言内建能力）。Office 对象模型和文档操作仍通过 Host Adapter 对接用户已有的 Go Office 内核，不在本项目重复实现 Office 内核。
