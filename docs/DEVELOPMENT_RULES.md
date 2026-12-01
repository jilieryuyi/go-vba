# GoVBA 开发执行规则

本文件是每轮开发必须遵守的执行约定。若本文件与临时会话中的口头安排冲突，以用户最新明确要求为准。

## 1. 每轮开发闭环

每轮开发必须尽量以一条可验收的完整功能链为单位推进，不以零散改动或仅增加接口声明作为主要交付。默认覆盖：

1. 需求与 VBA 语义边界确认；
2. AST / Parser / Semantic / Runtime / Interpreter 中实际涉及的层；
3. 正常路径、边界条件、错误路径和回归测试；
4. 格式检查、完整 Go 测试、静态检查；
5. 开发状态、任务计划和会话交接记录；
6. 最终进度汇报。

若功能受参考实现、平台或宿主能力限制，必须明确标注已实现子集和未验证边界，不得将推测语义写成已兼容。

## 2. 每轮结束必须同步进度

每轮代码工作完成后，必须同时完成以下动作：

- 更新 `docs/DEVELOPMENT_STATUS.md`：记录本轮交付、涉及模块、测试覆盖、CI Run 与剩余限制；更新累计项目进度。
- 更新 `docs/DEVELOPMENT_PLAN.md`：勾选已完成任务，新增或细化下一批任务，并写清验收条件。
- 如果规则、阶段定义或兼容性口径发生变化，同步更新本文件或 `docs/ROADMAP.md`。
- 最终回复必须包含：本轮完成内容、相关提交、CI 真实状态、当前累计进度、各主要工作流的状态、下一阶段重点。

不得只汇报“本轮完成了什么”而不汇报“整个项目目前走到哪里、还差什么”。

## 3. 进度统计口径

项目进度必须可复算，不得凭主观印象给出百分比。

- 以 `docs/DEVELOPMENT_PLAN.md` 中显式的 Markdown 任务复选框为统计基准。
- 完成率 = 已完成任务数 `[x]` ÷ 当前任务总数（`[x]` + `[ ]`）× 100%。
- 只有代码、测试或明确的文档交付已完成，且有对应证据时才可勾选 `[x]`。
- 正在实现、部分实现、缺少测试、CI 未通过或兼容性尚待验证的任务必须保持未完成；可在任务文字中注明“部分实现/待差分验证”。
- 每次增加、拆分或删除任务后重新统计，并同时报告分子、分母和百分比，避免只报百分比造成误解。
- 该数值表示“当前已登记开发任务的交付完成率”，不代表 Microsoft VBA 语言兼容率、Office 兼容率或产品可发布程度。阶段完成情况、自动化测试覆盖和 Office 差分验证必须单独说明。
- 若计划清单存在重复项、过时项或任务粒度不一致，必须先整理清单并说明口径变化，不得把清单百分比包装成精确的工程量估算。

## 4. CI 与质量门禁

- 真实检查 GitHub Actions 对应提交的运行状态；不得将排队、运行中或失败描述为通过。
- 至少核对格式检查、`go test ./...` 和 `go vet ./...` 的实际结果。
- 失败时读取日志、修复根因并重新触发 CI；失败的中间提交可以保留，但最终汇报必须突出最终通过的提交或说明仍未通过。
- 若环境无法运行本地 Go 命令，不得声称本地测试通过；以仓库 CI 为准。
- 文档提交的 CI 与代码提交的 CI 分开核对。

## 5. 架构与兼容性边界

- GoVBA 是独立 VBA 语言运行时，不重复实现 Excel、Word、PowerPoint 或用户已有的 Go Office 内核。
- Office 集成通过 Host Adapter 对接外部宿主；宿主能力应通过明确协议和 capability 授权暴露。
- 不依赖 Go struct 内存布局推断 VBA/Office 文件 ABI；二进制布局必须显式定义并通过参考环境差分验证。
- 所有兼容性声明必须限定到有测试证据的具体行为；没有 Windows Office VBA 差分证据时，不得声称字节级或完整语义兼容。

## 6. 默认最终汇报格式

1. 本轮交付：功能链、代码层、测试和限制。
2. 提交记录：列出关键实现、测试、文档提交。
3. CI：列出最终代码提交对应的 Run 与 gofmt / test / vet 状态。
4. 项目进度：任务完成数 / 总数、完成率；注明统计口径。
5. 分阶段状态：前端、语义、运行时/解释器、标准库/Host Adapter、兼容性验证。
6. 下一批工作：按依赖顺序给出最重要的完整功能链。


### VBA 数组参数传递语义补充（2026-12-01）

- 不得将 VB.NET 等其他 Visual Basic 方言的数组参数规则直接套用到 VBA。
- 根据 Microsoft VBA 文档，Dim / ReDim / Static 声明的整个数组不能直接按 ByVal 传递；数组参数通常按 ByRef 传递。若需隔离数组元素修改，应通过 Variant 承载数组按值传递，或在 ByRef 参数调用点使用额外括号强制按值传递。
- 参考：<https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/array-argument-must-be-byref>。
- 对上述规则的实现必须分别测试“整个数组 ByRef”“Variant 持有数组 ByVal”“ByRef 调用点强制 ByVal”，不可混为一种深拷贝语义。

