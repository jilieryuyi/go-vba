# VBA 兼容性策略

## 1. 兼容性原则

兼容性是可验证的行为属性，不是项目愿景或语法覆盖率。每项能力必须注明实现状态、测试范围、已知差异和参考依据。没有参考行为或测试证据时标记为“待验证”。

## 2. 三个兼容层级

### L1 — 语言语法兼容
词法规则、语句和表达式语法、声明、模块结构、编译指令及语法诊断。

### L2 — 语言运行时语义兼容
Variant 子类型、类型转换、表达式求值、作用域、过程调用、ByRef、数组、对象引用、错误处理、内置函数和类语义。

### L3 — 宿主对象模型兼容
Excel、Word、PowerPoint 或其他宿主提供的对象、属性、方法、事件、枚举和错误行为。该层由具体 Host Adapter 实现，不属于通用语言核心。

## 3. 状态口径

| 标记 | 含义 |
|---|---|
| 未实现 | 尚无实现 |
| 已实现-未验证 | 有代码，但缺少充分行为测试 |
| 部分兼容 | 覆盖已列明子集，存在已知差异 |
| 已验证 | 有可重复测试支持所声明范围 |
| 不适用 | 明确不属于当前目标范围 |

“已验证”必须限定具体功能和测试环境，不能笼统描述整个 VBA 版本完全兼容。

## 4. 重点语义风险

Empty、Null、Nothing、Error 的差异；Variant 子类型与隐式转换；整数溢出、浮点精度、Currency 与 Decimal；日期序列、区域设置及日期字面量；字符串比较、Option Compare；Option Base、数组上下界、多维数组及 Preserve；ByRef/ByVal、可选参数、命名参数和默认值；默认属性/成员和对象引用；On Error、Resume、Err 状态；类模块、接口、事件和对象生命周期；条件编译与平台相关声明。

## 5. 测试证据要求

每个兼容性测试至少记录唯一用例 ID、功能类别和目标语义、最小 VBA 源码、输入和环境前提、预期结果或错误、参考行为来源及版本/平台、GoVBA 实际结果、状态与已知差异。

参考行为优先来自可重复运行的 Microsoft VBA 环境。仅凭文档描述、其他解释器行为或开发者猜测不能作为完整行为兼容证据。

## 6. 当前兼容性状态

截至 2026-11-30，Lexer/Parser 与语义分析已有较广初始子集，但完整 VBA 语法兼容仍未建立。Runtime 已实现 tagged Variant、部分显式转换、OLE Automation Date/CDate、Decimal 数值约束、算术与比较运算原语，以及统一 Binary Dispatcher；这些能力均只覆盖文档列明的子集，尚未接入 AST evaluator，也未完成 Microsoft VBA 参考环境差分测试。因此 L1 仍为部分前端基础；L2 为部分运行时基础、整体兼容未建立；L3 尚未进入适配器实现阶段。后续按功能粒度更新，不提前承诺整体兼容等级。


## 7. 类型名称解析初始证据

当前语义层已建立声明类型名称解析的初始实现，并通过仓库自动化测试验证以下范围：

- 内置声明类型名称：Boolean、Byte、Currency、Date、Double、Integer、Long、LongLong、Single、String。
- Variant、Object 及当前目录中的 Collection/ErrObject 对象类别。
- 当前项目中的 Enum、UDT 和类模块类型名称。
- 当前模块 Private 类型与跨模块 Public/Global 类型可见性。
- 已加载项目引用中的公开 Enum/UDT 导入。
- 未知类型、非类型名称和可见类型歧义的 SEM014–SEM016 诊断。
- 通过独立 API 查询已解析 Enum 的成员和 UDT 的字段，包括已加载引用项目中的声明。

特别规则：Decimal 不是 VBA 可声明类型，只能作为 Variant 子类型通过 CDec 等路径产生；因此 `As Decimal` 应报告 SEM015。LongLong 仅适用于支持 64 位算术的 VBA 实现；LongPtr 与其他平台相关声明仍需后续引入目标环境配置。

