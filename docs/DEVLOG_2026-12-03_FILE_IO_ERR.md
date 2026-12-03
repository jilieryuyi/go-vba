# 2026-12-03 开发增量：文件查询函数 Err.Number 集成回归

- 新增 `internal/interpreter/builtin_file_io_err_integration_test.go`，覆盖 EOF/LOF/Loc/Seek 查询函数在文件号无效或未打开时的 Err.Number。
- 扩展源码级错误矩阵：Print #、Write #、Close #、Line Input #、Input # 对未打开文件号的错误均验证进入 VBA `Err.Number` 状态，预期编号 52。
- 通过 VBA 源码执行入口与 `On Error Resume Next`，覆盖 `EOF(0)`、未打开文件上的 `EOF/LOF/Loc/Seek`。
- 统一断言 `Err.Number = 52`（Bad file name or number），验证内置文件查询函数错误能够进入 VBA 的 Err 状态，而不只是 Go 层返回错误。
- 代码测试提交：`40c6170cd310dcd52c9dcac2d6a979b250ed6175`。
- 验收状态：尚未执行本地 Go 工具链；必须等待 Go 1.23 Runner 实际执行 `gofmt`、`go test ./...`、`go vet ./...`。提交本身不构成测试通过证据。
- 下一步：继续扩展 Get/Put、EOF/短读/短写和访问模式错误矩阵；检查 Provider cause 是否稳定映射到 Err.Number/Description，并以 Go 1.23 CI 的真实 Runner 结果作为验收依据。
