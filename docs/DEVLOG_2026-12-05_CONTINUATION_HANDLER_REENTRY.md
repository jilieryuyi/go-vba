# 2026-12-05 开发增量：恢复 continuation 中再次出错时重新进入 Handler

## 问题

上一轮通过合成 `ast.BlockStatement` 重放嵌套代码块剩余语句，但该节点原先直接循环调用 `ExecuteStatement`。如果重放序列中的下一条语句再次失败，BlockStatement 会直接返回错误，丢弃同一重放序列中尚未执行的尾部语句。

## 实现

- 将 `BlockStatement` 执行改为调用统一的 `EvaluationContext.Execute`。
- 这样恢复块也会获得正常的语句列表执行帧；发生新错误时，统一执行循环可以捕获故障位置之后的剩余语句，并将其作为新的 `resumeContinuationError` 向过程级 handler 传播。
- 过程级 handler 因而可以再次被激活；后续 `Resume Next` 会跳过第二个故障并继续执行保留的剩余语句。

## 回归测试

新增 `TestOnErrorResumeNextReentersHandlerForFailureInSavedContinuation`：
- 第一次错误发生在两层嵌套 If 的内部。
- 第一次 Resume Next 恢复后，保存的 continuation 中再触发第二次错误。
- 验证 handler 被激活两次，第二次 Resume Next 后 inner/outer 后续语句仍执行，最终 handler 退出。

## 提交

- BlockStatement continuation execution: `79cf64480c8df68f399945c815db0b51386f3e26`
- Re-entry regression test: `73067eabe3561dc80ff7b1d1c99b6991da029579`
- Error mapping docs: `425c00f80c1caea20ac359cd6763214fefb2b793`
- Local gofmt/compile/test/race/vet and CI execution remain unverified in this environment.

---
