# 2026-12-06 TypeRegistry 描述符快照隔离

## 本批次目标

确保语义类型注册表不会因调用方修改输入描述符或查询结果而发生静默变化。TypeRegistry 是跨语义分析阶段共享的类型元数据索引，字段数组形状等结构数据必须由注册表拥有。

## 实现

- 注册时复制 UDT 字段切片及每个字段的 ArrayTypeDescriptor 和 Bounds 切片。
- Lookup、LookupByName 返回独立的字段/数组形状快照。
- TypeDescriptor.LookupField 与 FieldAt 同样返回独立字段快照。
- AST 固定长度表达式指针仍作为源 AST 锚点保留；分析完成后的 AST 被视为只读，不在本批次引入通用 AST 深拷贝。

## 回归测试

新增 `internal/semantic/type_registry_snapshot_test.go`，覆盖：
- 注册后修改原始字段切片、数组指针和 bounds 不影响注册表。
- 修改 Lookup 返回的字段和 bounds 不影响后续查询。
- LookupByName、LookupField、FieldAt 返回值均不能反向修改注册表。

## 验证状态

提交：
- `d6c98f8` fix(semantic): isolate type registry descriptor metadata
- `75c7a94` test(semantic): protect type registry descriptor snapshots

当前仅完成 GitHub 写入，尚未获得 Go 测试执行结果；不得将测试描述为已通过。待在 Go 1.23 环境运行：

```sh
go test ./internal/semantic -run TestTypeRegistryOwnsUDTArrayDescriptorSnapshots
go test ./...
go test -race ./...
```

## 后续

继续审查语义注册表中可变元数据的所有权边界，重点检查 ResolvedType 所引用的 Symbol/AST 生命周期，以及项目分析快照重建时注册表是否会残留旧声明。

## CI 观察

提交 `d6c98f8` 的 Actions Run #47652131379，以及测试提交 `75c7a94` 的 Run #47652134037 均显示 failure，但两个 workflow run 的 Ubuntu 与 Windows job 都是 `runner_id=0`、`steps=[]`，任务在启动阶段即结束。该信号与测试断言失败不同，当前不能据此判断本次代码通过或失败；需先恢复 runner 并取得真实步骤日志。

## 后续修正与冲突检测

在复核快照隔离提交时发现 `LookupField` 的函数声明被前一轮文本替换误删，已恢复函数实现，并确保返回字段快照。该修复提交为 `4bedfad`。

随后强化注册幂等规则：相同类型身份只有在 Symbol 指针、ResolvedType 元数据及字段描述符内容均一致时才视为幂等；同一身份但字段内容不同则拒绝注册，避免静默保留旧定义。后续将比较逻辑收紧为显式比较稳定语义字段：Symbol/Type Library 引用按指针身份比较，只有固定长度 AST 表达式锚点使用 `reflect.DeepEqual`，避免递归遍历大型语义对象图。

相关提交：
- `4bedfad` 恢复并修复 LookupField。
- `01a4f2e` 增加描述符内容冲突检测。
- `88039ac` 增加幂等与冲突重注册测试。

## 当前验证

新提交的 Actions 仍失败。需查看 job 是否真正分配 Runner；如果仍是 `runner_id=0` 且无 steps，则属于基础设施启动问题，不能作为 Go 编译/测试结果。当前未宣称测试通过。

## 注册等价判断的边界收紧

新增 `sameResolvedTypeMetadata`、`sameArrayTypeMetadata` 与 `sameTypeDescriptorMetadata`，将幂等判断限定在稳定语义元数据上：
- Symbol、Type Library、Type Library Type 使用指针身份比较，不递归遍历 Scope 或外部对象图。
- 字段类型、字段顺序/名称、解析状态、存储类别、数组 rank/dynamic/bounds 均参与比较。
- 固定长度表达式保留 AST 源锚点，并以结构比较判定重复注册一致性。

新增字段类型变化、数组边界变化、存储类别变化三类冲突回归用例。实现提交 `021130c`，测试提交 `0ec8d3c`，开发日志更新提交 `3e951b6`。

## ProjectScopes 重建快照回归

新增 `TestBuildProjectScopesRebuildsIndependentTypeRegistrySnapshot`：先构建一份 ProjectScopes，再修改项目模型中的 UDT 字段声明并重新构建；验证新旧 scopes 使用不同 TypeRegistry，旧快照继续保留原字段名，新快照反映新声明。该测试明确了语义索引的生命周期边界：源模型变更后应重建 ProjectScopes，而不是原位刷新既有注册表。

测试提交：`9ca0094`（初始用例）与 `89ecb5b`（加强空结果保护）。

## 跨 Project UDT 字段解析阶段修正

