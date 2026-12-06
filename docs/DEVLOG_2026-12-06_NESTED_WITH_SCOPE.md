# GoVBA 开发记录：嵌套 With 作用域完整恢复

日期：2026-12-06

## 本轮实现

将完整 With 栈快照恢复从 Resume 专用逻辑抽取为通用的 `withWithContext` 作用域，并用于两类嵌套执行：

- `With` 语句体执行：不再通过栈长度减一来清理接收者上下文。
- 合成的 `BlockStatement` continuation：不再假定嵌套执行一定保留所有调用者栈元素。

作用域进入时复制调用者的 With 对象栈和单元格栈，追加本次执行所需的上下文；退出时完整恢复调用者快照。错误和 panic 路径都由 defer 统一处理。Resume 专用作用域复用该机制，并额外恢复 handlerActive。

## 测试

扩展 `resume_continuation_context_test.go`：

- 嵌套执行覆盖调用者栈元素、清空栈后返回错误，检查完整快照恢复。
- 嵌套执行清空栈后 panic，检查完整快照恢复。
- 保留既有 Resume continuation 错误/panic 状态恢复测试。

## 后续

继续检查过程激活边界上的 With 栈隔离，以及 continuation 重新挂接时内外层循环的执行顺序。当前修改不代表这些组合场景已全部覆盖。

## 验证

尚未取得可用的 Go 测试运行结果。CI 最近运行失败且没有可诊断的步骤日志，需继续排查。
