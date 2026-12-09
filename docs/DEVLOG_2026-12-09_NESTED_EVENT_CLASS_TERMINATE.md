# WithEvents 回调中嵌套触发另一个对象的 Class_Terminate

## 场景

事件回调不只更新自身字段，也可能修改模块级对象引用。将另一个对象的引用设为 `Nothing`，可能在事件分发尚未返回时同步触发该对象的 `Class_Terminate`。这形成事件调用栈与对象析构调用栈的嵌套关系。

## 本次测试

新增 `TestWithEventsCallbackCanReleaseAnotherObjectAndRunClassTerminate`：

1. 创建事件源、WithEvents 接收者和独立的目标 Class 实例。
2. 事件处理器先更新计数，再将目标实例的模块级引用设为 `Nothing`。
3. 目标实例的 `Class_Terminate` 在事件回调中同步执行。
4. 验证回调正常返回、终止过程恰好执行一次。
5. 再次触发事件，确认源对象和事件订阅仍可工作，且已释放目标对象不会重复终止。
6. 关闭 EvaluationContext，确认清理流程无额外错误。

## 覆盖意义

该用例把事件分发与独立对象析构放入同一执行栈，补足了分别测试事件回调租约和 Class_Terminate 的覆盖。它不替代并发竞态测试，也不宣称覆盖所有循环引用场景。

## 验证状态

测试代码已提交，尚未执行。当前 CI Runner 分配失败，不能将未运行的测试标记为通过。
