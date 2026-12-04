# 2026-12-05 开发增量：自定义 HostError 编号的描述隔离

## 变更

补充验证外层 HostError 使用自定义、非标准 VBA 错误编号时的描述隔离行为。外层明确覆盖 Number 但未提供 Description，不能沿用内层 RuntimeError 的旧描述；同时 Source 应采用外层值，CallStack 应继续保留。

新增测试：`TestMapErrorUnknownHostNumberDoesNotKeepNestedDescription`。

该测试与上一轮标准编号覆盖测试共同约束 Number/Description 一致性：
- 标准编号：使用错误目录中的规范描述。
- 自定义编号：不伪装成内层错误的描述。
- 调用栈：保持内层上下文。

## 提交

- 测试：`a8c70d6fea8f2a4e5c219594e28aa152136e874e`

## 验收

本轮未执行本地 Go 测试。GitHub Actions Runner 仍未分配，测试结果待验证。
