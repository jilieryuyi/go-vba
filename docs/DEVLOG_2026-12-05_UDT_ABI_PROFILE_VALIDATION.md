# 2026-12-05 开发增量：收紧 UDT ABI Profile 类型键校验

## 背景

`BuildVBAUDTLayout` 接受调用方提供的字段对齐表。此前校验只排除了 EmptyKind，并检查对齐数值是否为 1 到 16 的 2 次幂；因此 ArrayKind、UserDefinedKind 等非标量类型也能作为 profile 键被接受，即使这些类型并不对应独立的固定宽度字段编码。

## 实现

在 `internal/interpreter/vba_udt_layout_resolver.go` 新增 `isVBAUDTProfileFieldKind`：
- StringKind 被接受，因为固定长度字符串具有明确宽度，但仍需显式 ASCII 编码策略。
- 其他类型必须通过 `vbaFileValueSize`，即与当前固定记录标量编码器支持的类型保持一致。
- Empty、Array、UserDefined、Object、LongPtr 等不支持固定宽度记录布局的类型不允许作为 profile 对齐键。
- 保留原有对齐数值范围和 2 次幂约束。

## 回归测试

在 `internal/interpreter/vba_udt_layout_resolver_test.go` 增加：
- 拒绝 EmptyKind、ArrayKind、UserDefinedKind profile 键。
- 核对所有当前固定记录编码器支持的标量类型及 StringKind 均可作为 profile 键。
- 既有嵌套布局、固定数组、字符串编码和结构体尾部填充测试继续作为兼容性基线。

## 验收状态

提交：
- `b7eae8c` — 收紧 ABI profile 类型键校验。
- `c26d6b4` — 增加 profile 类型键回归测试。

未取得真实 Go 1.23 执行日志前，不宣称测试通过。应执行 `gofmt`、`go test ./internal/interpreter -run 'VBAUDTLayout|BuildVBAUDTLayout'`、`go test ./...` 和 `go vet ./...`。
