# 多个 Class_Terminate 失败的错误聚合与重试

## 背景

Context.Close 会按逆构造顺序处理 Class 实例。单个 `Class_Terminate` panic 已有恢复与重试覆盖，但多个独立析构失败同时存在时，还需要确认错误聚合不会覆盖早先错误，也不能因其中一个失败而跳过同一快照中的其他实例。

## 本次回归

新增 `TestEvaluationContextCloseAggregatesMultipleClassTerminatePanicsBeforeStaticTeardown`：

1. 创建两个会分别 panic 的 Class，以及一个正常析构的 Class。
2. 第一次 `EvaluationContext.Close()` 必须继续处理整个实例快照。
3. 返回错误必须同时满足 `errors.Is(err, causeA)` 与 `errors.Is(err, causeB)`。
4. 正常 Class 应完成释放；两个失败 Class 保留在注册表中。
5. Module Static 环境和模块父环境在 Class 失败未解决前不得关闭。
6. 第二次 Close 应完成两个实例的剩余释放，且三个 `Class_Terminate` 均不得重放。

## 预期不变量

- 独立析构错误采用可检查的聚合，而不是后一个错误覆盖前一个。
- 单个实例的析构失败不跳过同一批次中的其他实例。
- Class 清理未完成时，依赖的 Module Static 与父环境保持有效。
- 重试只继续未完成的资源释放，不重复执行已进入过的终止过程。

## 验证状态

测试已提交，尚未执行。当前 Actions 任务仍受 Runner 分配失败影响，因此不报告测试通过。
