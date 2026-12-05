# 2026-12-05 开发增量：UDT Enum 声明身份往返

## 实现内容

- `VBAUDTFieldLayout` 增加标量 Enum 名称/identity 元数据。
- 固定数组字段增加 Enum 元素名称/identity 元数据。
- 布局构造和重新验证阶段要求 Enum 元数据完整，且底层存储必须为 Long。
- 标量 Enum 编码要求 Variant 携带匹配的 Enum 名称和声明 identity；普通 Long 和同名异声明 Enum 均拒绝。
- 标量 Enum 解码在恢复 Long 字节值后重新附加 Enum 元数据。
- 固定 Enum 数组逐元素执行相同 identity 校验，解码后逐元素恢复 Enum 元数据。
- 布局解析器为所属模块内 Enum 字段写入稳定 identity；identity 规则与运行时声明 Enum 的 identity 规则一致。

## 测试

- `TestVBAUDTEnumFieldRoundTripPreservesDeclarationIdentity` 覆盖标量 Enum 和固定 Enum 数组的编码/解码。
- 测试验证解码后的 Enum 名称和 identity 完整保留。
- 测试验证普通 Long 不能冒充 Enum，其他声明的同名 Enum 也不能通过编码校验。
- `TestBuildVBAUDTLayoutUsesLongStorageForEnumFieldsAndArrays` 继续覆盖底层 Long 字节宽度。

## 提交

- `7a3e320` — UDT layout 保存 Enum identity 并执行标量校验。
- `f4d1747` — UDT resolver 解析 Enum 声明 identity。
- `3a7441b` — 固定 Enum 数组编码/解码保留身份。
- `726434a` — 传播 Enum 数组解码错误。
- `350d004` — Enum 声明身份往返测试。

## 边界

- 当前 resolver 支持 UDT 所属模块中声明的 Enum；跨模块 Public Enum 的字段解析还需与引用/可见性解析统一。
- LSet 尚未加入 AST/parser/executor；本轮先把底层 Enum 字节表示的类型安全闭环。
- 未获得可用 GitHub Runner，尚无真实 `go test ./...`、`go vet ./...` 执行结果。