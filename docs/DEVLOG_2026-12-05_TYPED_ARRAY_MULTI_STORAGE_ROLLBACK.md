# 2026-12-05 开发增量：不同 Host 存储位置的 UDT / Enum 数组逆序回滚

- 新增 `TestStandardModuleHostByRefTypedArrayMultiStorageRollbackRestoresInReverseOrder`。
- 同一次 VBA 调用分别修改两个独立 Host ByRef 数组：第一个为模块级 UDT `Record()`，第二个为模块级 Enum `Mode()`；二者均执行 `ReDim Preserve`。
- 第一个 Host Write 成功提交；第二个 Host Write 在修改存储及 Bounds 后注入失败。验证事务回滚按逆序恢复第二个失败位置和第一个已提交位置。
- 验证结构化错误指向第 2 个输入且没有 rollback errors；两个 Host storage 均只 Read 一次、Write 两次（提交/补偿）；两种数组原始 Bounds、元素值、声明 identity 与 Host ArrayArgumentMetadata 均恢复。
- 代码提交：`4b40b58839c30ebf2b9ad2da8c48f6f47ed3e3da`。
- CI 诊断：此前多个失败 Job 在 1 秒内结束，`steps=[]`、`runner_id=0`、`runner_name=""`、`runner_group_id=0`，且没有日志或 artifacts。这更符合 Job 未分配 runner / runner 启动前失败，而不是 Go 测试步骤失败；仍需从 GitHub Actions annotations 或仓库设置侧确认。
- 验收：本地 Go 工具链未运行；新增测试尚未获得有效执行记录，不得标记为通过。
- 下一步：排查 GitHub Actions annotations / runner 分配问题；代码侧继续验证回滚失败时多个 typed array 的错误聚合与 StorageMayBeInconsistent 状态。

## CI runner 诊断更新

- 最新代码 Run #5574（ID `47397556567`）的首次尝试 Job 在约 1 秒内失败；Jobs API 显示 `runner_id=0`、runner name 为空、steps 为空。
- 对该 Job 执行一次官方 rerun 后，Attempt 2 新 Job（ID `145267634802`）同样在约 2 秒内失败，仍是 `runner_id=0`、无 runner、无 steps。
- 工作流文件本身已通过 GitHub Contents API 读取，路径 `.github/workflows/ci.yml`，状态 active；其配置是普通 `ubuntu-latest` job，步骤为 checkout、setup-go、gofmt、go test ./...、go vet ./...。
- 这使“Go 测试断言导致失败”的解释更不成立：runner 在执行任何 workflow step 前未分配。当前集成无法读取该私有仓库的 Actions 管理设置/runner 组状态，也无法通过受限 Fetch 端点读取 check-run annotations；需要在仓库 Settings → Actions → Runners / Actions permissions 检查可用 runner、队列与策略。

