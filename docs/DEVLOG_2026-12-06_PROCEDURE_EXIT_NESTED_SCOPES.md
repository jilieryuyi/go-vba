# 2026-12-06 — Exit Function / Exit Sub 跨越循环与 With

## 本轮变更

在 `internal/interpreter/procedure_test.go` 新增两个过程级回归测试：

### `TestExitFunctionInsideForEachAndNestedWithRestoresProcedureFrame`

Function 在 For Each 内嵌套两层 With，并在第二个枚举项执行 Exit Function。验证函数返回已赋值的返回值、循环不再继续、两个 With 对象只处理前两个枚举项、枚举器仅创建一次，以及过程调用帧和 With 栈正确恢复。

### `TestExitSubInsideDoAndNestedWithRestoresProcedureFrame`

Sub 在 Do 循环内嵌套两层 With，并从最内层执行 Exit Sub。验证过程立即返回、不执行循环后的语句、对象修改保留且过程帧与 With 栈完整清理。

## 验证状态

本轮仅确认代码已提交；没有可用的本地 Go 执行环境。CI 若仍在 Runner 分配前失败，不能据此认定测试通过或代码测试失败。Runner 恢复后应执行：

- `go test ./internal/interpreter -run 'TestExit(Function|Sub)Inside.*RestoresProcedureFrame$' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 架构边界

GoVBA 实现 VBA 语言运行时；Office 对象模型通过 Host Adapter 对接用户已有的 Go Office 内核。本项目不重复开发 Office 内核。