发现 `BuildProjectScopes` 先建立本地类型注册表，而 `AnalyzeProjectSemantics` 直到逐模块分析时才将引用项目导入层挂到模块 Scope。结果是：分析诊断可以识别引用项目的公开类型，但此前生成的 UDT 字段描述符可能仍记录为 unresolved；变量/参数等声明类型绑定也存在相同的阶段顺序问题。

修正方式：
- 在集成语义分析开始时，先构建一次共享的项目引用导入 Scope。
- 将导入层挂接到所有模块 Scope。
- 重新执行声明类型绑定。
- 在导入层就位后重建最终 TypeRegistry，保证 UDT 字段描述符记录引用项目类型的真实 ProjectIdentity、ModuleName 和 Symbol。

新增 `TestAnalyzeProjectSemanticsResolvesReferencedUDTFieldsInRegistry`，覆盖公开跨 Project UDT 字段引用及注册表中类型身份保留。另修复 `project_scopes.go` 中此前遗留的转义换行文本，恢复为正常 Go 源码格式。

提交：
- `b8cf211` 修复 ProjectScopes 源码中的转义换行。
- `8ce8108` 调整引用导入、声明绑定与最终类型注册表的构建顺序。
- `e5b3f54` 增加跨 Project UDT 字段回归测试。

验证仍需有效 Go Runner；此前 Actions jobs 为 `runner_id=0` 且 `steps=[]`，不能作为测试执行结果。

补充验证范围：同一回归测试还覆盖了 Consumer 模块中的普通变量声明。变量的 `DeclaredType` 必须与 UDT 字段引用解析到同一个源项目 Symbol，并保留引用项目身份和声明模块；这防止只修复 UDT 元数据、却遗漏参数/变量声明绑定的半成品状态。

补充提交：
- `058911b` 整理 ProjectAnalysis 结果结构体格式。
- `dc68e04` 扩展测试，验证普通变量声明的跨 Project 类型绑定。

## 引用类型歧义的遮蔽语义

进一步发现，引用项目内部若有多个同名公开类型，导入 Scope 之前会丢弃整个歧义组。类型解析随后继续向 Consumer 项目 Scope 回退，可能错误地选中 Consumer 自己的同名类型。现在导入 Scope 保留最高优先级引用项目的完整符号组，类型解析通过 `LookupAll` 识别歧义并返回 `ErrAmbiguousType`，不再回退到较低优先级作用域。

新增 `TestAnalyzeProjectSemanticsPreservesAmbiguousImportedTypeOverLocalFallback`：引用库在两个模块分别声明公开 `Shared`，Consumer 自身也声明 `Shared`；从 Consumer 的 Main 模块解析必须得到歧义错误，不能静默绑定到 Consumer 的本地声明。

另修复 `project_scopes.go` 中三处字面量转义制表符，恢复正常 Go 源码缩进。

补充提交：
- `d375705` 修复 ProjectScopes 源码中的转义制表符。
- `0db5855` 保留引用导入中的完整同名符号组。
- `b35c087` 类型解析遇到导入歧义时停止回退。
- `12d0093` 增加跨 Project 类型歧义回归测试。

## 导入名称组中的类型/非类型冲突

补齐跨 Project 导入名称组的类型判定：同一个引用项目可能在不同模块公开导出同名 UDT 与变量、过程或常量。此前类型解析只收集类型符号，会忽略同组的非类型符号，从而把冲突名称误解析为类型。

现在将导入层视为一个完整的优先级名称组：
- 单一非类型导出用于类型位置时返回 `ErrInvalidTypeTarget`。
- 类型与非类型导出同名，或多个非类型导出同名时返回 `ErrAmbiguousType`。
- 不会因忽略非类型候选而错误地选中 UDT。
- 既有本地模块声明优先于引用导入层的规则保持不变。

新增 `TestAnalyzeProjectSemanticsRejectsImportedTypeAndValueNameCollision`，覆盖引用项目的两个标准模块分别公开导出同名 UDT 和变量的情况。

提交：
- `4e37260` 修复导入类型查找时忽略非类型候选的问题。
- `c316ebd` 增加跨 Project 类型/值名称冲突测试。

## 引用项目类型进入统一 TypeRegistry

此前项目引用层已经能让 Consumer 的类型引用绑定到源项目 Symbol，但 Consumer 自身的 `TypeRegistry` 只登记本项目声明和 Type Library 类型。因而按引用类型的规范身份调用 `LookupType` 时，可能得到未命中；类型绑定和类型描述符索引不完整。

