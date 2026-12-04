# 2026-12-05 开发增量：Host Array 完整声明元数据回滚

## 本轮目标

扩展上一轮的跨 wrapper 成功补偿测试，不再只验证 Bounds，而是覆盖 `ArrayArgumentMetadata` 的全部声明字段。

## 测试夹具调整

在 `hostArrayLifecycleTestReference` 中增加可按 Write 序号替换 metadata 的测试钩子 `metadataAfterWrite`。它只用于模拟 Host Adapter 在存储变更时同步更新声明元数据的行为，不改变生产运行时代码。

## 测试覆盖

扩展 `TestHostProcedureDistinctArrayAliasWrappersPartialWriteAndRollbackSuccess`：

- 调用前 metadata 包含 Long ElementDefault、Bounds 和 ElementTypeIdentity。
- 第一次 Host Write 修改数组并替换全部 metadata 字段（ElementDefault、Fixed、Bounds、ElementTypeIdentity、ObjectTypeName、ObjectTypeIdentity），随后在部分修改后报错。
- 补偿 Write 成功，并由 Adapter 将完整原始 metadata 与数组值一并恢复。
- 最终逐字段比较完整 `ArrayArgumentMetadata`，同时验证原始 Bounds 和数组元素。

这明确了一个重要边界：解释器通过原始 Variant 快照发起补偿；Host Adapter 必须在成功写回时同步维护其声明元数据。解释器不能凭 Variant 本身重建所有 Host 专属声明身份。

## 提交

- 测试夹具：`f094412`
- 完整 metadata 回滚断言：`ad0d3cf`

## 验收状态

尚未取得可诊断的 GitHub Actions 日志，也未运行本地 Go 测试。本轮不宣称 gofmt、定向测试、全量测试或 vet 通过。

## 下一步

继续检查动态数组重新分配成功后的 metadata 一致性，以及 adapter 在写回错误时的明确恢复责任；之后集中解决 CI runner 失败缺少日志的问题。
