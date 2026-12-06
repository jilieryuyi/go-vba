# GoVBA 开发记录：GoSub continuation 交接作用域化

日期：2026-12-06

## 本轮实现

将 Resume Next 重放循环 continuation 时对 `pendingGoSubFrames` 的直接赋值/清空，替换为显式的作用域化交接：

- 新增 `withPendingGoSubFrames(frames, run)`。
- 进入重放前保存既有帧切片。
- 在回调期间安装当前恢复点的 GoSub 返回帧。
- 回调正常返回、返回错误或发生 panic 时，均通过 defer 恢复先前状态。
- 避免当前代码路径无条件置 nil，覆盖/清除外层执行上下文尚未消费的暂存帧。

新增单元测试覆盖嵌套作用域正常退出、错误退出和 panic 退出。

## 架构边界

这是一项风险较低的中间重构：它把隐式状态的生命周期限制在单一回调内，但尚未彻底移除 `EvaluationContext.pendingGoSubFrames`。下一阶段仍需把恢复 continuation 显式传入循环重放执行帧，最终删除环境级暂存字段。

## 验证

当前 GitHub Actions runner 在启动阶段即失败，Jobs API 没有 steps / runner 日志；本轮没有可用本地 Go 1.23 环境。新增测试尚未执行，不能标记通过。恢复 runner 后需要运行：

- `gofmt -w internal/interpreter/gosub_continuation_scope.go internal/interpreter/gosub_continuation_scope_test.go`
- `go test ./internal/interpreter -run 'TestPendingGoSubFrames' -count=1`
- `go test ./...`
- `go test -race ./...`
- `go vet ./...`
