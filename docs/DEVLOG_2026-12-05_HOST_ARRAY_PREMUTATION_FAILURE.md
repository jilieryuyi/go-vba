# 2026-12-05 开发增量：Host ByRef 数组提交前失败恢复

## 本次实现

新增 `TestStandardModuleHostByRefArrayPreMutationWriteFailureRestoresFailingStage`，使用现有 Host Array reference 测试替身注入“写入调用立即失败、尚未修改底层存储”的错误。

测试验证：

- 过程执行期间在解释器暂存区修改数组元素。
- Host 第一次 Write 在修改存储前返回错误。
- 解释器仍对失败的当前 stage 发起恢复写入，而不只恢复此前已成功提交的 stage。
- 恢复成功时，`HostArgumentWriteError.StorageMayBeInconsistent()` 为 false。
- Host 数组原始元素、边界保持不变，且只读取一次。

## 代码审查结论

`InvokePublicProcedureWithHostArguments` 的提交循环在任一 Write 失败后，从失败 stage 本身开始按逆序恢复（包含此前已提交的 stage）。此前测试主要覆盖“写入发生部分修改后再报错”的情形；本轮补上“写入在修改前报错”的边界。

这仍然是尽力恢复协议，不是对任意 Host 系统副作用的原子事务保证。若 Host Write 的外部副作用不可逆，即使后续恢复写成功，也无法保证撤销这些副作用。

## 提交

- `470cf327`：增加 Host ByRef 数组写入前失败恢复测试。

## 验收

尚未取得 Go 测试执行结果。建议运行：

- `go test ./internal/interpreter -run 'TestStandardModuleHostByRefArrayPreMutationWriteFailureRestoresFailingStage$' -count=1`
- `go test ./internal/interpreter -run 'HostByRef.*Rollback|HostByRefArray.*Rollback|HostByRef.*WriteFailure' -count=1`
- `go test ./...`

## 下一步

进一步检查 Host ByRef 数组引用的 alias wrapper 约束、metadata 与 Read 快照之间的竞态边界，以及 Host Adapter 合同文档；必要时明确要求 Adapter 在单次调用期间提供稳定的存储快照与可恢复 Write。
