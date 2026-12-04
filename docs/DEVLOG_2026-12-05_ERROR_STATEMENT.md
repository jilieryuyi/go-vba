# 2026-12-05 开发增量：实现 VBA Error 语句

## 实现范围

本轮补齐了 VBA `Error errornumber` 语句的首个完整执行链路，而不只是增加语法节点：

1. AST：新增 `ast.ErrorStatement`，保存错误编号表达式。
2. Parser：识别 `Error` 关键字并解析错误编号；缺少编号时产生诊断。
3. Interpreter：求值编号，构造 VBA RuntimeError 并交给现有过程级错误处理机制。
4. 错误目录：已知编号使用标准 VBA 描述；未知编号使用 Application-defined or object-defined error。
5. HRESULT：可识别的负 HRESULT 映射为对应 VBA 错误编号。
6. 参数边界：编号 0 映射为 VBA 错误 5；超出 VBA Long 范围映射为错误 6。

## 回归测试

- Parser：`TestParseErrorStatement`
- Parser：`TestParseErrorStatementRequiresNumber`
- Interpreter：`TestErrorStatementRaisesIntrinsicVBAErrorAndPopulatesErr`
- Interpreter：`TestErrorStatementRejectsZeroNumber`

执行集成测试时，`On Error Resume Next` 应捕获 Error 91，后续语句继续执行，并能读取 Err.Number / Err.Description。

## 提交

- AST：`bd88746ffb7c37d4c18e6d127a679371bc10524e`
- Parser：`6485b1bc7116a40205fadb463435716c2be31526`
- Interpreter：`039a608b08be3529adef5e994d6161d8a9e3967c`
- Parser tests：`4baa8d1a2e0ce31764a2262583f1e46eb69f46b0`
- Interpreter tests：`78364d0df7a01c745f64fa589eee08a1a3509f25`
- Boundary fix：`f7f8350c4ecffb0ee49f13fac0f39a599fe815d1`

## 限制与验收

本轮没有本地执行 Go 测试。CI Runner 是否实际运行仍需确认。当前实现覆盖常见错误编号和 HRESULT 映射；后续还需核对 Error 语句在各宿主/模块上下文中的 Source 语义，并完善负数/自定义编号的兼容性测试。
