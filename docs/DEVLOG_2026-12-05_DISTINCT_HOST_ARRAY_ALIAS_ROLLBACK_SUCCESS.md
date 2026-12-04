# 2026-12-05 开发增量：不同 Host Array wrapper 的成功补偿回滚

## 本轮目标

补齐共享 Host Array storage 的另一种事务结果：Host Write 已经产生部分修改并返回错误，但解释器的补偿写回成功。该场景应保留原始失败原因，同时明确 Host storage 已恢复。

## 新增测试

新增 `TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackSuccess`，位于 `internal/interpreter/host_procedure_transaction_test.go`。

两个不同 wrapper 指向同一数组存储，VBA 通过第一个别名执行 ReDim Preserve，再通过第二个别名修改元素。Host adapter 第一次 Write 先更新数组值和 Bounds metadata，再返回错误；第二次（补偿）Write 正常完成。

测试验证：
1. 主错误 InputIndex 为 1，保留“部分修改后失败”的原始错误。
2. 补偿成功，因此 RollbackErrors 为空，`StorageMayBeInconsistent()` 为 false。
3. 底层 Host storage 只 Read 一次、Write 两次（提交尝试与一次补偿）。
4. 实际 Read/Write 仅经过首个 wrapper；第二 wrapper 不重复访问存储。
5. 两个 wrapper 的身份均采样一次，ArrayMetadata snapshot 共享一次。
6. 原始数组 Bounds、元素值及完整 ArrayArgumentMetadata 恢复到调用前快照。

该测试与本轮先前的“补偿失败”测试形成对照，分别覆盖可恢复与不可恢复两种结果。

## 提交

- 测试主体：`96a8d0c`
- 元数据恢复断言：`6ca71b6`
- 测试结构修正：`1072beb`
- Bounds/元素断言修正：`0ded714`
- 函数闭合修正：`075391b`

## 验收状态

尚未取得可诊断的 runner 日志，也未能在本地运行 Go 测试。本轮不宣称 gofmt、定向测试、全量测试或 vet 通过。测试源码已通过 GitHub API 回读检查，但这不等价于编译验证。

## 下一步

审视 Host array metadata 的快照与恢复契约，补充 metadata 中 ElementDefault、Fixed、ElementTypeIdentity、ObjectTypeName/ObjectTypeIdentity 等声明字段的回滚验证，并继续寻找可获得有效 Go CI 结果的方式。
