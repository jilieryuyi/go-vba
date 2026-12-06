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
