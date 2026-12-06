# Indexed Property ByRef 快照在调用方帧异常展开时释放

日期：2026-12-07

## 覆盖场景

新增 `internal/interpreter/indexed_property_byref_frame_cleanup_test.go` 中的 `TestIndexedPropertyByRefSnapshotReleasedWhenCallerFrameUnwinds`。

测试构造带对象型索引参数的 VBA indexed Property Get/Let，并在调用方过程 `Run` 中把 `box.Item(indexObject)` 作为 ByRef 实参传给另一个对象的过程。被调过程先修改属性，再调用会触发 Go panic 的 Host builtin。

断言包括：
- indexed Property Get 的对象型索引确实产生独立快照；
- panic 原样传播，调用方变量环境及过程栈恢复；
- 调用方过程帧异常退出时，索引快照及其他临时引用被释放；
- 根环境中 `indexObject` 的源引用仍然存活；
- `EvaluationContext.Close` 后所有引用均释放。

这是解释器对象引用所有权与 panic unwind 的集成回归测试，不是对 Microsoft VBA 规范行为的断言。

## 提交

- 初始测试：`b663227a6db0514053fa0065ae181e6ad66b82b8`
- AST 声明类型修正：`9999e9302826c5b74cdfcfb45b76241793fb38fd`

## 验证状态

本环境无法直接运行仓库 Go 测试。此前 GitHub Actions job 多次在 runner 分配前失败；本测试尚未获得真实执行结果。不得将其描述为已通过。

## 后续

真实 Runner 可用后执行该测试，并与 `procedure_frame_panic_cleanup_retry_test.go`、`property_get_recursive_byref_error_unwind_test.go`、`environment_close_partial_failure_test.go` 一起验证。如果测试发现清理遗漏，再针对具体失败修改运行时。
