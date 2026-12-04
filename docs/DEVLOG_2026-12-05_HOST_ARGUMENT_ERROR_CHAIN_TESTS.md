# 2026-12-05 开发增量：Host ByRef 写回错误链验收

## 背景

Host ByRef 参数采用分阶段写回。某个 Host Write 失败后，解释器会尝试按逆序恢复已处理的 Host 位置，并通过 `HostArgumentWriteError` 保留主写入错误与每个回滚错误。

该错误类型承诺支持标准库 `errors.Is` / `errors.As`，并通过 `StorageMayBeInconsistent` 明确告知调用方是否存在未成功恢复的位置。本轮补齐该公共错误契约的独立回归测试。

## 新增测试

新增 `internal/interpreter/host_procedure_error_test.go`：

- `TestHostArgumentWriteErrorExposesPrimaryAndRollbackCauses`：验证 `errors.Is` 可分别匹配主写入错误和回滚错误，`errors.As` 可取得带参数序号的 `HostArgumentRollbackError`，并确认回滚失败时存储可能不一致。
- `TestHostArgumentWriteErrorReportsConsistentStorageWhenRollbackSucceeds`：验证没有回滚错误时状态报告为未发现无法恢复的位置，同时主错误仍可匹配。
- `TestHostArgumentWriteErrorNilReceiverIsSafe`：验证 nil 接收者的 Error、Unwrap 与一致性查询不会 panic。

## 验收限制

本环境无法解析 github.com，不能在容器中 clone 仓库运行 Go 测试。最近的 GitHub Actions job 也返回空 steps / logs_url，因此本轮只确认测试已提交，不宣称 gofmt 或测试通过。

## 提交

- `6d541b4` — `test(interpreter): verify Host argument rollback error chains`

## 后续

继续补齐 Host procedure 写回的端到端测试：多个独立 Host 参数按顺序提交、后续写失败后的逆序回滚、回滚失败的多错误链，以及别名参数只进行一次物理写回。
