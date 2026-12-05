# 2026-12-05 开发增量：支持 On Error GoTo -1

## 实现范围

- Parser 识别 `On Error GoTo -1`，将负号和整数 1 作为保留形式消费，语句 Span 覆盖完整文本。
- Interpreter 复用当前过程级错误处理禁用/重置路径：清除 Err 状态、退出 Resume Next/GoTo label 策略并清除活动 handler 状态。它不会把 -1 当作跳转标签。
- `On Error GoTo 0` 保持既有行为；`On Error GoTo label` 和 `On Error Resume Next` 不变。
- 新增 Parser 测试 `TestParseOnErrorGoToMinusOne`，以及 Interpreter 测试 `TestOnErrorGoToMinusOneClearsAndDisablesCurrentHandler`，覆盖 Err.Number 清零和后续错误不再进入旧 handler。

## 规范依据

- [MS-VBAL — On Error Statement](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/e2561165-c99a-444b-8bc0-be60a196867a) 将 `GoTo -1` 纳入语法。
- [Microsoft Learn — On Error Statement](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/on-error-statement) 记录过程级错误处理策略、活动 handler 与调用者 handler 的传播规则。GoVBA 当前对 -1 的处理复用禁用并清理当前 handler 的执行路径；更细粒度的 Microsoft VBA 参考环境差分仍待补充。

## 提交与验收

- Parser：`44f7687cf7eac3f60fb4df3eb3646ea2330127ce`
- Parser test：`624e2ed6038030a3abf353934cf6b019a40a5e0c`
- Interpreter test：`a50a073f56c1c214b638521ce93a1883e4bea926`
- 测试格式整理：`b6240778a1bd7275c5da6774a5da0379eb323514`、`e98307794aa7e383cb5628b9bdd6390f57ec32fc`
- Go 1.23 Runs #6379 / #6381 均报告 failure，但 Jobs API 没有 steps 与 logs URL；无法判断失败发生在 checkout、setup-go、编译或测试阶段。没有本地 Go 工具链结果，不宣称 gofmt、go test、race 或 vet 通过。

---
