# Commit 后清理阶段的重入回归

## 场景

`AutomationOwnedReferenceTransaction.Commit` 在发布 staged 值后，会在事务锁之外释放被替换的 Cell owner 与事务私有快照。COM `Release` 回调属于外部代码，因此可能重入事务 API。

本回归让旧 Cell owner 的 `Release` 回调再次调用 `Stage`。此时 Commit 已完成终态切换，嵌套 Stage 必须拒绝候选值；同时令候选值和旧 owner 的首次 Release 都失败，以验证两份清理义务均被保留。

## 验证约束

- Commit 返回 `*AutomationOwnedReferenceCommitCleanupError`，明确表示发布成功但清理失败。
- 已发布 Cell 值为 VT_I4 2，版本为 1；清理重试不得回滚已发布值。
- 重入 Stage 在终态后被拒绝，其候选 owner 与旧 Cell owner 均进入可重试队列。
- 后续 RetryCleanup 按逆获取顺序释放 N、O，不丢失、不重复释放成功资源。
- 第二次 Commit 仍拒绝已关闭事务。

## 变更

- 新增 `internal/runtime/automation_owned_reference_commit_reentrant_cleanup_test.go`。
- 测试提交：`5b50e9fd8bdcea209c1b227f50f84efde78af706`。

## 验证状态

未在本地执行 Go 工具链；必须以实际启动并执行 Go 步骤的 GitHub Actions 结果为准。Runner 未分配或无步骤的 Workflow 不能视为测试通过或测试失败。
