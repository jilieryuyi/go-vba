# Class 实例并发销毁

## 场景

多个宿主 goroutine 可能在对象引用交接、清理或错误恢复期间同时释放同一个 Class 实例。释放过程必须避免重复执行实例级 Static 资源的 Close，也不能因并发调用而丢失最终清理结果。

## 本次测试

新增 `TestConcurrentClassInstanceDisposeCallsReleaseStaticResourcesOnce`：

1. 创建带有模块 Static 子环境和可计数 Host 资源的 Class 实例。
2. 通过屏障同时启动 32 个 goroutine，对同一个 Class 实例直接调用 `dispose`，验证实例自身的并发销毁保护。
3. 仅接受正常完成或明确的 `ErrClassInstanceDisposalInProgress`；其他错误均作为测试失败。
4. 验证 Static Host 资源只关闭一次，实例最终进入 disposed 状态，字段与 Static 环境均已清理。
5. 最后关闭 EvaluationContext，检查清理过程没有遗留错误。

## 覆盖边界

该测试验证并发调用下的单次资源释放和最终状态，不替代 `go test -race`，也不代表所有 Host 回调重入、引用环和跨 Context 竞争均已覆盖。

## 验证状态

测试代码已提交；当前会话无法在 GitHub 远端执行 Go 测试。必须以仓库 Actions 或本地 `go test ./...` 与 `go test -race ./...` 的实际结果确认，不将提交视为测试通过。


## Concurrency contract correction

The test invokes the class instance disposal guard directly from goroutines. It deliberately does not call EvaluationContext.ReleaseObject concurrently: EvaluationContext lifecycle APIs require serialized access, and the test must not imply otherwise.


## 后续修正

- Test fixture cleanup: removed an unused object-reference value and corrected the failure message to describe instance disposal.
- Test commit: 159a7edce2fdd5b6ecf8f2f3417d4f2f22ba6fd6.
