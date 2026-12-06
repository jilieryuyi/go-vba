# GoVBA 开发记录：递归过程错误处理帧隔离

日期：2026-12-06

## 本轮实现

新增 `TestRecursiveProcedureActivationsKeepErrorHandlersIsolated`，用三层递归过程验证每次过程激活都拥有独立的错误处理状态。

每一层递归都执行以下步骤：

1. 安装本层的 `On Error GoTo Failed`；
2. 除最深层外，递归调用下一层；
3. 子过程返回后，本层独立执行 `Err.Raise`；
4. 本层 handler 记录错误编号并执行 `Resume Next`；
5. 本层正常退出，返回上一层。

## 验收断言

- 三层递归的三个错误分别由对应激活帧自己的 handler 处理；
- 子过程退出后，父过程原有 handler 仍然有效；
- 每层 handler 恰好执行一次；
- 最外层错误编号为 723，证明递归返回后仍执行了最外层自己的错误路径；
- 最终 procedure call stack、execute depth 和根变量环境恢复。

该测试与已有递归 GoSub 返回帧隔离测试互补：前者验证递归控制流返回地址，当前测试验证递归过程错误处理策略不会串帧。

## 验证状态

测试已提交，但尚未在本环境执行 Go 测试。GitHub Actions 最近仍在 Runner 分配前失败，需以实际执行步骤或绿色结果作为通过依据。
