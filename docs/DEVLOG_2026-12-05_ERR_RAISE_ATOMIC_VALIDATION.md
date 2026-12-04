# 2026-12-05 开发增量：Err.Raise 参数校验失败的状态原子性

## 本轮实现

在 `internal/interpreter/err_object_test.go` 新增 `TestErrRaiseValidationFailureDoesNotMutateExistingState`，以完整状态快照验证错误引发失败时不得部分更新 Err 对象。

覆盖三类失败：

- 错误号为 0：拒绝无效 Err.Raise。
- 错误号超出 VBA Long 范围：返回 Overflow。
- HelpContext 超出 VBA Long 范围：返回 Overflow。

每个场景均预置 Number、Description、Source、HelpFile、HelpContext、LastDllError，以及 Error() 使用的最近一次引发错误记录；调用失败后要求整个 `errState` 与调用前逐字段一致。

## 设计意义

`Err.Raise` 是一个会更新多个公开属性和历史错误记录的状态转换。参数校验必须先于状态提交；否则非法 HelpContext 等后置参数可能造成 Err 对象只更新一部分字段，导致 VBA 代码观察到互相矛盾的错误信息。

当前实现先完成转换与 Long 范围校验，再一次性写入状态。本测试将该原子性约束固定为回归契约。

## 提交与验收

- 测试提交：`b2b29879f7dca8873023502f6824af5adbf5d483`。
- 本轮未运行本地 Go 测试；GitHub Actions Runner 仍有未分配/无 steps 的历史阻塞。测试代码已提交，但编译、定向测试、全量测试、race 和 vet 尚未验收。
