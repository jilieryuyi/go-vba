# GoVBA 开发记录：递归调用中的 ByRef 与括号强制临时值隔离

日期：2026-12-06

## 本轮实现

新增 `TestRecursiveMixedByRefAndParenthesizedByRefTemporaryStayIsolatedOnError`。

测试过程声明两个 ByRef 形参。调用者使用 `MutateMixedRecursive value, (value), 3`：第一个实参保持调用者存储别名，第二个实参因括号而强制求值为临时值。递归调用继续把第一个形参按 ByRef 转发，把第二个形参再次以括号表达式传递。

最深层修改两个形参后抛出错误，由最外层调用者的 `On Error Resume Next` 接管。

## 验收断言

- 第一形参跨三层递归始终引用调用者同一个变量，最终值为 3；
- 第二形参在每层递归中取得独立临时副本，修改不写回调用者变量；
- 临时值沿递归链逐层复制并累加，最深层观察值为 30；
- 最深层错误元数据正确传播到调用者；
- 调用者在错误后继续执行；
- 过程帧及 Resume handler 状态完整恢复。

这项测试覆盖普通 ByRef alias 与括号强制临时值混合传递时的递归存储边界，补充了纯 ByRef 重复别名测试无法覆盖的隔离语义。

## 验证状态

测试及开发记录已提交 GitHub。尚未获得本地 Go 测试或实际 CI Runner 的执行结果。