### ByRef 实参的额外括号

- 对过程调用中的 ByRef 实参，若实参表达式本身被额外括号包裹（例如 `Increment ((number))`），应先求值为临时值，不得将其解析为调用方变量的可写引用。
- 不要把普通过程调用参数列表的外层括号误判为强制按值：`Increment(number)` 与 `Increment ((number))` 的语法层次不同。
- 对数组形态 ByRef 参数，额外括号产生的临时值不得被当作原声明数组的整体 ByRef 引用；应按 VBA 兼容性规则报错，后续通过 Windows Office VBA 差分确认精确错误类别。


### Variant 复合值复制与对象引用身份（2026-12-01）

- `Variant.Clone` 应递归复制语言运行时拥有的可变复合数据（数组、UDT 字段、嵌套 Variant），避免 ByVal 值副本与源值共享可变存储。
- Clone 不应复制 Host Object 实例；对象字段应保留对象引用身份。ByVal 对象或含对象字段的 UDT/Variant，复制的是引用值而非宿主对象本体。
- Runtime Clone 单元测试不能替代 Interpreter 参数绑定测试；需分别验证底层复制契约、ByVal/ByRef 调用行为和 Windows Office VBA 参考行为。

### ByVal 复合值中的对象引用

- 对 ByVal Variant/UDT 参数，必须分别验证语言拥有的可变值字段是否隔离，以及嵌套 Object 字段是否保留引用身份；不能把“深拷贝”简单理解为递归复制所有对象实例。
- 端到端回归应同时观察调用方值字段不被修改、嵌套对象的成员调用仍作用于同一对象，并明确区分 Runtime.Clone 单测与 Interpreter 参数绑定测试。

### 多层过程调用中的参数传递验证

- ByVal/ByRef 的测试不能只观察单层调用。对复合值参数，应至少覆盖两层过程转发，并分别检查调用方、外层过程帧、内层过程帧的值是否按参数模式隔离或共享。
- 当同一个实际参数同时绑定到 ByVal 与 ByRef 形参时，必须分别断言值副本不回写、引用参数正常写回；不要把两种参数模式合并成一个“参数可变/不可变”的笼统判断。
- 对 ByRef 强类型 UDT 参数，测试实参必须通过 VBA 声明语句（如 `Dim item As Record`）建立类型元数据；仅用解释器宿主测试 API 注入一个 `UserDefinedValue` 不能代表已声明的 VBA 强类型变量。若使用宿主 API，必须显式验证其语义与 VBA 声明路径不同，不能把由缺失声明元数据触发的拒绝误判为 ByRef 绑定缺陷。


### 模块级 UDT 类型作用域与声明身份

- 不得将所有模块的 UDT 声明无差别写入一个全局名称 Map。Private Type 只在所属模块可见；Public/Global Type 才进入项目级类型命名空间。
- 类型解析必须优先查找当前模块私有/本地声明，再按 VBA 规则回退到项目公共类型；不能因为其他模块存在同名 Private Type 就让当前模块自动解析到它。
- 模块注册应先构建独立类型视图、完成全部 UDT 图验证和模块变量初始化，再原子提交模块及公共类型注册表。
- 仅比较 UDT 名称不足以判断类型兼容性。后续实现必须把稳定声明身份贯穿 Variant 值、变量存储、嵌套字段、数组元素、ByVal/ByRef 和 Function 返回；同名但来自不同 Private Type 声明的类型不得互相冒充。
- 测试必须覆盖同名 Private UDT 隔离、Public UDT 跨模块可见、Private 类型越权拒绝，以及同名不同声明的赋值/参数传递错误路径。


### UDT 稳定声明身份

- UDT 名称不是类型身份。两个模块可声明同名甚至字段结构完全相同的 Private Type；运行时必须将其视为不同声明。
- Runtime UDT Variant 应携带稳定声明身份，Clone、嵌套字段、数组元素和 ByVal 副本必须保留身份。
- Public UDT 身份归属于声明模块，所有引用模块应解析到同一身份；Private UDT 身份归属于其声明模块，其他模块不能解析或伪装成该类型。
- 赋值、ByVal、ByRef、Function 返回均应校验身份，而不只比较类型名。宿主注入且无源码声明身份的 UDT 值必须有明确兼容策略，不能静默把空身份当成任意模块类型。


### UDT 声明身份与 Environment 元数据