参考依据：
- [Microsoft Learn — Decimal data type](https://learn.microsoft.com/en-us/office/vba/Language/Reference/User-Interface-Help/decimal-data-type)
- [Microsoft Learn — Declared types (MS-VBAL)](https://learn.microsoft.com/en-us/openspecs/microsoft_general_purpose_programming_languages/ms-vbal/aaee9b48-168f-4cfe-95d1-14c5cc427b69)

此证据只支持上述类型名称和显式类型成员查询范围，不代表已实现一般 MemberExpression 绑定、表达式类型推导、赋值兼容性、结构体布局、完整平台条件或运行时值约束。


## 8. Variant 值模型初始实现

截至 2026-11-30，`internal/runtime` 已提供首版 tagged Variant 表示，并由 GitHub Actions run `46338323300` 验证 gofmt、`go test ./...` 和 `go vet ./...`：

- 类型标签区分 Empty、Null、Nothing、Error、Boolean、Byte、Integer、Long、LongLong、LongPtr、Single、Double、Currency、Decimal、Date、String、Object、Array 和 UDT。
- Currency 使用四位小数缩放整数；Decimal 使用标准库有理数表示；Object 仅为不透明宿主引用。
- 已测试特殊值标签区分、标量访问器、Decimal 精确存储和复合值深复制。

该阶段验证的是 Go 内部数据结构和单元测试，不是 VBA 运行时行为兼容性。隐式转换、数值溢出/舍入、Decimal 精度/尺度、OLE Automation Date 序列、区域设置、数组边界、UDT 布局、对象身份及表达式求值仍未实现；L2 整体仍标记为未实现。


## 9. 显式 Variant 转换原语初始实现

2026-11-30 新增 `Convert(value, target)`，并通过自动化测试覆盖 Empty、Null、Nothing、Error 的部分转换边界，以及 Boolean、整数、Currency、Decimal 的初始转换路径。该测试证明的是当前实现的确定性行为，不代表完整 VBA 兼容：

- Empty 转数值零、Boolean False、空字符串。
- Null/Nothing/Error 转换错误分别使用当前定义的错误号 94/91/13；数值溢出使用错误 6。
- Boolean 数值输入采用 -1/0。
- 整数和 Currency 转换使用中点舍入到偶数；整数目标检查相应范围。
- Decimal 从字符串/数值转换时保留精确有理数表示。

当前已提供 CBool/CByte/CInt/CLng/CLngLng/CLngPtr/CSng/CDbl/CCur/CDec/CStr 初始入口，但尚未验证其全部 VBA 边界行为。仍未实现：CDate/OLE Automation 日期、隐式表达式转换、Decimal 精度/尺度限制、区域设置、Null 三值表达式传播、Error 值传播和对象默认属性转换。不要将该原语视为完整 VBA 转换语义。


## 10. OLE Automation Date 与 CDate 初始子集

当前 `internal/runtime/date.go` 实现 OA serial 与 `Date` 之间的确定性转换，并由单元测试覆盖 epoch、正负小数日、毫秒精度、范围和 civil-time 时区处理。`CDate` 支持数值 OA serial、Empty 和明确 ISO 日期/日期时间文本；地区歧义文本被拒绝。负数序列按整数日偏移与绝对小数日分开解释；因此 -0.5 与 +0.5 可映射到同一 civil Date，反向转换采用规范化表示。

这属于 Go 内部实现行为测试，不代表已在 Microsoft VBA 环境完成差分验证。Locale-aware 日期解析、Date 字符串格式化、日期运算及全部 OA 边界兼容仍未验证；L2 整体状态不因此改变。


## 11. Decimal 数值范围初始实现

`Decimal` 构造和 `CDec` 目前统一应用 96-bit 最大系数 `79228162514264337593543950335` 与最大 scale 28 的约束。量化使用精确有理数和 midpoint-to-even；当系数无法容纳时降低 scale，scale=0 仍溢出则映射为 VBA 错误 6。自动化测试覆盖正负边界、超界、scale 28/29 和舍入中点。

当前实现仍以 `big.Rat` 存储归一化后的十进制值，且浮点输入以精确二进制有理数作为量化源。该策略及 scale 自动降低规则尚未通过 Microsoft VBA 参考环境进行差分验证，因此状态为“部分兼容（内部边界测试）”，不代表完整 CDec/Decimal 运算兼容。


## 12. Variant 算术运算初始子集

新增 `Add`、`Sub`、`Mul`、`Div`、`IDiv`、`Mod`、`Power`、`Concat`。当前实现对数值输入使用现有精确有理数转换；Decimal 参与时应用当前 Decimal envelope，Currency/Currency 在缩放结果可表示时保留 Currency，其余普通算术结果暂用 Double。除零映射错误 11；Null 传播，Error 保留原错误码传播，Nothing 映射错误 91。Concat 通过当前 CStr 子集转换。

这些 API 尚未接入 AST evaluator，也未通过 Microsoft VBA 差分测试。VBA 完整数值子类型提升、字符串与日期参与 `+`、Currency/Decimal 运算精度、`IDiv`/`Mod` 的全部边界及 Power 特殊值仍未确认。不得据此宣称完整 VBA 算术兼容。


## 13. Variant 比较与统一分派初始子集

`CompareValues` 当前支持六种关系运算，`EvalBinary` 将已实现的算术、连接和关系运算集中分派。跨数值子类型比较按当前数值转换原语比较；Boolean 使用 -1/0，Empty 在数值比较中按 0。字符串二元比较提供大小写敏感的 Binary 模式及基于 Unicode 小写转换的 Text 模式；两个 Date 按 civil date/time 比较，Date 与数值按 OA serial 比较。Null/Error/Nothing 分别按当前传播规则处理。

限制：Text 模式不是 locale-aware collation，Option Compare 尚未连接模块执行上下文；混合字符串/数值/日期比较并非完整 VBA 隐式转换；Object/Array/UDT 比较未实现；逻辑运算符和 Is 尚未进入 dispatcher。当前只有 Go 单元测试证据，未通过 Microsoft VBA 参考环境差分验证，不应标记为完整 VBA 比较兼容。
\n\n## 14. Variant 逻辑运算初始子集\n\n新增 `LogicalBinary` 与 `EvalUnary`：支持 And、Or、Xor、Eqv、Imp、Not。Boolean 采用 -1/0 表示，两个 Boolean 输入返回 Boolean；Byte/Integer/Long/LongLong/LongPtr 整数输入执行 64 位补码位运算并返回 LongLong。Null 当前统一传播，Error 保留错误码，Nothing 映射错误 91。\n\n当前不接受浮点、Currency、Decimal、String、Date、Object、Array、UDT 的逻辑隐式转换；Null 与确定值组合的特殊判定规则尚未通过 Microsoft VBA 参考环境确认。该功能状态为“部分兼容（受限输入子集、Go 单元测试）”，不是完整 VBA 逻辑运算兼容。逻辑运算已加入 EvalBinary；一元 Not 使用独立 EvalUnary。\n

## 文件 I/O 兼容性边界

- 已提供宿主注入式文件流能力，不直接访问操作系统路径。
- 已注册 `FreeFile`、`EOF`、`LOF`、`Loc`、`Seek` 查询函数；其行为依赖宿主 FileSystemIO Provider。
- `Loc` 当前返回零基字节偏移，不等同于完整 VBA Random/Sequential 记录位置语义。
- `Seek(fileNumber)` 函数提供当前位置查询；`Seek #fileNumber, position` 语句提供文件位置设置，具体位置语义取决于文件模式。
- `Open`、`Close`、`Reset`、`Width #`、`Print #`、`Write #`、`Input #`、`Line Input #`、`Get`、`Put`、`Seek`、`Lock`、`Unlock` 已接入 AST、Parser 与解释器执行链。文件号按语法规则支持带 `#` 与不带 `#` 的形式；Print/Write/Input/Line Input 仍要求标记形式。


## 8. 文件号标记词法增量

Lexer 新增独立 Hash token：当 `#` 在同一物理行内没有后续闭合 `#` 时，作为文件号标记 token；当存在闭合 `#` 时，沿用日期字面量扫描；编译指令识别仍具有更高优先级。该规则已覆盖 `Open "data.txt" For Input As #1`、`Close #1` 和 `#1/2/2020#` 的词法回归用例。

该判别规则是文件语句解析的前置实现，不构成完整 VBA 日期字面量兼容保证。尤其复杂的日期/类型后缀组合仍需基于 Microsoft VBA 参考行为验证。Open、Close、Print # 等文件语句目前仍未接入 AST、Parser 和执行器。


## 9. Open / Close 文件语句首版

当前 AST、Parser 和 Executor 已接入以下语法子集：

- `Open path [For mode] [Access access] [Shared|Lock Read|Lock Write|Lock Read Write] As [#] fileNumber [Len = recLength]`
- `Close` 关闭当前 EvaluationContext 中全部已打开文件；`Close [#] n[, [#] m ...]` 关闭指定文件号。
- `Reset` 关闭当前 EvaluationContext 中全部已打开文件。
- `Width #fileNumber, lineWidth` 验证文件号、Integer 转换及 0..255 范围；顺序文件按指定字符宽度换行，Binary/Random 模式无效果。
- `Print #` 逗号分隔符按 14 字符打印区推进；达到 Width # 行宽时立即写入行终止符，即使后续输出项以分号连接。
- `Print #` 支持 `Tab`、`Tab(n)` 和 `Spc(n)`：Tab 无参数推进到下一个 14 字符打印区，Tab(n) 按绝对列定位并在回退时换行，Spc(n) 输出指定数量空格；三者均遵循 Width # 自动换行。
- `Print #` 按 Variant 类型格式化输出：Boolean 为 `True`/`False`，Null 为 `Null`，Empty 不输出，Error 为 `Error ` 加错误代码，数值前后各添加空格，Date 与其他可字符串强制转换的值使用运行时字符串转换。
- `Write #` 和 `Input #` 支持 Error 值的 `#ERROR n#` 标记；提供 `CVErr(n)` 构造 Variant/Error；Date 按 MS-VBAL 规则省略零时间或零日期部分；`Write #` 不带输出列表时写入空记录。
- `Get`、`Put`、`Seek`、`Lock`、`Unlock` 支持规范定义的文件号和可选记录/位置子句。
- `Print #`、`Write #`、`Input #`、`Line Input #` 使用标记文件号语法。

执行器通过宿主提供的 FileSystemIO capability 打开流，不直接访问操作系统路径。路径表达式通过当前 String 转换子集处理；文件号表达式通过 Long 转换并限制在当前实现的 1..511 范围。Reset 复用 CloseAllFiles，关闭失败时保留失败的文件关联以供重试。

仍需继续验证 Open 模式与 Access 的全部静态约束、文件号范围边界、Print # 的完整打印区语义，以及 Write # / Input # 的完整跨行、区域设置和类型序列化行为。Output/Append 截断、创建和实际访问控制依赖 Provider 实现，不能据此推断所有文件系统行为与 Microsoft VBA 一致。


## 10. Print # 与 Line Input # 初始子集

当前支持 `Print #fileNumber, outputList` 的表达式列表、分号拼接和逗号分隔；语句末尾无分隔符时追加 CRLF，末尾逗号/分号抑制换行。当前逗号分隔使用制表符近似，**不等同于 VBA 的 Print Zones 固定列宽定位**。Variant 格式化也尚未完整覆盖 VBA 的数字、日期、对象及区域设置规则。

当前支持 `Line Input #fileNumber, target`，按 CR、LF 或 CRLF 读取单行，并复用普通赋值语义写入目标。此处仅验证普通变量目标；复杂成员/数组目标、空行、文件末尾错误编号和错误恢复行为仍需扩展测试。


## 11. Write # 与 Input # 初始结构化子集

当前支持：

- `Write #fileNumber, expression[, expression ...]`：写出一条 CRLF 记录。字符串双引号转义，Boolean 使用 `#TRUE#` / `#FALSE#`，Null 使用 `#NULL#`，Empty 使用空字段，日期使用 `#...#` 包裹，数值采用当前 CStr 转换。
- `Input #fileNumber, target[, target ...]`：按当前文件指针逐字段读取，跳过字段前空白，支持跨物理行读取、带逗号的引号字符串、未加引号的字符串和尾部空字段；读取后按目标变量声明类型执行 Let 转换，Variant 目标保留序列化子类型，并拒绝 Object/特定类/UDT 目标。

Input # 已按文件指针逐字段读取，并对声明类型执行基础 Let 转换；String 目标保留原始字段文本，Boolean 数字序列（包括数字前缀后跟其他文本）触发 Overflow、非 #TRUE# 文本赋 False，Date 目标要求以 `#` 开始并消费至配对 `#`；数值目标仅消费数字及 `.eE+-` 字符，遇到非数值字符会保留该字符供后续读取；引号字段赋给非 String/Variant 目标时使用声明类型默认值，并正确跳过双引号转义。目标类型驱动扫描仍有边界待核对，包括畸形数字序列、标记异常输入及全部 EOF 边界。Write # 尚不支持对象、数组、Nothing、Missing 的序列化，数值格式尚未完全保证区域设置无关及精度保持，额外字段错误语义仍需核对。此处仍是结构化读写子集，不能视为完整 Microsoft VBA 文件 I/O 兼容。

### Binary / Random 文件访问原语（2026-12-01）

当前 EvaluationContext 已提供 Binary 模式的原始字节读写 API，以及 Random 模式的固定长度记录读写/定位 API。Binary 显式位置使用 1-based 字节偏移；Random 记录号使用 1-based 编号。Open 的 Len 子句已接入：Random 模式配置固定记录长度，顺序模式向支持缓冲区能力的 Provider 传递长度。Get/Put/Seek 语句已接入执行链，并通过显式类型布局与 codec 处理当前支持的值子集。

仍未完整实现 VBA 全部类型的文件布局编码、UDT 平台对齐/填充、Variant/String 特殊序列化、Random 模式 Loc/EOF 全部语义及 Office 参考环境差分测试。不得直接使用 Go struct 内存布局作为 VBA 文件格式。



### UDT 运行时值桥接（2026-12-01）

Runtime 已提供带可选声明类型名的 UDT 值、大小写不敏感字段读写，以及通过显式布局描述器进行记录编码/解码的 API。该能力目前属于语言运行时与记录 codec 的组合原语，**不代表普通 VBA 表达式中的 UDT 字段访问或 Get/Put 语句已经完整接通**。重复字段名会由语义分析以 SEM017 报错。自动 ABI 布局、数组字段、固定长度字符串和嵌套 UDT 尚未支持。


### UDT 字段执行能力边界（2026-12-01）

解释器现支持对运行时 UDT 值进行普通成员读取和赋值，包括嵌套字段路径。该能力尚不表示模块中的 `Type ... End Type` 声明已自动注册为运行时类型；字段声明类型强制、UDT 数组字段、自动 ABI 布局和 Get/Put 语句集成仍未完成。

### UDT 固定长度字符串记录字段（2026-12-01）

显式 `VBAUDTFieldLayout` 现在允许 `StringKind` 字段在调用方同时提供正数 `Size`（字节宽度）和 `Encoding: "ASCII"` 时参与 UDT Encode/Decode。编码将内容右侧补 ASCII 空格；超过字段宽度或包含非 ASCII 字节时拒绝，不截断、不替换、不调用系统代码页。解码将字段末尾的 ASCII 空格去除后恢复 String，因此该窄格式不能无损区分“内容本身以空格结尾”和“字段填充空格”。

这是 GoVBA 显式布局 API 的受限 codec 策略，不宣称等同于所有 Microsoft VBA/Office 平台的固定长度 String 内存表示或 Put/Get 字节行为。UTF-8、Windows ANSI/OEM 代码页、UTF-16、终止符规则及 Windows Office 字节级差分仍未实现/验证。偏移、字段宽度和 Random record Len 仍由宿主明确配置；嵌套 UDT 与固定数组字段尚未支持。

### UDT 嵌套记录与固定边界数组字段（2026-12-01）

显式 VBAUDTFieldLayout 支持嵌套 UDT 字段：字段使用 Kind: UserDefinedKind 并提供 Nested 子布局，父布局按子布局的显式 Size 占用连续字节；编码时校验运行时 UDT 类型名，解码时恢复具名子 UDT。嵌套布局不自动推断对齐或 padding，子布局自身的 offsets 和 gaps 完全由宿主配置。

固定数组字段使用 Kind: ArrayKind、ArrayBounds（每维 inclusive lower/upper bound）和 ElementKind 描述。当前只支持固定边界、已分配、元素为固定宽度标量的数组；元素按 Runtime 当前 row-major 顺序连续编码。编码严格校验维度数、每维上下界及元素子类型。数组字段宽度由元素个数乘元素宽度计算，限制最多 2^24 个元素以避免异常分配。

未分配/动态数组、数组元素为 String、Array 或 UDT 的复合数组，以及动态数组的磁盘表示均不支持，编码时明确拒绝。此处不是 SAFEARRAY 内存序列化，也不宣称与 VBA 在所有平台的 UDT 数组 ABI 相同。固定数组边界、元素宽度和字段偏移必须由宿主显式提供；Windows Office 字节级差分尚未完成。
