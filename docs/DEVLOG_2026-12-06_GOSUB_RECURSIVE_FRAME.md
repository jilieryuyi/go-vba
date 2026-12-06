# GoVBA 开发记录：递归过程中的 GoSub 返回帧隔离

日期：2026-12-06

## 本轮目标

在已有的 GoSub 返回帧跨嵌套块、循环与错误恢复的测试之后，补上递归过程激活（procedure activation）隔离这一维度。每次过程调用都必须拥有独立的 GoSub 返回地址；被递归调用的过程不能消费调用方仍然挂起的 Return continuation。

## 交付

- 新增 `internal/interpreter/gosub_recursive_frame_test.go`。
- 测试在 GoSub 目标内部递归调用同一过程，使多个过程激活同时持有未完成的 GoSub 返回帧。
- 断言每层过程都回到自己的 GoSub 调用点，最终完成标记正确，递归深度恢复为零，Worker 执行次数为三。

## 验证状态

- 本轮未获得可用的本地 Go 执行环境，因此没有声称测试通过。
- GitHub Actions 最近一次主分支运行（run `47614502218`，提交 `88c9dfd2`）的两个 Job 均为 Failure；Jobs API 未返回 steps 或日志 URL，失败原因无法确定。
- 新增测试提交后必须再次核对对应 CI；在 CI 日志不可用前，测试状态标记为待验证。

## 后续工作

1. 将 `pendingGoSubFrames` 从 EvaluationContext 的环境级暂存状态迁移为显式 continuation 参数，避免非目标的嵌套 Execute 意外消费。
2. 补齐 GoSub + Do/Do While + Resume Next/Resume Label 组合场景。
3. 在可用 runner 上执行 gofmt、`go test ./...`、`go vet ./...`；对 Windows Automation 测试单独报告宿主条件。
4. 只有递归、循环、错误恢复和过程边界用例均有可复现结果后，才更新对应兼容性任务为完成。