本次调整：
- `buildTypeRegistry` 接受可选的 `ProjectReferenceResolver`，保持既有单参数调用兼容。
- 将直接引用项目 ExportView 中导出的 Enum、UDT、Class 类型加入当前分析结果的注册表。
- 描述符身份继续使用源项目的 ProjectIdentity、ModuleName 和原始 Symbol，不复制成 Consumer 所有的类型。
- 引用 UDT 的字段描述在声明项目的 `ProjectScopes` 中构建，避免错误地用 Consumer 的模块上下文解释字段。
- 同一项目通过多个引用别名导入时，注册表按规范身份幂等去重。

回归测试扩展 `TestAnalyzeProjectSemanticsResolvesReferencedUDTFieldsInRegistry`：除了验证 Consumer 的 UDT 字段绑定外，还验证可按引用 UDT 的规范身份查询描述符，并检查源 Symbol 身份及字段元数据。

提交：
- `61c72c4` 将公开引用类型加入注册表。
- `1568391` 在集成项目分析中传入引用解析器。
- `db1484e` 增加引用 UDT 描述符查询断言。
- `ab884d8` 修正本地注册路径的声明上下文传递。

## 多级 Project Reference 中的 UDT 字段解析

补齐中间引用项目的类型上下文：例如 Consumer 引用 Middle，Middle 引用 Base，而 Middle 的公开 UDT 字段使用 Base 的公开 UDT。此前导出快照只构建直接引用项目的 scopes，Middle 的字段无法看到 Base 的导出类型。

现在构建引用图时会共享按 ProjectIdentity 缓存的 resolver/export view；递归建立每个已加载引用项目自己的引用解析器，并在该项目 scopes 中先安装其直接引用导入层，再重新绑定声明类型和构建类型注册表。导入仍然遵循每个项目自己的引用顺序和导出边界，不把 Base 的符号直接摊平到 Consumer 的非限定名称空间。

新增 `TestAnalyzeProjectSemanticsResolvesNestedReferencedUDTFieldTypes`：Base 导出 Core，Middle 引用 Base 并导出字段类型为 Core 的 Envelope，Consumer 只引用 Middle。测试检查 Envelope 字段保留 Base 的项目/模块身份，同时确认 Core 不会泄漏为 Consumer 的直接非限定类型。

提交：
- `ee7dd42` 递归构建引用项目的类型语义上下文。
- `af30179` 增加多级引用 UDT 字段回归测试。
- `f2b8342` 补充测试错误断言导入。

## 多级引用类型描述符的传递索引与循环缓存验证

上一轮已能解析 Middle.Envelope 的字段类型 Base.Core，但 Consumer 的 TypeRegistry 只遍历直接引用视图，导致字段中的 Base.Core 身份虽然正确，仍可能无法通过 Consumer 的 `LookupType` 查询到其描述符。本轮将注册范围扩展为引用图中已加载的全部导出快照：按 ProjectIdentity 排序以保证确定性，登记 Enum、UDT、Class 的公开描述符；跳过与当前分析项目相同的身份，避免循环引用时把根项目的另一份快照重复注册。传递描述符只进入身份索引，不会被摊平到 Consumer 的名称解析 Scope。

扩展多级 UDT 测试：现在还验证 Consumer 可通过 `Base.Core` 的规范身份查询描述符，并检查其 `Value As Long` 字段元数据完整。

另新增 `TestProjectReferenceResolverPreservesResolverIdentityAcrossCycle`，验证 A -> B -> A 的循环引用中，反向引用会复用根 resolver，继续前进也会复用 B resolver，不会为同一 ProjectIdentity 重建不同 resolver。

提交：
- `2228677` 验证循环引用图中的 resolver 身份复用。
- `59cb58a` 将传递引用类型描述符加入身份索引。
- `1b52390` 验证传递 UDT 描述符及字段元数据。

## 循环 Project Reference 图的两阶段构建

专项测试暴露出一个真实缺口：递归构建时虽然先缓存了 Resolver，但根项目的 ExportView 尚未创建；因此 A -> B -> A 的反向边无法获得 A 的导出快照，`ReferencedResolver("FirstAlias")` 会丢失回到根项目的别名。

修复采用两阶段构建：

1. 每个项目进入递归时立即创建并缓存自己的 ExportView，使循环边可以引用同一个快照与 Resolver。
2. 整个引用图收集完成后，先按 ProjectIdentity 排序，为所有项目安装直接引用 Scope 并重新绑定声明；再进行第二遍 TypeRegistry 构建。这样 B 的描述符不会在 A 的导入 Scope 尚未就绪时提前生成。

扩展循环回归测试：A、B 双向引用，各自导出一个 Public Enum；验证 Resolver 身份复用，以及从 A -> B -> A 的反向边仍能解析 A 的导出类型。

提交：
- `6a896de` 循环引用图改为两阶段构建。
- `9c6bf48` 确保所有 Scope 绑定完成后才构建 Registry。
- `015106a` 验证循环引用两端的导出类型解析。
