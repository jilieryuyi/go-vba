# 2026-12-05 开发增量：Err.Raise 混合省略参数语义

## 本轮交付

新增 `TestErrRaiseMixedOmittedAndExplicitOptionalArguments`，覆盖 Err.Raise 五个位置参数中，部分可选参数使用 Missing、其余参数显式提供的组合：

- 省略 Source 和 HelpFile，同时覆盖显式 Description、HelpContext。
- 省略 Description 和 HelpContext，同时覆盖显式 Source、HelpFile。
- 显式 Empty 覆盖 Source，同时其余可选参数继承先前 Err 属性。

每个场景同时断言 Err 对象最终公开属性与抛出的 RuntimeError 元数据一致，避免仅检查其中一条路径。

## 提交与验收

- 测试提交：`b1695569e63c176e087f6ee628b14e232a8b026c`。
- 本轮未运行本地 Go 工具链；GitHub Actions Runner 无可用执行步骤的阻塞仍未解除。该提交尚无编译和测试通过证据。
