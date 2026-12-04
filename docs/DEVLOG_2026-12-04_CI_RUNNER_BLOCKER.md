# 2026-12-04 — Go 1.23 CI Runner 可观测性复核

## 检查范围

- 分支：`main`
- 检查的 HEAD：`f111638cb8724e7fbdba6ee681d2d4281510a9e7`
- 最近提交：`docs: record Variant function array argument coverage`
- 工作流：`.github/workflows/ci.yml`

## 结果

GitHub Actions Run `47335556973` 对应当前 HEAD，状态为 `completed / failure`。其唯一 Job `145049880168`（`Test (Go 1.23)`）返回：

- `runner_id = 0`
- `runner_name = ""`
- `steps = []`

这不是 Go 测试失败的证据：Job 没有获得 Runner，也没有启动 checkout、setup-go、gofmt、`go test ./...` 或 `go vet ./...`。因此不能把该 Run 计为源码验证，也不能据此判断最新数组参数覆盖存在代码错误。

## 当前验收边界

- 最新 Variant Function 数组返回值进入 ByVal/ByRef 参数调用链的回归已提交。
- 数组容器 ByVal 隔离、ByRef 共享，以及数组元素/对象引用身份的既有覆盖仍需在可执行 Runner 上重新验收。
- 本记录不将未执行的测试标记为通过。

## 后续动作

1. 优先恢复可观测的 Go 1.23 CI Runner，或在具备 Go 1.23 工具链的环境运行 `gofmt`、定向测试、`go test ./...`、`go vet ./...`。
2. 只有拿到真实测试输出后，才关闭相关数组语义任务；若出现失败，再按具体失败修复实现。
3. 验收后继续推进 Variant/UDT 数组跨 Project 身份边界，不以增加未执行的测试数量替代功能验收。

## 重跑结果（2026-12-04 12:37 UTC）

- 对 Run `47335556973` 执行了仅重跑失败 Job 的操作，GitHub API 返回成功。
- 新 Job `145051061077` 随后仍以 `completed / failure` 结束。
- 新 Job 仍为 `runner_id = 0`、`runner_name = ""`、`steps = []`；没有任何步骤启动。
- 同期最新 Run `47335805976`（对应本次文档提交 `d1b86f2`）也以相同形态失败。

**结论：** 重跑不能恢复 Runner 分配。当前证据进一步指向 GitHub Actions 执行环境/Runner 分配层，而非某个 Go 测试用例。CI 阻塞仍未解除；不得据此修改业务代码或声称测试失败。
