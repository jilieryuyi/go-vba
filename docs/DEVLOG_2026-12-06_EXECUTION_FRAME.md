# GoVBA 开发记录：引入 Execute 执行帧

日期：2026-12-06

## 本轮实现

将 `Execute` 中的控制流局部状态集中到 `executionFrame`：

- 当前语句流（statements）
- 当前语句流的标签命名空间（labels）
- 程序计数器（pc）
- 当前执行流的 GoSub Return 栈

新增 `newExecutionFrame` 和 `indexLabels`。每次 Execute 创建独立执行帧；语句切片与继承的 GoSub 帧切片均复制，避免调用方或嵌套执行修改其容器后影响当前帧。

`Execute` 的跳转、GoSub/Return、Resume 插入 continuation 和错误处理现在通过该帧访问执行游标与返回栈。

## 回归测试

新增测试覆盖：

- 执行帧不与调用方共享语句切片和 GoSub 栈切片。
- 标签查找不区分大小写。
- 重复标签仍然报错。

## 尚未完成

这只是执行帧模型的第一步。错误处理状态（Resume index、continuation、With 栈）仍然暂存在 EvaluationContext；循环恢复仍有兼容交接字段 `pendingGoSubFrames`。后续需要将 Resume 状态绑定到明确的执行帧，并移除共享暂存字段。

## 验证状态

GitHub Actions 近期仍然在 Job 初始化后失败，Jobs API 未返回 steps 信息。本轮新增测试尚未获得 CI 运行结果；不得视为已通过。待 runner 恢复后执行：

- `gofmt -w internal/interpreter/execution_frame.go internal/interpreter/execution_frame_test.go`
- `go test ./internal/interpreter -run 'TestExecutionFrame|TestRecursiveProcedureActivations|TestPendingGoSubFrames' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
