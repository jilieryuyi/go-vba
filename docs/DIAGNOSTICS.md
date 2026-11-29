# Parser 诊断规范

本文定义 GoVBA 语言前端诊断的稳定接口。诊断代码属于工具链可观察行为；修改代码含义或复用代码前，必须同步更新本文和回归测试。

## 1. 诊断数据契约

每条 Parser 诊断使用 `source.Diagnostic`：

| 字段 | 约定 |
|---|---|
| `Code` | 稳定、非空的诊断编号；使用 `PAR` 前缀和数字编号 |
| `Severity` | 当前语法错误统一为 `SeverityError` |
| `Message` | 简明描述预期语法；当前 Parser 统一追加实际遇到的 Token 文本 |
| `Span` | 指向触发诊断的 Token 源码范围，不使用整段源码或任意 AST 范围代替 |
| `Related` | 可选的关联位置；仅在后续需要指出声明位置、匹配块起点等上下文时使用 |

`Diagnostic.IsValid()` 是诊断对外展示前的最低有效性检查：Code、Message、Severity 和 Span 均必须有效。Parser 通过统一的 `errorAt` 构造诊断，避免各语法分支自行拼接不同结构。已分配的 Parser 编号集中定义在 `internal/parser/diagnostic_codes.go`，解析器实现应引用常量，不再散落硬编码编号。

## 2. 编号分区

| 编号范围 | 责任域 |
|---|---|
| PAR001–PAR007 | 表达式解析、操作数、成员访问、调用参数 |
| PAR101–PAR141 | 语句、赋值、If、循环、Select Case、With、事件触发和语句恢复 |
| PAR200–PAR209 | Sub、Function、Property 与参数声明 |
| PAR220–PAR226 | Dim、Static、Const、数组边界 |
| PAR230–PAR232 | 模块声明与 Option 语句 |
| PAR240–PAR254 | Enum 与用户定义 Type |
| PAR260–PAR267 | Declare 外部过程声明 |
| PAR270–PAR272 | Event 声明 |
| PAR280–PAR285 | Attribute 声明 |

编号区间是责任域，不代表区间内每个数字都已分配。已分配代码不得在不兼容变更中悄然改变含义；新增诊断应使用所属责任域内尚未分配的编号，并更新测试与本文。

## 3. 控制流诊断示例

| 代码 | 含义 |
|---|---|
| PAR105 | 缺少 End If |
| PAR115 | For Each 缺少 Next |
| PAR122 | For 缺少 Next |
| PAR125 | Do 缺少 Loop |
| PAR128 | While 缺少 Wend |
| PAR133 | Select Case 缺少 End Select |
| PAR140 | With 缺少 End With |
| PAR141 | With 外部出现前导点号成员引用 |

当内层块遇到不同种类的外层块终止符时，内层解析器必须保留该 Token，让外层解析器处理；错误节点的 Span 不得越过被保留的外层终止符。同类嵌套的终止符绑定到最近的未闭合同类块，若外层因此缺少终止符，应单独报告外层缺失。

## 4. 测试要求

新增或修改 Parser 诊断时，至少验证：

1. 产生预期诊断代码；
2. `Diagnostic.IsValid()` 返回 true；
3. 严重级别与错误类型一致；
4. Span 指向实际错误 Token，且错误恢复不会吞掉外层块终止符；
5. 在错误输入之后存在合法语句时，后续合法语句仍可解析。

## 5. 当前限制

- 目前 Parser 语法错误统一为 Error；Warning/Info 的使用策略尚未建立。
- Message 以英文为主，尚未建立面向 IDE 的本地化消息 ID。
- RelatedInformation 字段已定义，但 Parser 尚未系统提供块起点、声明位置等关联信息。
- Lexer 与未来 Semantic Analyzer 的诊断需遵循相同数据契约，但其编号空间和责任域仍需分别规划。


## 6. 同步点约定

- 换行和冒号均为语句同步边界；恢复逻辑不应吞掉分隔符之后的下一条合法语句。
- 块终止符是结构同步点，不得作为普通表达式消费。
- 同类嵌套结构采用最近匹配规则；解析器不猜测用户意图，也不把同一个结束 Token 分配给多个块。
