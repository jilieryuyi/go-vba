# GoVBA 测试策略

## 1. 测试目标
测试不仅验证代码路径，也验证 VBA 语言行为。每个已声明实现的功能都应有针对性测试；兼容性声明必须能够追溯到测试用例。

## 2. 测试分层
1. **单元测试：** Token、AST、值转换、数组边界、符号表等局部行为。
2. **组件测试：** Lexer、Parser、Semantic Analyzer、Interpreter、Runtime 的组合行为。
3. **语义测试：** 以最小 VBA 程序验证具体语言规则和边界条件。
4. **集成测试：** Project Loader、解释器、标准库和模拟 Host 的端到端交互。
5. **差异/参考测试：** 将 GoVBA 结果与指定版本 Microsoft VBA 参考行为对照。
6. **回归测试：** 每个已修复缺陷保留最小复现样例。
7. **安全测试：** 验证未授权文件、网络、进程和宿主能力无法访问。

## 3. 用例组织建议
- `testdata/lexer/`
- `testdata/parser/`
- `testdata/semantic/`
- `testdata/runtime/`
- `testdata/compatibility/`
- `testdata/regression/`

每个用例应尽量小而明确，避免一个样例同时覆盖大量无关语义。

## 4. 用例命名与记录
建议采用稳定 ID：`LEX-IDENT-001`、`PARSE-EXPR-001`、`RT-VARIANT-001`、`RT-BYREF-001`、`COMP-ERROR-001`。记录输入、预期输出或错误、参考环境（如适用）和当前状态。失败用例不得通过放宽预期结果掩盖缺陷。

## 5. 基础质量门禁
随工程逐步启用：`gofmt`、`go test ./...`、`go vet ./...`、静态检查与 CI、关键运行时路径覆盖率和基准测试。初始阶段不设未经测量的性能门槛；先建立可重复基准。


## 6. Fixture 文档

测试样例目录结构、用例 ID、YAML 说明模板和参考证据状态见 [testdata/README.md](../testdata/README.md)。
