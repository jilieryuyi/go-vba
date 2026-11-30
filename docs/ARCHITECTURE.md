# GoVBA 架构设计

## 1. 设计目标

GoVBA 是独立的 VBA 语言实现。架构应支持逐步扩展语言能力、验证语义兼容性，并在不依赖 Office 文档内核的前提下接入不同宿主。

首阶段采用 Tree-Walk Interpreter。先保证语义模型清晰、错误可定位、测试可验证，不提前引入字节码 VM。

## 2. 总体处理链路

```text
VBA Project / Source Files
          |
          v
     Project Loader
          |
          v
        Lexer
          |
          v
        Parser ------> AST + Diagnostics
          |
          v
   Semantic Analyzer
          |
          v
      Interpreter
          |
          +------ Runtime (Values / Types / Arrays / Objects)
          |
          +------ Standard Library
          |
          +------ Host Adapter Interface
                         |
                         v
                External Host Objects
                (Excel / Word / custom host)
```

## 3. 分层职责

- **Project Loader：** 加载项目、模块、引用和模块属性；维护模块来源及编译选项。文件系统访问通过可替换接口提供。
- **Lexer：** 将源码转换为带源位置的 Token，处理 VBA 行结构、续行、注释、字符串转义、日期字面量、类型声明字符、编译指令和语句分隔规则。
- **Parser / AST：** 将 Token 转换为结构化 AST。AST 保留源码位置以支持诊断、调试和测试，不承载运行时状态。
- **Semantic Analyzer：** 负责符号声明、作用域、名称解析、模块选项、调用签名和静态语义检查。
- **Interpreter：** 按 VBA 语义执行 AST。执行上下文包含调用栈、模块环境、局部变量、错误处理状态和宿主调用上下文。
- **Runtime：** 提供明确的值类型、类型转换、引用存储、数组、对象身份、过程调用和运行时错误。
- **Standard Library：** 以注册机制提供 VBA 内置函数、常量和运行时对象；区分纯语言能力与外部权限能力。
- **Host Adapter：** 为外部对象模型提供统一边界。核心只依赖抽象接口，不直接依赖 Excel、Word 或具体 Office 内核。

## 4. 关键语义模型

以下是设计要求，不代表已经实现：

- **值分类：** Empty、Null、Nothing、Error 必须与普通值明确区分。
- **Variant：** 保留子类型信息和 VBA 转换行为，不能简单映射为 Go 的 `any`。
- **引用：** ByRef 需要可寻址存储单元（Cell/Reference）模型，不能仅传递值副本。
- **数组：** 表达维度、上下界、动态状态及模块 Option Base 影响。
- **对象：** 对象引用、对象身份、默认成员和 Nothing 语义必须显式建模。
- **错误处理：** On Error 状态与调用过程相关；Resume 行为需要保留执行位置。
- **日期和数值：** Currency、Decimal、Date 的精度、范围和转换规则按兼容性证据实现。

## 5. 宿主边界

Host Adapter 最终至少覆盖对象成员读取/写入、方法调用、默认成员访问、枚举器/集合访问、宿主事件回调、宿主异常到 VBA Err 的映射，以及宿主能力声明与授权。

语言核心不负责实现 Worksheet、Range、Document、Paragraph 等 Office 对象。宿主适配器不得绕过解释器直接修改 AST 或运行时内部状态。

## 6. 安全模型

宏代码视为不可信输入。Go 解释器进程本身不是安全沙箱。文件、网络、进程、反射、宿主对象等外部能力必须经由可审计的 capability 接口显式授予，并支持资源限制、取消和调用审计。

## 7. 目录结构建议

```text
.
├── cmd/                  # CLI / 示例宿主入口（按需）
├── docs/                 # 架构、计划、状态和兼容性文档
├── internal/
│   ├── source/           # 源码文件、位置和诊断
│   ├── token/            # Token 定义
│   ├── lexer/            # 词法分析
│   ├── ast/              # AST 节点
│   ├── parser/           # 语法分析
│   ├── semantic/         # 符号、作用域和语义分析
│   ├── interpreter/      # AST 解释执行
│   ├── runtime/          # 值、类型、数组、对象和调用
│   ├── stdlib/           # VBA 内置能力
│   └── host/             # Host Adapter 抽象
├── testdata/             # 语法、语义和回归样例
├── tests/                # 集成与兼容性测试
├── go.mod
└── README.md
```

目录可随实现调整，但不得因目录拆分破坏分层职责。

## 8. 依赖方向

Parser 不依赖 Interpreter；Runtime 不依赖具体 Office 对象；Host Adapter 通过接口与运行时协作。避免循环依赖和全局可变状态。


## 9. 项目模型边界

`internal/project` 位于源码 AST 与语义分析之间，负责聚合一个 VBA Project 内的模块、项目引用和模块级元数据。Project/Module/Procedure/Class 是 AST 的组织视图，不负责名称解析、作用域、变量存储或运行时对象身份。模块保留原始 `*ast.Module` 与源文件路径；过程条目引用 `*ast.ProcedureDeclaration`；Class 视图只从 Class/Document/Form 模块派生。语义符号表由后续 `internal/semantic` 层建立，不反向修改 AST。


## 10. 语义符号层边界

`internal/semantic` 管理符号声明和作用域，不修改 AST 节点，也不承载运行时值。名称键按 VBA 语言规则进行大小写不敏感规范化；作用域查找先查当前作用域，再沿父作用域向上查找。局部遮蔽由查找顺序体现；同一作用域的重复声明由 Declare 操作拒绝，Property Get/Let/Set 是受约束的同名访问器组。Project 层负责组织模块，Semantic 层负责把声明映射为符号并执行名称解析。


## 11. 当前语义层实现边界

`internal/semantic` 已提供基础 Scope/Symbol 和 Project 声明索引。它目前只建立可见性链和声明索引，不执行 VBA 类型检查、Option Explicit 检查、调用签名匹配或运行时值读写。过程参数进入过程作用域；模块级声明进入模块作用域；UDT 字段进入独立类型作用域。局部变量语句解析和过程内声明收集补齐后，再扩展为完整过程作用域构建。


