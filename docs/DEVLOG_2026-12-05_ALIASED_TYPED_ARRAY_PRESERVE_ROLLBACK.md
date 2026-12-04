# 2026-12-05 开发增量：共享 ByRef identity 的 UDT / Enum Preserve 回滚

- 新增 `TestStandardModuleHostByRefUDTAliasesReDimPreservePartialWriteFailureRestoresSharedStorage`：两个不同 Host wrapper 声明同一 ByRef storage identity，过程先通过第一个别名扩展 Preserve，再通过第二个别名继续 Preserve；Host 第一次提交在修改存储后返回错误。
- 新增 `TestStandardModuleHostByRefEnumAliasesReDimPreservePartialWriteFailureRestoresSharedStorage`，对模块级 Enum 数组执行同样的跨参数别名 Preserve 与部分写回故障注入。
- 两项测试共同验证：同一 Host 位置只读取一次；提交失败后只补偿写回一次；两个 wrapper 的 identity 各采样一次；最终恢复原始 Bounds、元素内容、类型声明 identity，以及 Host ElementDefault / ElementTypeIdentity / Bounds 元数据。
- 代码提交：`6fed3158b618b0de71419ca2dc785ee8586c1417`。
- 验收：本轮尚未获得本地 Go 测试结果；CI 尚待确认。不能宣称新增测试通过。
- 下一步：检查 Host 数组 wrapper 的 identity 与 metadata contract 是否需要统一抽象，并诊断 GitHub Actions Job 无 steps/logs 的失败问题。

## CI 观测补充

- UDT / Enum 别名回滚代码提交 `6fed315` 对应 GitHub Actions Run #5567（ID `47396781058`），结论为 failure。
- Job `Test (Go 1.23)` 已完成，但 GitHub 返回 `steps: []`、`logs_url: null`；独立获取步骤仍为空，下载日志返回 BlobNotFound，Run artifacts 也为空。
- 这意味着当前拿不到编译器或测试断言的失败信息，不能据此归因于本轮代码，也不能认定代码通过。后续需从仓库 Actions 配置/权限/运行器层继续排查。
