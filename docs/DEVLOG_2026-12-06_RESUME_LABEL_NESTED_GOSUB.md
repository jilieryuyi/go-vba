# GoVBA 开发记录：命名 Resume 恢复嵌套 GoSub 返回栈

日期：2026-12-06

## 本轮实现

新增解释器回归测试 `TestResumeLabelRestoresNestedGoSubReturnFrames`。

测试构造两层嵌套 GoSub：内层标签抛出运行时错误，过程级错误处理程序执行 `Resume Recovery` 跳转到命名恢复标签；恢复标签执行一次 `Return` 后应返回内层 GoSub 的调用后续，再由外层 `Return` 返回原调用点。

断言覆盖：

- 错误处理程序和恢复标签均只执行一次；
- 两层 GoSub 返回地址均被保留并按后进先出顺序消费；
- 原始失败语句之后的内层语句不会被错误执行；
- 外层 GoSub 尾部、原调用点后续语句和过程结束路径均正确执行；
- 过程调用栈、执行深度、handler 状态及 Resume/GoSub 暂存状态均完整清理。

## 设计依据

`Resume <label>` 与 `Resume` / `Resume Next` 的恢复位置不同，但都必须保持原故障点对应的过程控制流上下文。GoSub 的 Return 地址属于执行帧，不能因命名 Resume 跳转而丢失，也不能在恢复后重复消费。

本测试针对现有 `executeWithGoSubFrames` 在命名 Resume 分支中恢复 `resumeState.goSubFrames` 的行为，锁定两层嵌套的端到端语义。

## 验证状态

本轮通过 GitHub 文件接口提交测试源文件；当前环境未执行本地 `go test`。GitHub Actions 最近运行仍出现无步骤详情的失败结果，因此本测试尚不能标记为通过。必须等待有实际步骤结果的 CI 运行后再确认。