## 12. 名称解析当前边界

当前 `ResolveExpression` 只绑定词法标识符和 `New` 的类型名；未解析引用保留为空绑定，供 Option Explicit 和语义诊断阶段判定。MemberExpression 的成员名不进入词法作用域查找：只解析显式接收者，成员存在性、可访问性、默认成员和宿主成员解析由后续对象语义与 Host Adapter 处理。限定模块成员通过模块作用域本地索引查询，不自动回退到项目级同名项。


## 13. 语句引用收集边界

`ResolveStatements` 递归收集当前 AST 已支持语句中的词法引用。循环变量、ReDim/Erase 名称被记录为待解析引用，不在此阶段隐式声明。With 的首层隐式成员 Receiver 为 nil，因此不会被误判为局部标识符；宿主成员解析仍在对象语义层完成。过程体内 Dim/Static/Const 现通过 LocalDeclarationStatement 进入 AST；语义构建器递归扫描控制流语句，将局部变量和常量登记到 ProcedureScope。Static 生命周期、声明位置限制、访问修饰符约束及 Option Explicit 诊断尚未实现。


## 14. 过程局部声明建模

过程体中的 `Dim`、`Static` 与 `Const` 由 `ast.LocalDeclarationStatement` 承载，其内部复用模块声明节点，以避免复制变量/常量声明的数据模型。语义阶段递归遍历过程体及嵌套控制流，将局部变量和常量注册到同一个 ProcedureScope；VBA 的过程局部声明不因其语法位置位于 If 或循环块内而形成独立词法作用域。语义 Symbol 保留局部声明的 Static 标志，供后续执行环境选择正确的存储策略；该实现只建立静态符号索引，不代表 Static 变量的跨调用存储生命周期已经实现。

## 15. 模块成员可见性与跨模块解析

语义 Symbol 保存声明的 AccessModifier 和所属模块名。当前模块查找优先使用本模块声明；跨标准模块的非限定查找仅纳入显式 Public/Global 成员，并在多个模块导出同名标识符时返回歧义错误。标准模块限定查找允许同模块访问 Private 成员，跨模块仅允许公开成员。Class/Document/Form 模块不参与标准模块的全局导出；类成员必须通过对象实例进行成员解析，不能按模块级全局名称处理。

符号索引现在通过 `EffectiveAccess` 计算默认可见性：模块级变量和常量默认 Private；Sub/Function/Property 默认 Public；Enum、UDT、Event 与 Declare 当前按 Public 默认值建模；显式修饰符保持不变。标准模块跨模块非限定解析使用计算后的访问级别，因而默认 Public 过程可见、默认 Private 变量/常量不可见。该默认规则依据 Microsoft VBA 作用域文档建立，其他声明类别仍需持续以参考行为样例校验。

`DiagnoseDeclarationAccess` 增加两类结构性诊断：SEM008 限制 Friend 只能修饰类/窗体模块过程；SEM009 限制类/窗体模块常量为 Private。项目级 `AnalyzeProjectSemantics` 汇总这些诊断。Friend 的实例访问和类实例成员解析仍依赖上游提供目标类类型；Option Private Module、事件过程自动 Private、引用项目访问控制及 Property Get/Let/Set 访问级别一致性尚未实现。该层仍不解析对象成员或调用宿主对象。

## 16. 类实例成员可见性解析

`ProjectScopes.ResolveClassInstanceMember` 以调用方模块、目标类模块和成员名为输入，专门处理通过类实例访问成员时的项目内可见性：Public 成员可由项目内其他模块访问；Friend 仅在目标为类过程声明时对同项目模块开放；Private 与 DefaultAccess 当前仅允许声明类模块自身访问。该 API 要求上游已确定接收者的类模块，不负责推导表达式类型，也不代表完整对象成员解析已经实现。Global 不作为类实例成员的跨模块导出修饰符。DefaultAccess 的 VBA 默认规则、非法修饰符诊断、跨项目可见性及属性访问器组一致性仍待实现。


## 17. 模块级 Option 语义

`semantic.ModuleOptions` 表示单个模块的 Option Explicit、Option Compare 和 Option Base 配置。`AnalyzeModuleOptions` 以 AST 中保留的 OptionStatement 为输入，验证重复项、未知选项和非法值，并返回带源码范围的语义诊断；`AnalyzeProjectOptions` 按模块分别计算配置。默认配置为 Explicit Off、Compare Binary、Base 0。Compare Database 作为独立模式保留，但实际数据库排序规则属于宿主能力，不由当前语义前端模拟。当前配置模型尚未接入字符串比较执行、数组分配和 Option Explicit 未声明名称诊断。


## 18. Option Explicit 名称诊断边界

`DiagnoseUndeclaredIdentifiers` 对名称绑定结果执行 Option Explicit 检查；仅在模块 Explicit 为 On 且词法引用未解析时生成 SEM007。`ResolveAndDiagnoseOptionExplicit` 将语句引用收集与该检查连接起来。Me 被视为内建类引用而排除。项目级入口 `AnalyzeProjectSemantics` 会构建独立的 VBA 内置名称父作用域，并将模块 Option 配置、声明表达式和过程体引用诊断汇总到同一结果。当前内置目录只登记一批常见基础类型、常量和函数名，用于避免明显的未声明名称误报；它不提供函数签名或运行时实现。引用项目/Type Library 导入、完整标准库目录、跨模块公开成员在该项目级入口中的完整名称绑定仍待实现。Option Explicit Off 目前只跳过 SEM007，不代表运行时已支持隐式变量创建。


## 19. 项目级 Option Explicit 分析入口

`AnalyzeProjectSemantics` 是当前项目语义分析的集成入口：先建立项目、模块、过程和 UDT 作用域，再为模块计算独立的 Option Explicit/Compare/Base 配置，最后对声明表达式和过程体引用执行 Option Explicit 诊断。模块作用域通过父链访问独立的 VBA 内置名称作用域，因此局部或模块声明仍可按正常遮蔽规则覆盖内置名称。

