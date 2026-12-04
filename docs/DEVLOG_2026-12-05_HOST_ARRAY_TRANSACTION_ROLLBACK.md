# 2026-12-05 开发增量：Host Array 写回与元数据事务回滚

## 本轮目标

将 Host ByRef 事务测试扩展到数组重分配场景，验证数组值与 Adapter 发布的 Bounds 元数据在失败补偿后保持一致。

## 新增覆盖

在 `internal/interpreter/host_procedure_transaction_test.go` 中新增共享 fixture 和两个端到端测试：

### 后续参数写回失败

`TestHostProcedureArrayReDimMetadataRollsBackAfterLaterArgumentWriteFailure`

- VBA 过程先对 Host 动态数组执行 `ReDim Preserve` 并写入新元素，再修改第二个标量 ByRef 参数。
- 第二个参数的 Host Write 被注入失败。
- 验证解释器补偿写回第一个数组参数。
- 数组 Bounds、所有原始元素以及 Adapter 的 `ArrayMetadata` Bounds 均恢复为调用前状态。
- 第二参数也执行补偿写回；所有恢复成功时 `StorageMayBeInconsistent()` 为 false。

### 数组写入部分修改后失败

`TestHostProcedureArrayPartialWriteFailureRestoresValueAndMetadata`

- Adapter 在第一次数组 Write 中先替换存储值并发布新 Bounds，然后返回错误。
- 验证解释器仍会对失败的当前 stage 执行补偿写回。
- 验证原始数组值、Bounds 和元数据全部恢复，后续标量参数不会被写入。

## 设计边界

解释器只能调用 Adapter 的补偿 Write，不能自行回滚 Host 外部副作用。Adapter 的 Write 应尽可能提供逻辑原子性；若失败可能发生部分修改，Adapter 必须允许后续补偿写回恢复数据和元数据。若补偿本身失败，错误会通过 `HostArgumentWriteError.RollbackErrors` 暴露，且 `StorageMayBeInconsistent()` 返回 true。

## 提交

- 测试：`7c4046f`

## 验收状态

本轮尚未获得 Go 工具链可诊断结果。不能宣称格式检查、定向测试、全量测试或 vet 通过；CI 状态需结合本次提交对应的 Job steps/logs 进一步确认。

## 下一步

继续覆盖共享数组的别名参数：两个参数指向同一 Host storage identity，过程分别经不同参数修改数组并执行 ReDim 生命周期操作，确认只发生一次物理 Read/Write，且所有返回参数值反映同一最终数组快照。
