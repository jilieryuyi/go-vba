# GoVBA 开发记录：递归 ByRef 修改与错误传播

日期：2026-12-06

## 本轮实现

新增 `TestRecursiveByRefMutationsSurviveForwardedErrorAndCallerResumeNext`。

测试使用三层递归 Sub，所有层都通过 ByRef 共享同一个 Long 变量。每层先完成一次自增，最深层随后通过 Err.Raise 抛出错误，且不安装本地错误处理器。错误逐层返回到最外层调用者，由调用者的 `On Error Resume Next` 接管。

## 验收断言

- 三层调用均完成 ByRef 修改，最终值为 3；
- 最深层错误不回滚任何已经完成的 ByRef 写入；
- 调用者在失败调用之后继续执行，并读取到值 3；
- Err.Number、Err.Source、Err.Description 保留最深层错误元数据；
- 调用栈、过程帧、执行深度及 Resume handler 状态全部恢复。

该场景验证的是递归 ByRef alias 的贯穿性，以及错误传播与参数写回之间的边界；不是简单的递归局部变量测试。

## 验证状态

测试和开发记录已提交 GitHub。尚未获得本地 Go 测试或实际 Runner 执行结果，需以 Actions 后续真实运行结果为准。