`RegisterVBABuiltins` 当前登记常用内置类型、常量和函数名称；这是一份用于名称解析的保守清单，不包含完整参数签名、重载规则、版本差异或函数实现。名称出现在该清单中只意味着语义分析不会把它直接判为未声明，不意味着解释器能够执行该函数。引用项目和 Type Library 的名称导入尚未接入项目级分析入口。

项目级诊断覆盖模块级变量类型和数组边界、常量类型及初始化表达式、Enum 成员值、UDT 字段类型和数组边界、过程返回类型/参数类型/默认值/数组边界、Event/Declare 参数，以及过程体和局部声明中的表达式。当前仍不执行完整的类型检查、调用签名校验、跨项目引用绑定或运行时隐式变量创建。


## 20. 默认访问级别与声明修饰符验证

`EffectiveAccess(moduleKind, declaration)` 将 AST 中的 DefaultAccess 转换为用于名称解析的有效访问级别。当前规则：模块级变量和常量默认为 Private；普通过程默认为 Public；Enum、UDT、Event 与 Declare 当前按 Public 默认值处理。显式 Public、Private、Friend、Global 不在此步骤改写。

`DiagnoseDeclarationAccess` 对已知非法组合生成 SEM008/SEM009。Friend 只能用于类模块或窗体模块中的过程；Friend 变量、常量和标准模块过程均报告 SEM008。类模块和窗体模块中的常量必须为 Private，显式 Public/Global 报告 SEM009。项目级分析会统一汇总这些诊断。

事件处理过程的自动 Private 默认规则需要结合宿主事件元数据/属性信息识别，当前 AST 尚无可靠标记，暂不根据过程名猜测。Option Private Module、跨项目引用的导出可见性和 Property 访问器组访问级别一致性仍待实现。


## 21. Property 访问器可见性一致性

同一模块中同名的 Property Get/Let/Set 由 Scope 层组成一个受约束的访问器组。语义分析使用 `EffectiveAccess` 比较访问器的有效访问级别，而不是直接比较 AST 中的修饰符，因此省略访问修饰符的默认 Public 与显式 Public 等价。访问级别不一致时报告 SEM010。该检查仅覆盖可见性一致性，不代表已完成 Property 参数类型、索引参数、Let/Set 最后一个值参数或 Get 返回类型的兼容性检查。


## 22. Option Private Module 配置边界

`ModuleOptions.PrivateModule` 保留 Option Private Module 的模块级配置。当前 Parser 的通用 OptionStatement 结构可表示 Option Private Module（名称为 Private、值为 Module），语义分析负责校验其完整形式并报告 SEM011。该标志目前仅被计算并保存在 ProjectAnalysis.ModuleOptions 中；项目引用解析、跨项目公开成员导出过滤尚未实现，因此不能将此配置解释为已经实施了外部访问隔离。


## 23. 已加载项目引用图

`project.Reference` 可选择持有 `Target *Project`，表示当前进程中已经加载的 VBA Project；`Reference.Name` 是导入方使用的引用别名，不要求与目标项目显示名称一致。通过 `AddProjectReference` 注册该关系，`FindReference` 按 VBA 标识符大小写不敏感规则查找。引用图允许出现环，因为项目间引用关系不应由容器层擅自拒绝；语义遍历必须维护 visited 集合，避免递归循环。

该模型只建立引用图，不意味着目标项目符号已导入当前项目。下一阶段由 Semantic 层建立跨项目导出视图：先过滤目标模块的有效访问级别和 `Option Private Module`，再执行引用优先级、限定项目名解析和歧义检测。无 `Target` 的 Reference 继续表示尚未加载的外部项目或 Type Library 元数据。Project 层不解析类型库文件，也不依赖 Office 内核。


## 24. 跨项目导出视图

Semantic 层通过 `BuildProjectExportView` 从项目内部作用域构建独立的对外符号视图。该视图只收录标准模块中的 Public/Global 声明，并依据 `EffectiveAccess` 处理默认访问级别；`Option Private Module` 会排除整个模块的跨项目导出，但不修改模块自身的 Scope。类模块成员不作为项目级 unqualified 导出，因为其访问需要对象实例语义。

导出视图目前是只读快照，尚未接入引用方的名称解析。引用项目绑定、引用顺序、同名冲突诊断及限定项目别名解析仍属于后续任务。


## 25. Host 对象成员访问协议（首版）

Runtime 的 Object 保持不透明，不将 Office 类型或具体宿主依赖引入语言核心。宿主对象可按能力实现以下可选接口：

- runtime.MemberReader：无索引参数的成员读取，对应 obj.Name。
- runtime.MemberInvoker：方法调用或带索引参数的成员调用，对应 obj.Run(...)、obj.Item(...)；参数表达式由解释器求值，成员解析/重载由宿主适配器负责。
- runtime.MemberLetWriter：值语义成员写入，对应 obj.Name = value / Let obj.Name = value。
- runtime.MemberSetWriter：对象引用成员写入，对应 Set obj.Name = objectRef。

接口按能力拆分，宿主对象不必实现其不支持的操作。解释器负责 VBA 表达式求值、Let/Set 语义分流和错误传播；适配器负责名称解析、宿主类型转换、索引器/默认成员映射、Office 对象行为与权限检查。

当前首版限制：
- 仅支持无参数点成员读取；参数化属性读取通过 MemberInvoker。
- 成员调用暂不支持命名参数和 ByRef 参数。
- 成员写入暂不支持带索引参数的 Property Let/Set（例如 obj.Item(1) = value）。
- 该协议是外部 Host Object Model 的接入边界，不等同于 VBA Class Module 中 Property Get/Let/Set 过程的实例化和执行。后者仍需要类实例、字段存储、访问器签名匹配和对象生命周期模型。
- 不提供反射式任意 Go 方法调用；宿主必须显式实现并暴露允许的成员能力。


## 26. VBA Class Module 实例与 Property 运行时（首版）

