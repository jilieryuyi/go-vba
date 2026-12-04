# 2026-12-05 开发增量：Host ByRef 写回逆序回滚与错误聚合

## 本轮目标

将上一轮对 `HostArgumentWriteError` 的类型级测试推进到真实 Host procedure 调用路径，验证多参数提交失败时的补偿写回顺序与错误可观测性。

## 实现与测试

新增 `internal/interpreter/host_procedure_transaction_test.go` 中的 `TestHostProcedureWriteFailureRollsBackInReverseOrderAndAggregatesFailures`。

测试注册一个含两个独立 Long ByRef 参数的公开过程。过程分别修改两个参数，随后通过 Host Adapter 注入第二个参数提交失败，并分别注入第二个参数和第一个参数的回滚失败。

断言覆盖：

1. 正常提交按输入顺序执行：first、second。
2. 提交失败后按逆序补偿：second、first。
3. 主错误的参数索引为 2，且可通过 `errors.Is` 匹配。
4. 两个回滚错误都被收集，并可通过 `errors.Is` 遍历。
5. `StorageMayBeInconsistent()` 在回滚失败时返回 true。
6. Host 事件顺序严格为 `first:1, second:1, second:2, first:2`。
7. 两个 Host 存储值符合各自失败写入/失败回滚后的实际状态。

该测试覆盖了当前实现的补偿写回语义：即使某个提交 Write 返回错误，解释器也会尝试恢复该位置，再继续恢复所有此前提交的位置；回滚失败不会阻止后续回滚尝试。

## 提交

- 测试主体：`37b011b`
- 事件断言格式修正：`10319f6`

## 验收状态

尚未取得可诊断的 Go 工具链结果。GitHub Actions 近期 Job 仍表现为 failure 且 steps/logs_url 为空；本轮不宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。

## 下一步

继续覆盖 Host 数组写回失败与元数据一致性：成功提交 ReDim 后发布新 Bounds；后续参数写回失败触发回滚时，元数据必须同步恢复原 Bounds；若 Host Write 在返回错误前已产生部分修改，回滚成功与失败两种路径都要有端到端断言。随后再验证同一物理数组经多个别名参数只发生一次 Write。
