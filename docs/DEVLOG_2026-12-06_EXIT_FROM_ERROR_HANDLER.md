# 2026-12-06 — 错误处理器内退出过程

## 本轮变更

在 `internal/interpreter/procedure_error_state_test.go` 增加两个过程错误状态回归测试：

- `TestExitSubFromActiveErrorHandlerRestoresProcedureAndCallerState`：Sub 的错误处理器处理 Err.Raise 后直接 Exit Sub。检查错误处理器已进入、错误语句之后的过程语句未执行、调用者后续语句继续执行，并且调用帧、变量环境和调用者 On Error Resume Next 模式恢复。
- `TestExitFunctionFromActiveErrorHandlerPreservesAssignedReturnValue`：Function 先赋值返回值，随后触发错误并在错误处理器中 Exit Function。检查此前赋值的返回值保留，处理器执行一次，调用者状态恢复。

## 验证状态

已提交测试变更。当前无法在本地执行 Go 测试；必须等待 GitHub Actions Runner 实际执行测试步骤。Runner 分配失败不等于测试通过，也不等于代码测试失败。

Runner 恢复后建议执行：

- `go test ./internal/interpreter -run 'TestExit(Sub|Function)FromActiveErrorHandler' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`

## 架构边界

GoVBA 实现 VBA 语言运行时；Office 对象模型通过 Host Adapter 对接用户已有的 Go Office 内核，不在本项目重复建设 Office 内核。