Class Module 由宿主加载器解析后，通过 EvaluationContext.RegisterClassModule 注册；`New ClassName` 通过类注册表创建独立实例。每个实例持有独立 Environment，字段默认值及声明类型按变量声明初始化。实例以不透明 runtime.Object 暴露，并实现 MemberReader、MemberInvoker、MemberLetWriter、MemberSetWriter。

Property Get 在无参数成员读取时执行，并将过程名作为返回变量；Property Let 由普通成员赋值触发；Property Set 由 Set 赋值触发。类内过程执行时临时安装实例字段环境和类成员过程视图，过程帧仍使用既有调用帧机制。Property Get/Let/Set 同名访问器允许共存，但同一访问器类别重复注册会报错。

当前限制：类模块需显式注册；类字段数组仍未实现；Class Module 的 WithEvents 自动绑定已有首版。类访问控制已在成员协议执行路径检查 Private/Default 与 Public/Friend；Friend 的可见范围目前等同于单个 EvaluationContext 的项目运行域，尚未建立多 Project 的 Friend 隔离。类方法已支持命名参数、Optional 默认值、ParamArray，以及标识符/成员/索引 Property/一维 Variant 数组元素的 ByRef 左值。默认成员通过 VB_UserMemId=0 识别，显式 obj(index) 读写已接入；VBA 完整隐式默认值求值、缺省索引参数和多态重载解析仍待实现。事件目前提供 GoVBA 类实例间的同步 RaiseEvent 与宿主 SubscribeEvent API，不等同于 VBA WithEvents 或 Office/COM 事件连接。类实例通过所属 EvaluationContext 执行成员过程，因此同一 EvaluationContext 不支持并发执行；并发执行需每个执行流使用独立上下文或后续引入显式执行状态隔离。


索引属性写入通过 IndexedMemberLetWriter / IndexedMemberSetWriter 能力接口接入。解释器对 `obj.Item(index) = value` 先求值接收对象和索引实参，再将赋值 RHS 作为访问器最后一个参数传递；类实例据此执行对应 Property Let/Set。该能力与普通成员写入接口分离，宿主对象可按需实现。


## 27. Class Module 生命周期与类类型引用

实例化过程在字段环境创建并完成字段默认值初始化后调用无参数 `Class_Initialize`。初始化过程抛出运行时错误时，New 表达式失败，不会向调用方暴露半初始化实例。已注册类名可用于类字段、局部变量及过程返回类型；此类引用默认值为 Nothing，引用赋值仍使用 Set 语义。

GoVBA 当前通过 `EvaluationContext.ReleaseObject` 提供确定性显式释放。释放会至多调用一次无参数 `Class_Terminate`，并将实例标记为 disposed；之后所有经成员协议进行的读、写和调用都会失败。重复释放安全且无副作用。

该 API 是当前解释器生命周期管理的明确边界，不宣称实现了 VBA/COM 的完整引用计数、最后引用释放、循环引用回收或宿主终结时机。运行时不依赖 Go finalizer 模拟 VBA 语义，因为 finalizer 的执行时间和顺序不可保证。宿主集成层应负责在对象所有权确定后调用 ReleaseObject；将来若要支持 VBA 变量别名和自动 Set Nothing 释放，必须先建立显式对象引用/所有权模型。


### 类成员调用参数绑定补充

类实例方法调用走独立的 AST 参数绑定路径：位置参数和命名参数按参数声明匹配；Optional 参数的默认表达式在调用方上下文求值；Optional Variant 无默认值时传递 Missing。ByRef 参数目前要求实参为简单标识符，并绑定调用方 Environment 中稳定的变量单元，因此过程体中的写入会回写调用方。属性表达式、数组元素、成员链和任意表达式暂不作为 ByRef lvalue 接受；ParamArray 暂不支持。此限制是有意的，避免将 ByRef 错误实现为值复制。


### Me 当前实例上下文

执行类实例成员过程时，EvaluationContext 临时绑定当前对象；`Me` 通过该上下文解析为当前 classInstance。成员过程返回后恢复先前的对象上下文，因此嵌套的同上下文类调用不会覆盖外层 Me。类外访问 Me 会报未知标识符错误。当前 Me 通过已有成员协议进行访问；默认成员、WithEvents 事件接收器和跨执行流上下文隔离仍未实现。


## 28. 类成员访问、ByRef 左值、默认成员与事件分发

### 访问控制
`classDefinition` 保留字段访问级别和过程声明。成员协议入口在外部读取/调用/赋值前执行访问检查：类字段省略修饰符按私有处理；Private 方法/Property 仅可由同类实例过程调用。检查依赖当前执行实例上下文，而不是只依赖语义阶段诊断，因此通过宿主 API 直接访问也受约束。Friend 当前按单个 EvaluationContext 的项目运行域开放；多 Project 的 Friend 边界仍需单独建模。

### ByRef storage cell
`Environment` 的变量单元可携带 read/write 回调。普通变量仍使用内存单元；Property、宿主成员、索引成员和数组元素通过 proxy cell 暴露稳定左值。过程帧用 BindReference 绑定该单元，写入时由 proxy 回调转发到原成员 Setter 或数组元素，避免以临时值冒充 ByRef。数组元素代理支持按已分配 bounds 访问多维数组；索引 Property/宿主对象需同时实现相应读取与写入能力。数组固定/动态 bounds 由 Variant 持有，模块级数组声明和宿主 SAFEARRAY 互操作尚未接入。

### ParamArray 与默认成员
类过程参数绑定器与普通过程的规则保持一致：ParamArray 仅允许末尾 ByVal Variant，剩余位置实参封装为 Variant Array；Optional 默认表达式由调用方上下文求值，Optional Variant 无默认值时传递 Missing。类模块通过成员 Attribute 的 `VB_UserMemId=0` 声明默认成员；当前接入 `obj(index)` 读取和 `obj(index)=value` 写入，且实际仍走普通 Property Get/Let/Set 过程调用器。裸对象值在所有表达式上下文中的默认成员隐式转换尚未完成。