- Environment 的强类型 UDT 变量必须保存声明身份，而不仅是类型名；声明初始化和后续赋值都要校验身份。
- `DeclareUserDefinedType` 不得接受空 identity；没有源码声明身份的 Host 注入 UDT 不得自动满足具名 VBA UDT 声明。
- ByRef 绑定共享原变量单元时，必须保留该单元的声明类型和身份约束；ByVal 副本则必须保留 Variant 中的 UDT identity。
- 只有模块注册、嵌套字段、数组元素、参数和返回值全链路都使用相同的声明身份后，才可将 P3-18 对应任务标记完成。


### 无身份 Host UDT 的兼容边界补充

- Host 注入的 legacy UDT Variant 可能没有源码声明身份；不得因此把空身份当作任意 Private/Public UDT 的通配符。
- 仅当当前已注册类型中该名称对应唯一声明，且调用入口明确属于 Host 兼容路径时，才允许按名称兼容；若多个模块声明了同名 Private Type，空身份值必须拒绝推断。
- 由 VBA 源码声明的强类型变量、模块变量、ByRef 标量实参和 Function 返回存储必须保留并校验声明身份；Host 兼容不能覆盖这些源码声明约束。
- 复合值 Clone、数组元素默认值、嵌套 UDT 字段和 ByVal 副本均不得丢失已有身份。


### 跨 VBA Project 的类型身份

- 运行时 UDT identity 必须包含 Project、声明模块和类型三个维度；不能仅用 Project 显示名称，除非已明确保证同名项目不会同时加载。
- Project GUID 可用时优先使用 GUID；无 GUID 时项目名只是确定性回退。加载器若允许同名项目并存，必须提供 GUID 或其他稳定唯一 ID。
- `EvaluationContext.SetProjectIdentity` 必须在任何模块注册之前调用，注册模块后项目身份不可更改，避免已有 Variant/Environment 类型约束被重键。
- ProjectReferenceResolver 的跨项目类型解析必须保留目标项目的 ProjectIdentity 和原始声明模块，不得把导入符号重新归属到消费项目。

### 外部 UDT 依赖图导入事务

- 从 Project Reference 导入 UDT 依赖图时，必须先在独立 staging 类型注册表中收集并验证完整依赖图，再原子发布；不得逐节点直接写入正式 EvaluationContext。
- 任意节点解析失败、Public/Private 可见性不满足、类型声明无效、名称/identity 冲突或循环依赖时，正式上下文的 UDT 声明表与 identity 表必须保持不变。
- staging 必须复用与正式导入相同的类型声明验证逻辑；不得通过跳过验证或按简单类型名猜测来实现原子性。
- 回归测试至少覆盖“前置 Public 依赖已成功暂存、后续 Private/无效依赖失败”的情形，并验证失败后上下文仍可用于后续合法导入。
- 跨项目依赖穿透必须逐跳解析 Project Reference，并保留原始 ProjectIdentity、声明模块及引用链；禁止把二级依赖的类型身份改写为直接引用项目身份。


### 多级 Project Reference 路径解析

- A 引用 B、B 引用 C 时，必须使用显式 alias path 逐跳解析；每一跳都在该跳来源项目自己的 ProjectReferenceResolver 中查找下一层 alias。
- 最终类型必须从最终项目的 Public export view 解析，ResolvedType.ProjectIdentity、声明模块和 Symbol 必须保留最终声明来源；不得把二级依赖的类型归属改写为直接引用项目。
- 每一跳均遵守对应项目的 Public/Global、Standard Module、Option Private Module 导出边界；不能因中间项目可访问某个类型就自动将其重新导出。
- 引用路径应检测重复项目/循环，并保留可定位的 alias 链错误；未知中间 alias 不得退化为按类型名全局搜索。
- 语义层路径解析 API 的存在不代表 Interpreter 依赖图已接通；只有 staging 导入、跨项目变量实例化和参数/返回端到端测试通过后，才可更新相应计划任务。


### 跨项目 UDT 字段依赖解析规则

- 解析一个外部 UDT 的字段类型时，必须从该 UDT 的声明项目开始解析；优先查声明项目自身的 Public 导出类型，再查该项目自身的直接 Project References。
- 每次跨入一个引用项目，后续字段依赖解析必须切换到该新声明项目自己的 resolver；禁止始终使用最初调用方的 resolver，也禁止按类型名全局搜索。
- 递归节点必须保留真实 `ProjectIdentity`、`ModuleName` 和原始 Symbol；类型声明归属不能因引用链而被中间项目覆盖。
- 深层 Public/Private 边界逐跳执行；任意一跳找不到公开类型、发生歧义或循环，都必须失败并保留引用链上下文。
- 多项目依赖图继续使用 staging maps 原子导入；全部节点与字段验证成功后才能提交正式 EvaluationContext。
- 端到端依赖图通过不代表跨项目过程执行完成；ByVal/ByRef/Function 返回必须另行验证。


- 声明项目模块内的 Private 类型名称具有本地遮蔽效果；当 Public UDT 字段引用同名类型时，不得在 Private 本地类型不可导出的情况下，悄悄绑定到 Project Reference 中同名 Public 类型。必须给出可定位错误并保持导入原子性。
