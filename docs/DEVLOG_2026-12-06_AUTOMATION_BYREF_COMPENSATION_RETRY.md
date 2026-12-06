# 2026-12-06 Automation ByRef 补偿重试

## 本批次目标

完善 Automation Dispatch 的 ByRef 写回失败恢复路径，确保多个调用方存储位置在部分写回失败时，仍能按逆序恢复，并允许对暂时失败的恢复操作进行安全重试。

## 已完成

- `AutomationDispatchReferenceSet` 在 `WriteBack` 中按绑定顺序写回；发生后续失败时，对已成功写入的位置按逆序执行补偿。
- 补偿失败的 binding 会保留在 `compensationPending`，不会因首次恢复失败而丢失。
- `RetryCompensation` 按待补偿队列当前顺序重试。该队列本身按首次补偿的逆序生成，因此重试继续遵循逆序恢复规则。
- 重试成功的条目从待处理队列移除；仍失败的条目保留，以支持后续重试。
- 无待处理补偿时重复调用重试是幂等的。
- 新增多位置回归测试：三个 ByRef 参数中第三个写回失败，前两个的首次补偿也失败；随后验证重试按第二个、第一个的顺序执行，并确认调用方值恢复到初始快照。

## 相关实现

- `internal/runtime/automation_dispatch_reference.go`
- `internal/runtime/automation_dispatch_reference_test.go`

## 验证状态

- 已提交针对多条补偿记录及逆序重试的回归测试。
- 本次提交后尚未观察到对应的 GitHub Actions push workflow run；因此不能将本批次标记为 CI 已通过。
- 合并前仍需在可用 Go 1.23 环境执行 `gofmt`、`go test ./...`、`go test -race ./...` 和 `go vet ./...`。

## 后续工作

1. 将同一补偿策略纳入 Host Argument Adapter 的端到端故障注入测试，覆盖 DispatchReference 与 HostArgumentReference 的组合。
2. 验证补偿失败与 Host transaction rollback 同时发生时的错误聚合、清理顺序及幂等性。
3. 检查重试期间 reference 生命周期是否仍有效；对已释放或已撤销的引用给出明确诊断，避免将永久性生命周期错误当作可恢复瞬态错误。
4. 回到跨 Project UDT 类型身份组装，推进别名、递归字段依赖、重复名称、循环依赖和 Private 可见性验证。