### Event 声明与分发
Class Module 注册 EventDeclaration 后，可由宿主通过 `EvaluationContext.SubscribeEvent` 订阅。类实例过程中的 `RaiseEvent` 根据声明签名检查参数并同步调用订阅者；订阅者收到 Variant 防御性副本，取消函数幂等。一次派发固定开始时的监听器 ID 上限，避免回调中新订阅者加入当前派发轮次。该接口用于 GoVBA 类对象的宿主侧订阅，并未实现 VBA `WithEvents` 字段、自动匹配事件处理过程、事件对象引用生命周期或 Office/COM 事件源桥接。

### 实例作用域与终结
EvaluationContext 保留项目根 Environment。类实例字段环境以项目根作用域为父级，不能捕获创建实例时的调用过程帧；因此对象在创建者过程返回后仍只看见项目级变量和自己的字段。Class_Terminate 执行期间实例保持可用，终结过程返回后才转入 disposed 并清理事件订阅。此处仍是显式 ReleaseObject 生命周期，不模拟 COM 引用计数。


## 29. 数组 bounds、ReDim 与 Erase

数组 Variant 除展平的元素存储外，还保存每一维的 inclusive lower/upper bounds 与元素默认值。索引从左到右按 row-major 方式计算；解释器在数组读取、写入和 ByRef 左值解析时统一求值所有 subscript，并校验维度数和每维 bounds。runtime.Array([]Variant) 仍构造一维零基数组，适用于 ParamArray 等运行时构造场景；VBA 声明数组由 ArrayWithBounds 创建。

过程局部 Dim a() 创建未分配动态数组；带 bounds 的 Dim a(...) 创建固定数组。省略某一维 lower bound 时使用当前模块 Option Base。ReDim 仅适用于动态数组；ReDim Preserve 首版要求维度数和 lower bounds 保持不变，非最后一维 upper bound 不可变化，只允许调整最后一维 upper bound 并复制重叠元素。Erase 对固定数组恢复声明元素默认值、保留 bounds；对动态数组取消分配但保留元素默认类型。

数组元素赋值先执行 VBA Let/Set 分流，再由数组默认元素类型执行值转换。Variant 数组保留输入子类型；Object/Nothing 元素要求 Set。数组声明入口已接入过程局部 Dim、标准模块变量和 Class Module 实例字段；每个类实例的数组字段拥有独立 bounds/storage，类模块 Option Base 用于缺省 lower bound。完整 LBound/UBound/Array 之外的 VBA 数组内置函数、外部语句直接以 obj.ArrayField 为 ReDim/Erase 目标、SAFEARRAY/宿主数组互操作和完整 VBA Preserve 兼容仍待接入。多维 ReDim Preserve 当前仅为有测试的受限子集。

## 30. WithEvents 与事件源能力协议

runtime.EventSource 将事件订阅能力作为可选运行时接口暴露给解释器，不要求语言核心依赖具体 Office/COM 类型。GoVBA Class Module 本身实现该协议；宿主对象可由 Host Adapter 显式实现，桥接自身事件源并返回幂等取消订阅函数。

Class Module 的 WithEvents 字段只接受 Set 语义。字段绑定 EventSource 后，运行时按字段名_事件名在接收类声明中发现 Sub 处理过程，并把源事件回调路由到该接收实例的过程帧。新源绑定成功后才替换旧订阅；Set Nothing、源对象替换、接收实例初始化失败或 ReleaseObject 都会取消旧订阅。generation token 用于忽略已失效绑定的迟到回调。

此实现是 GoVBA 类模块的事件自动绑定首版：不代表标准模块、Document Module、UserForm 的自动事件过程发现已完成；未实现 Office Type Library/COM 连接点、事件过程签名的完整 VBA 兼容校验、WithEvents 变量别名/引用计数，以及跨线程事件调度。同一 EvaluationContext 仍不支持并发执行。


## 31. 模块运行环境与模块级变量

RegisterModule 在注册每个具名模块时创建独立 moduleRuntime，其中保存模块变量 Environment 和经 AnalyzeModuleOptions 验证的模块 Options。模块变量与常量在该环境初始化；模块过程登记所属 moduleRuntime。执行过程时，新的过程帧以所属模块 Environment 为父环境，因此模块变量可被本模块过程读取和赋值，局部变量仍在过程帧中遮蔽模块变量。不同模块可拥有相同变量名而不发生存储冲突。

ExecuteModule 为宿主提供显式执行模块语句列表的入口，临时安装该模块变量环境和 Options，并在结束或报错时恢复执行上下文。类模块也保存自己的 ModuleOptions，类成员过程执行时临时应用类模块选项。

当前限制：过程名称仍保存在 EvaluationContext 的全局大小写不敏感过程表中，不同模块的同名过程仍会冲突；尚未实现 ModuleName.Procedure 限定调用、项目级 Public/Private 模块变量可见性导出、模块引用优先级和 Option Private Module 对运行时解析的过滤。模块环境的建立不等同于完整 VBA Project/Module 名称解析。

## 32. Array、LBound 与 UBound

Interpreter 对 Array(...) 进行实参求值并创建一维 Variant Array；其下界使用当前执行模块的 Option Base。为了避免改变既有 Go Runtime API，runtime.Array 仍保持零基数组构造，新增 ArrayWithLowerBound 提供可指定下界的构造入口。

LBound(array[, dimension]) 和 UBound(array[, dimension]) 从数组保存的多维 bounds 获取指定维度的 lower/upper bound，dimension 从 1 开始且省略时默认为 1。未分配动态数组、非数组实参、维度越界和非法实参会返回运行时错误。

目前该内置函数集合只覆盖 Array/LBound/UBound 的基础位置参数子集；尚未实现 IsArray、Array 与 SAFEARRAY/Excel Range 的互操作、命名/缺省参数完整规则、动态数组全部边界行为，以及将内置函数统一迁入完整标准库签名注册表。


## 33. 模块过程命名空间与可见性

