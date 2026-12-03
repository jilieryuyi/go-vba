# 2026-12-03 开发增量：文件查询函数 Err.Number 集成回归

- 新增 `internal/interpreter/builtin_file_io_err_integration_test.go`。
- 通过 VBA 源码执行入口与 `On Error Resume Next`，覆盖 `EOF(0)`、未打开文件上的 `EOF/LOF/Loc/Seek`。
- 统一断言 `Err.Number = 52`（Bad file name or number），验证内置文件查询函数错误能够进入 VBA 的 Err 状态，而不只是 Go 层返回错误。
- 提交：`262f0ceda41a3a9be1b243cd5b2a12798e08f14f`。
- 验收状态：尚未执行本地 Go 工具链；必须等待 Go 1.23 Runner 实际执行 `gofmt`、`go test ./...`、`go vet ./...`。提交本身不构成测试通过证据。
- 下一步：扩展 Print/Input/Write/Get/Put/Seek 的源码级错误矩阵，重点检查 EOF/短读/短写、非法 file number、访问模式错误及 Provider cause 在 `Err.Number` 中的保留情况。
