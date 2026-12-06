# ByRef 深层 UDT 引用跨中间父字段替换回归

日期：2026-12-07

## 问题边界

已有测试覆盖后续实参修改同一叶字段，但没有覆盖中间 UDT 字段整体被替换的情况。此场景用于确认嵌套字段代理的读写是否始终通过调用方根存储路径，而不是缓存第一次解析时的中间 UDT 值。

## 测试

新增 `internal/interpreter/byref_nested_udt_parent_replacement_test.go`：

1. 第一个实参以 ByRef 传递 `source.Payload.Value`。
2. 后续实参执行 `source.Payload = replacement`，将整个中间 UDT 字段替换为 Value=7 的新值。
3. 被调过程将 ByRef 参数增加 6。
4. 断言调用结果和调用方 `source.Payload.Value` 均为 13。

该测试明确采用当前代理实现所表达的“存储路径”语义：UDT 字段代理通过父级 cell 读写，父级聚合值更新后，子字段代理应沿同一路径观察新聚合值。若 Microsoft VBA 的具体行为或实测结果表明此类 ByRef 必须固定绑定旧子存储，则应修正语义与测试预期，而不是仅以当前实现推断兼容性。

## 本轮范围

仅增加回归测试，没有修改运行时实现。测试提交：`8c1dab3304e13cc0fed3b4055f3b8e6d685a3e4d`。

## 验证状态

新增测试尚未在 Go Runner 上执行。既有 Actions Job 多次在分配 Runner 前失败，表现为 `runner_id=0`、`steps=[]`。在获得真实运行日志前，不宣称测试通过或失败。

## 后续

- 在 Runner 可用时先执行本测试、嵌套 UDT 刷新顺序测试、重复别名和混合 ByVal/ByRef 测试。
- 若通过，扩展到两层以上父级替换与递归转发；若失败，定位代理链中缓存或写回断点。
- 另行通过 Microsoft VBA / Office 自动化验证中间 UDT 整体替换时的 ByRef 行为，避免把实现假设当作语言规范。
