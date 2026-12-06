# GoVBA 开发记录：Property Get ByRef 错误进入调用方 Resume Next

日期：2026-12-06

## 本轮实现

新增 `TestIndexedPropertyGetByRefAccessorErrorFlowsThroughResumeNext`，覆盖类模块索引属性读取器在调用方启用 `On Error Resume Next` 时的错误传播路径。

测试中的 Property Get 先通过 ByRef 索引参数将调用方变量递增，再执行未解析标识符触发运行时错误。调用方在错误处理后读取 `Err.Number` 并继续执行。

## 语义断言

- Property Get 内部运行时错误交由调用方当前启用的 Resume Next 处理；
- 属性读取语句被跳过，目标变量保持调用前的值；
- accessor 在错误发生前已经完成的 ByRef 写入保留，不进行事务式回滚；
- 调用方能读取非零 Err.Number；
- Resume Next 后继续执行后续语句；
- handler、procedure call stack 与 execute depth 均恢复到干净状态。

## 与既有覆盖的区别

既有 `TestIndexedPropertyGetByRefWritebackSurvivesAccessorError` 直接调用 Evaluate，验证错误返回及 ByRef 写入保留。本测试将同一语义放入真实 VBA 调用过程，并验证错误由调用方的 On Error Resume Next 接管，而不是泄漏为宿主 Go error。

## 验证状态

测试和文档已提交 GitHub。当前环境没有可用的本地 Go 测试执行结果；必须等待 GitHub Actions 获得实际 Runner 与步骤日志，不能将本测试标记为通过。
