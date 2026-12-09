# Reference Lease 与 Host ByRef 恢复的交界

## 场景

Class 实例可能同时持有两类尚未完成的生命周期工作：最后一个对象引用正在释放，以及 Host ByRef 补偿仍在执行。最后一个 Reference Lease 不得越过 ByRef recovery barrier，也不能在清理被拒绝后永久标记为 closed。

## 本次测试

新增 `TestFinalReferenceLeaseRemainsRetryableWhileByRefRecoveryIsActive`：

1. 创建一个拥有字段环境的 Class 实例，并保留最后一个对象引用。
2. 启动指定 ByRef 补偿任务，让 Host `Write` 回调停留在屏障上。
3. 在恢复回调仍运行时关闭最后一个 Reference Lease。
4. 验证 Close 返回 `ErrClassInstanceByRefRecoveryInProgress`，引用计数只递减一次，Lease 保持可重试状态，实例字段未被清理。
5. 放行 Host 回调，确认恢复成功后再次关闭同一个 Lease。
6. 验证 Lease 最终关闭、实例完成销毁，重复 Close 不会重新执行清理。

## 验证边界

这是新增的集成回归测试，尚未在本会话中执行。必须由可用的 Go 1.23 CI Runner 或本地环境运行 `go test ./...` 和 `go test -race ./...` 后才能确认结果。
