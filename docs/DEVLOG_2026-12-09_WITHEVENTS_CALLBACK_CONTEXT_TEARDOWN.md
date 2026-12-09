# WithEvents 回调租约与 Context 依赖资源释放

## 问题边界

WithEvents 回调可能正在执行 Host 代码。即使 Context.Close 已经开始，运行时也不能提前销毁回调所属的 Class 字段、Module Static 或模块父环境。与此同时，Close 开始析构后必须拒绝新的回调进入，避免活动回调数量持续增长。

## 本次回归

新增 `TestEvaluationContextCloseRetainsModuleStaticUntilWithEventsCallbackDrains`，覆盖完整 EvaluationContext 生命周期：

1. 为 Class 实例建立一个活动中的 WithEvents callback lease。
2. 调用 Context.Close，要求回调入口失效，但活动租约仍然有效。
3. 第一次 Close 必须同时报告 `ErrClassInstanceCallbacksInProgress` 与 `ErrClassInstanceCleanupPending`。
4. Class 实例、Module Static Environment 和模块父环境必须保持存活，Context 不得标记为 closed。
5. 活动租约释放后再次 Close，必须完成 Class、Static、父环境的清理。
6. Close 开始后不得再接纳该 WithEvents generation 的新回调。

## 生命周期不变量

- 回调入口关闭与活动回调退出是两个不同阶段。
- 活动回调租约未归零前，不释放回调所属对象及其依赖环境。
- 被阻塞的 Close 可重试；重试不应重新开放旧事件 generation。

## 验证状态

测试已提交，尚未执行。CI Runner 分配失败仍然阻止有效的自动化测试结果，本日志不将其描述为通过。
