# 2026-12-05 开发增量：嵌套 HostError 元数据合并

## 问题

Host Adapter 可以层层包装错误，例如 Office 适配器包装传输层适配器。此前 `MapError` 只识别最外层 HostError，直接从其 Cause 中提取 RuntimeError；中间 HostError 提供的 Number、Source、HelpFile 等元数据会被跳过。

## 实现

- 改为先递归映射 HostError.Cause，再应用当前包装层显式提供的元数据。
- 合并规则：外层非零/非空字段覆盖内层；外层未提供的字段保留内层值。
- 每次复制 RuntimeError 时独立复制 CallStack，避免多层包装重新引入切片别名。
- 新增 `TestMapErrorNestedHostWrappersMergeMetadataOuterWins`，覆盖内外层字段合并、优先级和调用栈隔离。

## 提交

- 实现：`47795c82d98eaa4c572f39d9d7af13054c53515f`
- 回归测试：`cdcf882d4a6b5b0cfa256ed5616685b54b7d9ea7`

## 验收

本轮未执行本地 Go 测试。GitHub Actions Runner 尚未实际执行步骤，需后续确认 CI。