有名模块在 moduleRuntime 中保存自己的过程声明表。注册时先在模块内检查同名声明，再把过程加入其所属模块；不同模块可声明相同过程名。限定调用 ModuleName.Procedure(...) 直接选择指定模块的过程声明和 moduleRuntime，随后复用通用参数绑定器与过程帧执行器。

为保留现有的简写调用体验，EvaluationContext 仍维护唯一名称的快捷索引。注册到第二个模块的同名过程会从快捷索引移除，并标记为 ambiguous；未限定调用此名称会报告 ErrAmbiguousProcedure。当前模块内部过程调用优先当前 moduleRuntime 的本地声明，因此同模块 Private 过程可正常调用。若名称不在当前模块定义，则再查唯一快捷索引，并根据 EffectiveAccess 检查目标过程是否允许跨模块访问。

Private 模块过程只能由其所属模块调用；Public/Global 按模块默认访问规则允许跨模块调用。匿名模块没有可写入源代码的限定名，因此继续拒绝跨匿名模块的同名过程注册，避免出现无法消歧的隐藏命名空间。

模块调用帧设置 currentModule，嵌套调用时恢复调用方身份。执行类实例成员过程时清除标准模块 currentModule，避免将标准模块的 Private 访问权错误带入类对象上下文；类自身成员依然由 classInstance 的实例可见性逻辑处理。

模块命名空间现已覆盖 `ModuleName.Procedure(...)`、`ModuleName.PublicVariable`、`ModuleName.PublicConstant`、`ModuleName.PublicArray(index...)` 的读取和数组写入。Private 模块变量/常量只有当前模块过程或 ExecuteModule 可访问；常量写入由环境存储单元拒绝。数组元素 lvalue 也可用于 ByRef 绑定。模块级 Property、UDT/Enum 限定成员、跨 Project 模块变量导入/导出及引用优先级仍待实现。Option Private Module 不限制同一 Project 内的 Public 成员；跨 Project 导出过滤应由 Project Reference/export view 层实现，尚未接入运行时。快捷未限定索引也不是完整 VBA 名称解析器；它只对唯一过程名称提供当前项目上下文中的简写调用。


## 34. 限定模块成员变量与数组

moduleRuntime 除过程表外还保存模块变量/常量的有效访问级别。注册时按声明元数据建立成员目录，但值仍由该模块 Environment 的真实变量单元管理。表达式求值遇到 `ModuleName.Member` 时，EvaluationContext 的模块成员 resolver 先识别模块名，再按访问级别取得变量单元并读取其当前值；普通宿主对象成员解析仍走既有 Object 能力接口。

模块变量赋值和常量写入复用变量单元的 `assignValue`，因此保留类型转换、Set/Let 约束和常量不可写规则。`ModuleName.Array(index...)` 读取复用 ArrayAt；对应赋值和 ByRef 左值通过同一模块变量单元构建数组元素代理，复用 bounds、元素类型和数组赋值语义。

Private 模块成员只在 currentModule 与声明模块相同时开放；Public 成员可在当前 EvaluationContext 的其他已注册模块中限定访问。Option Private Module 是跨 Project 导出限制，不应阻止同一 Project 内的 Public 模块成员访问。由于当前 Runtime 还没有多个 Project 的执行身份，Option Private Module 的跨 Project 过滤尚未在此处实现，需交由 Project Reference/export view。


## 35. Public 模块变量的无限定名称解析

findVisibleVariable 将 Public/Global 模块成员的无限定查找集中在 Interpreter 层实现：先按当前 Environment 的父子链查找，确保过程局部变量、模块变量和宿主显式注入的项目变量优先；只有词法查找返回 ErrUnknownVariable 时，才扫描已注册模块的成员目录，收集同名 Public/Global 变量或常量。

只有一个 Public/Global 候选时，返回该模块的真实变量单元；多个候选时返回 ErrAmbiguousIdentifier，不依赖 Go map 或模块注册顺序作隐式选择。Private 成员不参与跨模块候选查找；调用者处于其所属模块时，该 Private 单元仍可由当前模块 Environment 正常解析。

普通表达式读取、赋值语句、数组调用、数组元素赋值、ByRef lvalue、ReDim 和 Erase 统一使用该可见变量解析器。数组元素代理捕获声明模块的原始变量单元，因此对数组元素的 ByRef 修改和重新分配仍写回正确的模块环境。常量单元继续由 Environment 的 constant 标志拒绝写入。

该查找范围只覆盖一个 EvaluationContext 内已注册的模块。跨 Project 的引用优先级、Public 导出视图、Option Private Module 过滤和同名公共成员消歧尚未接入运行时；模块 Property、UDT/Enum 和外部 Type Library 成员也不由此机制覆盖。


## 36. Class Module 数组字段

类定义保留 `VariableDeclarator.IsArray` 和各维 bounds。创建对象时，运行时临时安装该类实例字段 Environment 与类模块 Option，再初始化字段；因此显式 bounds 表达式和省略 lower bound 的 Option Base 都在类模块上下文中求值。动态数组字段保存未分配的 Array Variant 与元素默认类型；固定数组字段在实例化阶段分配 bounds 和元素存储。不同实例拥有不同字段 Environment 和不同数组存储。

类方法执行期间，字段 Environment 是当前 Variables。既有 ReDim/Erase 执行器因此可以直接处理字段标识符：动态数组可重新分配或清空，固定数组不允许 ReDim，Erase 固定数组恢复声明元素默认值。`invokeCall` 对未匹配到过程/Property 的索引成员访问回退到数组字段读取；`InvokeMember`、`LetMemberWithArguments` 和 `SetMemberWithArguments` 对数组字段提供索引读取和 Let/Set 写入，并复用字段访问级别检查、Variant bounds 与元素类型转换。

数组字段元素可通过 `resolveLValue` 建立 ByRef proxy。proxy 绑定数组字段的稳定 Environment variable cell；写入时读取当前数组 Variant、按索引更新元素，再将数组值写回原字段单元。因此即使调用过程中数组被重新分配，ByRef 写回仍作用于字段当前持有的数组，而不是某次读取的副本。

