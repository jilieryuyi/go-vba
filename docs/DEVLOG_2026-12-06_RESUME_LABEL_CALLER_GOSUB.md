# GoVBA 开发记录：跨过程错误传播后的命名 Resume 与调用方 GoSub

日期：2026-12-06

## 本轮实现

新增解释器回归测试 `TestCallerNamedResumePreservesGoSubFrameAcrossCalleeError`。

测试将错误发生点从单一过程内部推进到跨过程调用边界：

1. 调用方过程进入 GoSub 子程序段，形成尚未消费的 GoSub Return 地址。
2. GoSub 子程序段调用另一个 VBA Sub。
3. 被调用过程执行 `Err.Raise`，自身没有错误处理程序，错误向调用方传播。
4. 调用方错误处理程序执行 `Resume Recovery`，跳转到恢复标签。
5. 恢复标签执行 `Return`，消费调用方原有的 GoSub 返回地址，随后调用方继续执行。

## 断言覆盖

- 调用方错误处理程序和恢复标签各执行一次；
- 被调用过程的错误正确传播到调用方；
- 调用方的 GoSub 返回地址不会被被调用过程的执行帧覆盖或丢弃；
- 恢复标签中的 Return 恰好消费一次 GoSub 返回帧；
- 故障点之后的 GoSub 语句不被错误执行；
- 调用方 GoSub 之后的语句和过程完成路径正常执行；
- Resume 清理 Err 公共属性；
- procedure / execute 深度、错误处理状态及 Resume 暂存状态完整清理。

## 与既有测试的区别

既有 `TestResumeLabelRestoresNestedGoSubReturnFrames` 覆盖同一过程内两层 GoSub 的命名恢复。本测试补充调用方 GoSub 跨越被调用过程错误传播边界的场景，重点锁定 procedure frame 切换时调用方控制流状态的归属。

## 验证状态

测试源文件通过 GitHub 文件接口提交；当前环境没有执行本地 `go test`。必须等待 GitHub Actions 提供可用步骤日志或成功结果，才能确认编译和运行状态。
