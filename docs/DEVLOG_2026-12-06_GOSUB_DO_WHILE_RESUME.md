# GoVBA 开发记录：Do While 与 GoSub 的错误恢复组合

日期：2026-12-06

## 本轮目标

扩展 GoSub 返回帧的回归矩阵，覆盖此前已有 For、For Each、Do While 普通执行测试尚未充分覆盖的组合：Do While 循环体内执行 GoSub，GoSub 目标发生可捕获错误，过程级 On Error Resume Next 恢复后继续执行，并最终 Return 到原循环迭代。

## 交付

新增 `internal/interpreter/gosub_do_while_resume_test.go`：

- 三次 Do While 迭代均进入 GoSub 目标。
- 每次目标中触发独立的可捕获错误。
- Resume Next 后继续执行目标尾部。
- Return 必须回到当前迭代 GoSub 之后，而不是丢失返回帧、重启迭代或跳过迭代。
- 断言循环计数、处理器次数、Worker 次数、累计值和循环结束标记。

同时将递归过程 GoSub 隔离测试整理到同一回归批次，覆盖多层递归激活中各自挂起的 GoSub continuation。

## 验证状态

本轮没有可用的本地 Go 1.23 执行环境。GitHub Actions 最近运行在创建后约三秒即结束，Jobs API 的 steps 为空，runner_id 为 0，日志与诊断 artifacts 均不存在。这是 runner 分配/启动阶段没有可观察执行记录；它不能证明代码测试失败，也不能证明测试通过。

## 后续

1. 恢复可执行的 GitHub-hosted runner 或提供本地 Go 1.23 验证环境。
2. 执行 gofmt、聚焦 GoSub 测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...`。
3. 若测试执行后发现真实语义缺陷，再重构 GoSub continuation 的显式所有权；不以扩大 EvaluationContext 全局暂存状态作为替代。
