# 2026-12-04 — Object / Variant 宽类型返回的对象身份

- 新增 `internal/interpreter/class_wide_object_return_test.go`。
- `Function ... As Object` 与 `Function ... As Variant` 均从另一个 Project 返回同名 Customer 对象；验证宽类型返回不错误套用当前 Project 的强类型声明，并保留原对象实例及其 `VBATypeIdentity()`。
- 新增 Class `Property Get ... As Variant` 对照，验证属性返回同样保留对象实例和来源 Project identity。
- 这组测试与此前强类型对象返回测试形成边界矩阵：强类型 Customer 返回拒绝同名异 Project 对象；Object/Variant 宽类型返回允许携带该对象，同时不丢失实际对象身份。
- 测试提交：`99c2107`（`99c210787723f6385f2e3aa4ee5b6584371a9e40`）。
- 本环境没有执行本地 Go 工具链；尚未运行 `gofmt`、`go test ./...`、`go vet ./...`。本次提交未获得有效 CI Runner 结果前，不将新增用例计入已验收任务，也不宣称测试通过。
- 下一步：补齐 `Property Get ... As Object` 的正向路径及宽类型返回 Nothing 的语义；再检查对象数组经 Variant/Object 宽类型参数和返回值传递时的对象引用身份与数组复制边界。
