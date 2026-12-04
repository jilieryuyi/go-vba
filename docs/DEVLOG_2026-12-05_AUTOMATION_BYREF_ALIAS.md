# 2026-12-05 开发增量：Automation ByRef 别名回滚错误链

- 新增 `TestAutomationEventByRefAliasedRollbackPreservesBothErrors`。
- 场景：两个 Automation 事件参数共享同一个 ByRef 引用；第一个参数写入成功，第二个参数写入失败，随后回滚共享引用时再次失败。
- 断言：返回错误通过 `errors.Is` 同时暴露写入错误与回滚错误；Write 被调用三次；回滚失败时共享引用保留最后一次成功提交的值 11，而不是错误地声称恢复到初始值。
- 该测试补足此前两类覆盖之间的交叉边界：别名参数的回滚，以及非别名参数的双错误链保留。
- 代码提交：`beb1993a16667ec92ffde59ff10669628eb22aa3`。
- CI：提交后 workflow runs 为空、combined status 为空；尚无 Runner 执行证据。本轮未本地执行 Go 工具链，因此不宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。
- 下一步：先在可诊断 Go 1.23 Runner 上完成验证，再推进 Host ByRef alias 数组元数据冲突预检及 identity 采样次数约束。
