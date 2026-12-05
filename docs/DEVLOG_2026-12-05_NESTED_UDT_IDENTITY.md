# 2026-12-05 开发增量：嵌套 UDT 声明身份校验

## 本轮实现

- 修复 UDT 字节编码器对嵌套 UDT 值只比较类型名称、不比较声明身份的问题。
- 标量嵌套字段现在同时检查 UDT 名称与声明 identity。
- 固定 UDT 数组元素执行相同检查，避免来自其他模块的同名 UDT 混入当前记录。
- 当布局声明了 TypeIdentity 时，运行时值必须携带完全匹配的 identity；旧式无 identity 布局仍保持兼容。
- 解码路径继续从布局恢复嵌套 UDT identity，保证编码/解码往返一致。

## 测试增量

- 新增 `TestVBAUDTLayoutRejectsForeignNestedDeclarationIdentity`。
- 覆盖标量嵌套字段和固定数组元素的跨声明拒绝。
- 覆盖正确 identity 的编码及解码恢复。

## 提交

- `646b2d7` — 修复嵌套 UDT 声明身份校验。
- `a3fc8ac` — 增加标量/数组嵌套身份回归测试。

## 验证状态

- GitHub commit status 未返回 CI checks。
- 对应 push 事件没有可用 workflow run。
- 因此本轮没有声称 `go test ./...` 或 `go vet ./...` 已通过；需要在可用 Go 环境执行。

## 下一步

1. 为 UDT 布局解析增加跨模块 Public Enum / Public Type 的可见性解析，并复用项目级声明 identity。
2. 处理模块级常量、Option Base 与 UDT 固定数组边界的编译期求值。
3. 推进 `LSet` 的 AST、parser、执行语义与 UDT 字节兼容测试。
4. 补齐真实 VBA 对照样例，逐步收紧 ABI profile 的支持范围。
