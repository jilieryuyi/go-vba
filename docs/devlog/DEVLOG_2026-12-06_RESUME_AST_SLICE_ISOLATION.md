# Resume 执行流与调用方 AST 切片隔离

## 背景

解释器在处理嵌套语句中的 `Resume Next` 时，会把保存的剩余语句包装成合成 `BlockStatement`，插入当前过程级执行流。此前 `EvaluationContext.Execute` 直接在参数切片上执行插入操作。

Go 切片可能与调用方持有的 AST 切片共享底层数组。当参数切片容量大于长度时，插入操作可能覆盖调用方底层数组中的元素。这会使调用方缓存的解析结果、后续重复执行或诊断信息受到运行时恢复逻辑的意外修改。

## 实现

在 `EvaluationContext.Execute` 入口复制语句切片：

```go
statements = append([]ast.Statement(nil), statements...)
```

复制仅隔离切片结构，不深拷贝 AST 节点。执行器仍然使用原 AST 节点和源码 Span；只有过程执行期间需要插入的合成恢复块写入私有切片。

## 回归测试

新增 `TestResumeContinuationDoesNotMutateCallerASTBackingArray`：

- 构造两层嵌套 If，在内层触发错误；
- 由过程级错误处理器执行 `Resume Next`，触发保存 continuation 的插入路径；
- 将输入 AST 放入容量大于长度的 backing array；
- 执行后逐项确认原 AST 节点指针未变，并检查切片尾部哨兵未被覆盖；
- 检查内层、中层和外层后续赋值均执行，验证恢复不只保护了 AST，也确实继续推进了嵌套执行流。

该测试专门覆盖切片共享底层数组的情况，而不是仅验证 AST 节点的深层值相等。

## 验证状态

本次通过 GitHub 仓库接口提交代码和测试。当前执行环境没有本地 Go 测试运行结果；CI 是否真正启动 Runner 需以对应 Actions Job 的 runner 和 steps 信息判断，不将未执行的 Job 标记为测试通过。


## 后续：按过程帧封装 Resume 恢复状态

在 AST 切片隔离之后，将过程级恢复游标及其延迟工作收拢为
`resumeExecutionState`，包含：

- 恢复位置 `index`；
- 嵌套块的后续语句 `continuation`；
- 重试语句序列 `retryContinuation`；
- 循环恢复回调 `loopContinuation`。

过程调用入口现在以一个值整体清空恢复状态，退出时整体恢复调用方状态。
这避免新增恢复字段时遗漏过程边界的保存/恢复逻辑，也使调用方挂起的循环恢复
回调不会被被调过程覆盖。

扩展 `TestNestedReenabledCalleeHandlerRestoresCallerHandler`：
在调用方预置完整恢复状态，再执行会重设错误处理器并发生多次错误的被调过程；
返回后验证恢复位置、两组语句切片及循环回调均仍属于调用方。

本次变更是恢复状态生命周期的结构性整理，不改变 VBA 语法或错误处理策略。


### 测试迁移说明

恢复状态字段合并后，循环恢复测试统一通过
`ctx.resumeState.loopContinuation` 检查与驱动回调，避免测试继续依赖已移除的旧字段。
原有嵌套 For、For Each、Do 重入及回调重挂接测试仍保留原测试场景。