当前边界：ReDim/Erase Parser 目标仍是简单标识符，外部调用方不能直接写 `ReDim obj.ArrayField(...)` 或 `Erase obj.ArrayField`；应通过类方法管理字段数组。类字段数组的整数组赋值/复制语义、默认属性/Property 与数组字段重名冲突、SAFEARRAY/Office Range 数组适配、完整 VBA Array/IsArray/Filter 等数组内置函数及完整 Preserve 兼容性仍待实现。WithEvents 字段仍禁止数组声明。


## 37. Procedure Static 局部存储

每次过程调用仍创建独立的参数/返回值调用帧；Static 局部变量则放在一个持久 Environment 中，并作为该调用帧的父环境。这样 ByVal/ByRef 参数和 Function 结果不会意外跨调用残留，而 Static 变量可以通过普通词法查找访问。

对于普通过程，只有 `Static` 声明的变量被放入持久环境；普通 `Dim` 声明仍进入本次调用帧。对于 `Static Sub` / `Static Function`，该过程体中的 `Dim` 和 `Static` 变量都会写入持久环境。持久环境中的变量在重复执行声明语句时不会重新初始化；Static 数组因此可以保留其分配状态和元素内容。

存储归属由过程声明决定：标准模块过程的 Static Environment 保存在对应 moduleRuntime，并按规范化过程名索引；Class Module 实例方法的 Static Environment 保存在该 classInstance，并按过程名索引；未绑定模块的宿主过程以 EvaluationContext 和过程声明指针为生命周期边界。不同模块/类实例的同名过程不会共享 Static 数据。`ReleaseObject` 在执行完 Class_Terminate 后清空该实例的 Static Environment。调用进入和退出时，EvaluationContext 保存/恢复当前 Static Environment 与 Static Procedure 标志，确保递归和嵌套调用采用正确的持久存储。

标准模块可通过 `EvaluationContext.ResetModuleStaticLocals(moduleName)` 重置单个模块，或通过 `EvaluationContext.ResetAllModuleStaticLocals()` 重置所有已注册标准模块的过程 Static 局部环境。下一次调用会惰性创建新的存储；这些操作不重置模块级变量，也不影响类实例的 Static 状态。为避免当前调用继续持有旧 Environment、而嵌套调用却切换到新 Environment，两个 API 在解释器语句执行或过程调用期间均返回 `ErrResetDuringExecution`。它们是模块过程存储的窄范围重置原语，不等同于 VBA IDE 的完整 Project Reset 行为。

