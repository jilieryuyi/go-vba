# 2026-12-05 开发增量：不同 Host Array wrapper 的别名生命周期

## 本轮目标

将 Host 数组别名测试从“同一个 Reference 实例传入两次”扩展到“两个不同 Adapter wrapper 指向同一个 Host storage”。这更接近真实 Office/宿主适配器按参数构造独立引用对象的使用方式。

## 新增测试

新增 `TestHostProcedureDistinctArrayAliasWrappersReDimAndWriteBackOnce`，位于 `internal/interpreter/host_procedure_transaction_test.go`。

测试使用两个不同 wrapper：
- `ArgumentReferenceIdentity` 相同，表示同一 ByRef Host 位置。
- `ArrayStorageIdentity` 相同，显式选择跨 wrapper ArrayMetadata snapshot 共享协议。
- Read/Write 委托给同一个 Host storage。
- ArrayMetadata 从共享 storage 读取最新元数据。

VBA 过程通过第一个别名执行 `ReDim Preserve`，再通过第二个别名写入新分配的元素。

验证内容：
1. 两个 wrapper 各自的 ByRef identity 只采样一次。
2. 显式 opt-in 的 ArrayMetadata snapshot 总共只采样一次。
3. 两个参数共享一次 Host Read 和一次 Host Write。
4. 新 Bounds 与 Host ArrayMetadata 一致。
5. Preserve 保留旧元素，新分配元素通过另一个别名可见。
6. 两个返回参数都携带相同 Bounds 和最终数组内容。

## 提交

- 测试：`0b2d567`

## 验收状态

尚未取得可诊断 Go 测试结果；不宣称 gofmt、定向测试、全量测试或 vet 通过。

## 下一步

补齐同一 wrapper/不同 wrapper 两类别名在 Host 数组写回失败时的事务行为，尤其是多个 wrapper 的 Write 委托一致性、失败时只补偿一次物理 storage，以及 rollback error 的结构化归因。
