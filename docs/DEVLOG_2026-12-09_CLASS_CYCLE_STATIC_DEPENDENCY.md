# Class 循环释放与 Module Static 依赖

## 问题

Class 实例可以通过对象字段互相持有，形成引用环。Context 关闭时必须先完成 Class 析构，再释放模块 Static 环境和模块变量。若循环中的某个 Host 资源释放失败，后续环境清理不能越过仍存活的 Class 依赖。

## 本次测试

新增 `TestEvaluationContextCloseBlocksModuleStaticUntilClassCycleRetrySucceeds`：

1. 创建两个互相持有的 Class 实例 A、B。
2. 在 A 中放置一个首次 Release 失败、第二次成功的 Host 资源。
3. 在模块变量环境下创建 Module Static 环境，并放置独立资源。
4. 第一次 `EvaluationContext.Close()` 必须报告 `ErrClassInstanceCleanupPending`，保留 A 的未完成释放、Module Static 环境和模块父环境；Module Static 资源不能提前释放。
5. 第二次 Close 重试 Class 资源成功后，才允许清理 Module Static 和模块父环境。
6. A、B 的 `Class_Terminate` 在两轮 Close 中都只能执行一次。

## 预期不变量

- Class 释放失败会阻断其依赖环境的关闭。
- 循环引用拆解与 Context 级资源清理遵循同一依赖顺序。
- 成功完成的析构回调在重试时不重复执行。
- Module Static 资源只在 Class 清理阶段完全通过后释放。

## 验证状态

回归测试已提交，尚未执行。最近 GitHub Actions 任务在 Runner 分配前失败，尚无可用的测试运行结果。
