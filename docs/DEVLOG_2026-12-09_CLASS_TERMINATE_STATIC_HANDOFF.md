# Class_Terminate 到 Module Static 清理的生命周期交接

## 背景

`EvaluationContext.Close()` 先执行 Class 实例释放，再清理模块级过程 Static 存储。`Class_Terminate` 可以执行用户代码，因此可能在 Static 清理阶段开始前注册新的模块 Static 环境。Static 环境自身的 Host `Close` 回调也可能继续注册新的 Static 环境。

## 本次回归覆盖

新增 `TestContextCloseDrainsStaticScopesRegisteredByClassTerminateAndRetainsReentrantWork`，覆盖完整的两阶段交接：

1. `Class_Terminate` 注册初始 Module Static 环境。
2. Context 在同一次关闭流程中进入 Module Static 清理并释放初始环境。
3. 初始环境的 Host Release 回调注册另一个 Static 环境。
4. 第一次 `Context.Close()` 必须返回 `ErrModuleStaticCleanupPending`，保留新环境及模块父环境，且不能再次执行 `Class_Terminate`。
5. 第二次 `Context.Close()` 释放新环境一次，并完成模块与 Context 关闭。

## 预期不变量

- 用户析构代码产生的新清理工作不能被旧快照遗漏。
- 清理未完成时不能提前关闭仍被 Static 子环境依赖的父环境。
- 重试只处理尚未完成的资源，不重放已经成功执行的 `Class_Terminate`。
- 每个 Host 资源只释放一次。

## 验证状态

测试已提交，但尚未执行。近期 GitHub Actions 任务在 Runner 分配前失败（Runner 名称为空、步骤数为零），因此不将其记为测试通过。
