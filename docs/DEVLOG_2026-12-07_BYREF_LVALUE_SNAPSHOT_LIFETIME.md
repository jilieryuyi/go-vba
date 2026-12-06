# ByRef 借用激活帧与调用方 LValue 快照生命周期

日期：2026-12-07

## 检查结论

过程参数绑定通过 `Environment.BindReference` 将 ByRef 形参映射到原始 cell；`Environment.Close` 只释放 `ownerEnvironment` 指向当前环境的 cell。索引成员 LValue 的对象参数快照则由解析实参时的 `EvaluationContext.Variables` 环境登记到 `lvalueCleanup`，并在该环境关闭时清理。

因此，调用方求值期间创建的索引快照不应由借用该代理的 callee activation 提前释放。清理失败时，环境应仅保留失败快照供后续 Close 重试，已成功释放的快照不可再次释放。

## 新增回归

在 `internal/interpreter/environment_close_partial_failure_test.go` 新增 `TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots`：

- caller owner 环境持有两个索引 LValue 快照 A、B，并有一个真实 caller cell 被 borrower 通过 BindReference 借用。
- borrower activation 关闭时，不得释放 caller 的快照或 caller cell。
- owner 关闭时按逆序释放 B、A；B 首次 Release 失败，A 成功。
- 再次关闭 owner 时只重试 B；A 不得二次释放。

测试提交：`d2e7342d842c4a822e58075d07377030af0b6207`，随后将借用引用改为实际 caller-owned cell 的修正提交：`faa182625c7d03e6be74ac81f1ec75a594ca96b3`。

## 验证限制

本测试尚未由 Go Runner 执行。Actions jobs 若显示 `runner_id=0` 且无 steps，只能说明没有实际运行，不能据此判断测试通过或失败。本轮只新增生命周期回归测试，没有修改运行时。

## 下一步

在真实 Runner 可用时执行该测试、`environment_close_partial_failure_test.go` 全文件、ByRef proxy/索引属性/递归展开相关测试，再执行全量测试、race 与 vet。若失败，按真实调用栈修复，不改变已明确的借用与所有权边界。
