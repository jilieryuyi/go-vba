# 2026-12-05 开发增量：不同 Host Array wrapper 的部分写回与回滚失败

## 本轮目标

延续不同 Adapter wrapper 共享同一 Host Array storage 的事务测试，验证写回已产生部分外部修改、随后补偿也失败时，错误和一致性状态仍然准确。

## 新增测试

新增 `TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackFailure`，位于 `internal/interpreter/host_procedure_transaction_test.go`。

测试将同一数组位置通过两个独立 wrapper 传入 VBA ByRef 数组参数：
- 两个 wrapper 的 `ArgumentReferenceIdentity` 相同。
- 两个 wrapper 的 `ArrayStorageIdentity` 相同。
- 两个 wrapper 委托给同一个 Host storage。
- 第一次物理 Write 先更新数组值与 Bounds metadata，再返回错误。
- 补偿 Write 在执行恢复前再次失败。

关键断言：
1. Host storage 只 Read 一次。
2. Host storage 总共 Write 两次：一次提交尝试、一次补偿尝试；不存在第二 wrapper 的重复物理写入。
3. 只有首个 wrapper 被用于 Read/Write；第二个 wrapper 只参与 identity/metadata 预检。
4. 主错误 InputIndex 为 1，且包含部分写入失败原因。
5. 聚合错误包含一次补偿失败，RollbackErrors 对应输入 1。
6. `StorageMayBeInconsistent()` 为 true。
7. 因补偿在修改前失败，Host 保留部分提交后的数组值与 Bounds metadata；测试明确验证这种状态，而不把它误报为恢复成功。

同时给 alias wrapper 测试代理增加 Read/Write 计数，以便区分 wrapper 调用与底层物理存储调用。

## 提交

- 测试：`d42a5d4`
- 测试断言 import 修正：`753f26b`

## 验收状态

尚未取得可诊断的 GitHub Actions runner 执行日志，也未在本地运行 Go 工具链。本轮测试尚未获得有效执行结果；不宣称 gofmt、定向测试、全量测试或 vet 通过。

## 下一步

继续覆盖相同 alias storage 下“提交失败但补偿成功”的跨 wrapper 情况，并检查错误结构对 wrapper/输入索引的归属是否始终指向首个 stage 输入。
