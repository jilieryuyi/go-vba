# 2026-12-05 开发增量：UDT Enum ABI 与 LenB

## 本轮实现

### Enum 字段 ABI
- UDT 布局解析器识别所属模块声明的 Enum。
- Enum 标量字段映射为 32 位 Long 存储，按 Long ABI 对齐。
- Enum 固定数组映射为 Long 元素数组，记录宽度按 4 字节/元素计算。
- Enum 声明身份仍由运行时类型系统负责；本轮字节布局只定义底层数值存储，不把声明身份伪装成字节流中的信息。

### LenB
- 注册内建 LenB 函数。
- String 按 UTF-16 code unit 计算字节数，补充 BMP 及代理对字符覆盖。
- UDT 按已注册且身份匹配的 ABI layout.Size 返回字节长度。
- 其他固定宽度标量按文件记录 codec 的固定宽度返回。
- 数组拒绝作为标量 LenB 输入；没有匹配布局的 UDT 也明确报错。

## 回归测试
- Enum 标量和 Enum 固定数组布局均使用 LongKind；数组三个元素共 12 字节。
- LenB 对含代理对字符的字符串返回 UTF-16 字节数。
- LenB(Long) 返回 4。
- LenB(UDT) 返回声明布局尺寸。
- LenB 拒绝没有身份匹配布局的 UDT。

## 提交
- `9b69873` — Enum 字段和数组映射为 Long ABI 存储。
- `c171653` — Enum UDT ABI 测试。
- `5c06826` — 新增 ABI-aware LenB。
- `0655357` — LenB 测试。
- `5210666` — resolver import 排序。

## 限制与后续
- 本轮 Enum 识别覆盖 UDT 所属模块内声明的 Enum；跨项目引用 Enum 的 UDT 布局解析仍需接入引用解析结果。
- Enum 字节字段的读取目前恢复底层 Long 数值；要恢复 Enum 声明身份，还需要在字段布局中保存 Enum identity 并在解码时重新附加 Enum 元数据。
- 尚未由真实 Go Runner 执行 gofmt、目标测试、全量测试或 go vet。