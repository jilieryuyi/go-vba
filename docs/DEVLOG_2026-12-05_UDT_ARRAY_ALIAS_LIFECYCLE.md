# 2026-12-05 开发增量：跨参数别名 UDT 数组生命周期

- 新增 `TestStandardModuleHostByRefUDTAliasesEraseThenReDimPreservesDeclarationIdentity`。
- 测试创建模块级 `Type Record` 动态数组，通过两个独立 Host adapter wrapper 以相同 ByRef storage identity 指向同一 Host 存储。
- VBA 过程先经第一个别名执行 `Erase first`，再经第二个别名执行 `ReDim second(2 To 3)`，验证别名共享同一个 staged array，而不是各自持有副本。
- 验证 Host storage 只读取一次、只写回一次；Bounds、Host ArrayArgumentMetadata、ElementDefault、重新分配后的每个元素，以及两个 updated argument snapshots 均保留相同的 UDT declaration identity。
- 代码提交：`787cfbb9b39944de8d4f9dd7bec5a4eb1193a3df`。
- 验收：提交后等待 CI 结果；本轮没有本地 Go 工具链执行结果。未取得成功测试结果前，不得标记为通过。
- 后续：将同一覆盖模式扩展到 Enum 数组，并验证跨参数别名在 ReDim Preserve、写回失败和回滚时的元数据恢复。
