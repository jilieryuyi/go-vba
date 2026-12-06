# GoVBA 开发记录：递归过程中的 GoSub 与 Resume 重试

日期：2026-12-06

## 本轮实现

新增 `TestRecursiveResumeRetryInsideGoSubRestoresEachActivation`，把三种容易相互干扰的控制流组合在同一条递归执行链中：

- 多层递归过程调用；
- 每层过程中的 GoSub/Return；
- GoSub 目标语句发生错误后，过程级 handler 使用 Resume 重试。

三层过程都以 ByVal divisor=0 进入。最深层 GoSub 中的除法首先失败，handler 第一次执行裸 Resume，重试同一条语句并再次失败；第二次进入 handler 后修正本层 divisor，再次 Resume。最深层返回后，两个父层分别继续自己的 GoSub，并各自处理本层错误。

## 验收断言

- 最深层第一次 Resume 确实重试原始故障语句；
- 最深层 handler 能二次进入并修复本层参数副本；
- 递归返回后，父层各自的 handler 仍可处理自己的错误；
- 三层 GoSub Return 地址分别只消费一次；
- 三个 Worker 尾部、三个 GoSub 后续段及三个过程完成段均恰好执行一次；
- 最终 quotient 为 5，handler 总执行次数为 4；
- Resume 状态、过程调用栈和执行深度均恢复。

该测试把之前分开的递归 handler 隔离、GoSub 返回帧隔离和单层 Resume 重试覆盖合并为一个交互场景。

## 验证状态

测试与记录已提交 GitHub。本环境未运行本地 Go 测试；必须等待 Actions 实际分配 Runner 并产生步骤日志后，才能确认测试结果。
