# GoVBA 开发记录：递归错误展开中的重复 ByRef 别名

日期：2026-12-06

## 本轮实现

新增 `TestRecursiveDuplicateByRefAliasesRemainSharedAcrossErrorUnwind`。

调用者把同一个变量同时传给递归过程的两个 ByRef 参数。每层递归分别通过两个形参执行不同增量，并在最深层抛出未处理错误，由调用者的 `On Error Resume Next` 接管。

## 验收断言

- 同一调用中的两个 ByRef 形参始终指向同一存储位置；
- 通过 left 写入后，经 right 读取能观察到同一值；
- 三层递归的两次增量全部保留，最终值为 33；
- 最深层错误的 Number、Source、Description 保留至调用者；
- 错误展开后调用者继续执行，过程帧及 Resume 状态恢复。

本测试把重复 ByRef alias 与递归过程帧、未处理错误向外传播组合起来，覆盖别名生命周期跨越多个 activation 的场景。

## 验证状态

代码与记录已提交 GitHub。尚未获得 Go 测试执行结果；CI Runner 资源异常仍需单独确认。