该实现覆盖 VBA Static 变量与 Static Sub/Function 的基础存储生命周期。尚未实现完整 Project Reset、`Static x As New Class` 首次引用自动实例化、全部 UDT/固定长度字符串初始化规则、完整 Static Property Let/Set accessor 行为和宿主执行会话销毁策略。Microsoft Learn 对应参考：[Static statement (VBA)](https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/static-statement) 与 [Understanding the lifetime of variables (VBA)](https://learn.microsoft.com/en-us/office/vba/language/concepts/getting-started/understanding-the-lifetime-of-variables)。


## 30. Resume 语句恢复语义

`Resume`、`Resume Next` 与 `Resume label` 是三种不同的错误恢复位置：
- `Resume` 将程序计数器恢复到触发错误的语句，允许处理程序先修正状态再重试。
- `Resume Next` 从触发错误的语句之后继续执行。
- `Resume label` 按大小写不敏感规则跳转到当前执行语句列表中的指定标签。

三种形式都要求当前存在活动错误处理程序；执行 Resume 后处理程序退出活动状态。Resume label 若在当前执行语句列表中找不到目标，会返回明确的运行时错误。标签的作用域仍受当前 Execute 语句列表限制；跨过程 Resume 和完整 VBA Err 状态尚未实现。


## 31. Err 运行时对象与错误状态

每个 `EvaluationContext` 拥有独立的 Err 状态，避免多个解释器实例之间共享可变错误信息。通过内建标识符 `Err` 暴露对象成员：
- `Number`、`Description`、`Source` 支持读取和赋值。
- `Err.Raise number[, source[, description]]` 产生 `runtime.RuntimeError`，并记录 VBA 错误编号、来源和描述。
- `Err.Clear` 清除上述三个字段。
- 解释器捕获运行时错误时更新 Err；已有 `runtime.RuntimeError` 的编号、描述和 Source 被保留。当前通用 Go 错误映射只是首版策略，不代表完整 VBA 错误编号表。

Err 是语言运行时对象，使用 `runtime.MemberReader`、`MemberLetWriter`、`MemberInvoker` 通用对象协议；Office Host Adapter 不需要直接依赖 Err 的实现。HelpFile、HelpContext、LastDllError、完整错误号映射以及宿主异常分类仍待后续迭代。


Err 的无参数方法也支持 VBA 常见的无括号语句形式（例如 `Err.Clear`）。解释器将独立成员表达式语句作为无参数成员调用处理；这同时适用于遵循通用 MemberInvoker 协议的宿主对象，不是 Err 专属语法分支。


## 32. Err 对象帮助信息扩展

Err 运行时对象现提供五个可写属性：`Number`、`Description`、`Source`、`HelpFile`、`HelpContext`；`LastDllError` 提供只读值（当前没有 Declare/DLL 调用子系统，返回 0）。`Err.Raise` 支持最多五个位置参数，后两个参数分别填充帮助文件和帮助上下文。`Err.Clear` 清空 Number、Description、Source、HelpFile 和 HelpContext。`runtime.RuntimeError` 保留 HelpFile/HelpContext，使错误在过程和宿主边界传播时不丢失帮助元数据。

当前仍未实现 Declare/DLL 调用，因此 LastDllError 只是只读占位语义，不应宣称已经能够报告真实系统 DLL 错误码。


## 33. 过程调用中的错误处理状态隔离

`invokeProcedureDeclaration` 在进入被调用过程时保存调用方的 `On Error Resume Next`、错误处理标签、handler-active 标志、Resume 索引和执行深度；被调用过程以独立的错误处理状态执行，返回时恢复调用方状态。这样被调用过程的 `On Error Resume Next` 不会意外改变调用方后续语句的错误策略。

未被子过程自身处理的运行时错误作为普通错误返回到调用表达式所在语句，由调用方当前活动的 `On Error` 策略决定是否捕获。子过程错误处理程序自身发生错误时，也会退出子过程并向调用方传播；调用方处理程序可继续接管。Err 对象状态仍属于同一个 `EvaluationContext`，因此错误信息可以跨过程边界观察。

当前该行为以嵌套过程集成测试覆盖。Resume 的恢复点仍属于处理错误的当前过程语句列表；不支持从调用方处理程序直接恢复到已退出子过程内部的语句。完整 VBA 错误调用栈、源码位置链和宿主异常分类仍待实现。


## 34. 结构化运行时错误上下文

`runtime.RuntimeError` 除 VBA 错误编号、描述、Source、HelpFile 和 HelpContext 外，现可携带 `Location` 与 `CallStack`。Location 是发生错误的 AST 语句源范围；CallStack 是从外层调用者到最内层被调用过程的结构化帧，每帧记录模块名、过程名和调用表达式源范围。

解释器在过程调用入口压入帧，在过程退出时弹出；语句执行失败时将当前源范围和完整帧快照附加到错误。已有 RuntimeError 的编号、描述、显式 Source 和帮助信息会被保留；普通 Go 错误会包装为 VBA 通用错误 5，并通过 Cause 保留 errors.Is/errors.As 链。若错误未显式提供 Source，解释器以最内层过程名补充。

该调用栈是错误发生时的快照，不是长期保存的调试跟踪器。无源码 Span 的 AST 节点可能没有 Location/CallSite；宿主适配器可以读取结构化字段，但本轮尚未定义宿主 UI 或日志输出协议。


## 35. VBA 错误目录与宿主错误适配

`internal/runtime/errors.go` 提供常见 VBA 错误编号目录、`ErrorDefinitionFor` 查询和 `MapError` 统一转换入口。当前目录覆盖应用程序/对象定义错误（5）、溢出（6）、下标越界（9）、除零（11）、类型不匹配（13）、对象未设置（91）、Null 使用错误（94）、对象必需（424）、对象不支持目标属性/方法（438）、参数非可选（449）及参数数量错误/无效属性赋值（450）。新增类别通过 sentinel cause 分类，调用方可使用 errors.Is 判断，不依赖错误文本。

宿主通过 `runtime.NewHostError` 或 `runtime.HostError` 传入错误编号、描述、Source、帮助文件、帮助上下文和底层 Cause。宿主显式编号及描述优先于 Cause 中嵌套的 RuntimeError；宿主编号为零时继承嵌套 RuntimeError 的编号/描述，并合并宿主提供的 Source、HelpFile 和 HelpContext。转换结果为 RuntimeError，底层 Cause 仍可通过 `errors.Is` / `errors.As` 访问。MapError 会复制 CallStack，避免调用方修改映射结果时污染原始错误。该协议不依赖具体 Office 内核类型，适配层可以在宿主模块中完成映射。

解释器的 Err 状态记录统一调用 `runtime.MapError`，不再自行维护一份局部分类规则。除零错误使用独立 Cause，避免误归类为溢出。

目录是当前已实现错误的基础集合，不是 Microsoft VBA 全部错误编号的完整清单；未知错误仍回退到 5。具体宿主错误编号和描述应由宿主适配层明确提供。


### P4-10 错误映射优先级与错误目录扩展

错误归一化遵循以下优先级：最外层 HostError 的非零 VBA 编号和显式描述具有权威性，即使其 Cause 内部已经包含 RuntimeError；若 HostError.Number 为零，则优先继承嵌套 RuntimeError 的编号、描述和执行上下文，再用宿主提供的 Source/帮助元数据补充。没有嵌套 RuntimeError 时才根据 Cause sentinel 分类。这样可以避免宿主对象模型已经判定为“对象必需”（424），却因内部 Go/VBA 转换错误而被错误降级为“类型不匹配”（13）。

新增错误目录编号 424、438、449、450，并为每类建立独立 sentinel。错误目录登记与解释器调用点接线是两件事：只有调用点实际返回对应 sentinel 或 HostError 时，才会产生相应 VBA 编号；不能仅凭目录存在就推断所有对象/参数错误均已完成映射。450 的含义需结合触发场景区分参数数量错误与无效属性赋值。


### P4-11 过程参数绑定的 VBA 错误语义

过程参数绑定按失败语义产生可分类错误，而不是统一返回解释器内部的 UnsupportedArgument：

- 448：命名参数名不存在。
- 449：缺少必需参数，或显式省略了不允许省略的参数。
- 450：实参数量超出声明、同一形参被重复提供，或命名参数后又出现位置参数。
- 424：成员调用的接收者不是对象。
- 438：接收者是对象，但宿主对象未提供方法调用能力。

标准模块过程和 Class Module 实例方法使用一致的 448/449/450 分类。错误仍保留过程名、形参名和实参位置等描述信息。为避免破坏既有调用方，新增分类错误同时保留旧版 ErrUnsupportedArgument / ErrUnsupportedMember 的 errors.Is 兼容性；新代码可检查 runtime sentinel 获取标准 VBA 编号，旧代码仍可按解释器内部错误类别处理。该分类不代表所有属性访问器、数组和事件回调都已接线；这些调用路径继续按各自任务逐项补齐。


## 21. 数组运行时错误边界

数组访问错误使用稳定的 runtime sentinel 表达，而不是在 `MapError` 中匹配错误文本。当前数组未分配、下标越界和维度数量不匹配均映射到 VBA 错误 9（Subscript out of range）；非法 `ReDim Preserve` 使用独立原因，当前归入应用定义错误 5。该映射是解释器内部错误契约，不代表所有 VBA 数组与 SAFEARRAY 边界行为已覆盖。宿主数组适配器应将可识别的宿主错误包装为 `HostError`，并保留 Cause、Source 和帮助上下文。
