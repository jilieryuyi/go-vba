# 2026-12-05 开发增量：HostError 编号覆盖时同步描述

## 问题

当 HostError 包装已有 RuntimeError，并只提供新的 VBA Number、未提供 Description 时，旧实现会保留内层 RuntimeError 的描述。例如内层为 13 / Type mismatch，外层改写为 91，却仍显示 Type mismatch，造成 VBA Err.Number 与 Err.Description 不一致。

## 实现

- 外层 HostError 显式提供 Number、但未提供 Description 时，优先使用新编号对应的标准 VBA 描述。
- 如果编号不在标准错误目录中，则清除与旧编号绑定的描述，避免返回错误描述。
- 显式提供 Description 时仍由 HostError 完全控制。
- 新增 `TestMapErrorHostNumberOverrideRefreshesCanonicalDescription`，同时验证原始 RuntimeError 不被修改。

## 提交

- 实现：`88e89e3e9ede2878f8987694cc694b54a5731872`
- 实现整理：`c0bcd0201b35d77174f8370c1741a86a1e4824a3`
- 回归测试：`0550ee6cdc004ce2d375465b842b6b0d554ae852`

## 验收

未执行本地 Go 测试。CI Runner 尚未实际执行步骤，测试结果待验证。
