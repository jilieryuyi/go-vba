# 2026-12-05 开发增量：数组与 Variant ByRef 别名冲突预检

- 新增 `TestStandardModuleHostByRefArrayAndVariantAliasRejectsIncompatibleDeclarationsBeforeRead`。
- 测试将同一 Host 存储引用同时绑定到 `ByRef values() As Long` 与 `ByRef alias As Variant`，验证解释器在执行过程体之前按稳定 ByRef identity 检查声明兼容性。
- 预期行为是拒绝同一 Host 存储位置上的不兼容 ByRef 声明，且在拒绝前不读取、不写入 Host storage，避免数组和 Variant 两个不同声明视图对同一位置进行不一致写回。
- 代码提交：`f3c1db3d9555916ab6f0ce69d0cb45d995af72a6`。
- 验收：提交后尚未返回 push workflow run；本地未执行 Go 工具链。该测试尚未获得 CI 验证，不得宣称通过。
- CI 诊断：对先前 UDT 数组提交对应的失败 Job 发起 rerun，Job 仍返回 failure 且 `steps=null`、`logs_url=null`，无可用执行日志。当前无法据此判断 Go 源码失败还是 Actions Job 初始化失败。
- 下一步：取得可观测的 CI 日志或本地 Go 工具链结果后，确认本测试的预期错误路径；继续覆盖 Variant 与 UDT/Enum 数组别名及多参数事务回滚边界。
