# 2026-12-05 开发增量：Automation ByRef 别名回滚错误链

- 新增 `TestAutomationEventByRefAliasedRollbackPreservesBothErrors`。
- 场景：两个 Automation 事件参数共享同一个 ByRef 引用；第一个参数写入成功，第二个参数写入失败，随后回滚共享引用时再次失败。
- 断言：返回错误通过 `errors.Is` 同时暴露写入错误与回滚错误；Write 被调用三次；回滚失败时共享引用保留最后一次成功提交的值 11，而不是错误地声称恢复到初始值。
- 该测试补足此前两类覆盖之间的交叉边界：别名参数的回滚，以及非别名参数的双错误链保留。
- 代码提交：`beb1993a16667ec92ffde59ff10669628eb22aa3`。
- CI：提交后 workflow runs 为空、combined status 为空；尚无 Runner 执行证据。本轮未本地执行 Go 工具链，因此不宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。
- 下一步：先在可诊断 Go 1.23 Runner 上完成验证，再推进 Host ByRef alias 数组元数据冲突预检及 identity 采样次数约束。


## 2026-12-05 开发增量：Automation ByRef 别名引用单次快照与回滚

- `writeBackAutomationEventArguments` 现在对同一个可比较的 DispatchReference 句柄复用一次初始 Read 快照。
- 成功写回仍按参数声明顺序执行，因此两个别名参数分别写 11、22 时最终值为 22。
- 写回失败时逆序回滚，但同一可比较引用只回滚一次；不同引用仍各自回滚。不可比较的动态引用类型不进入 map，避免 panic。
- 新增单次快照测试：Read=1、Write=2、最终值=22。
- 加强别名回滚测试：第二次写入失败后总 Write=3（首次成功、第二次失败、一次回滚），最终恢复为 10。
- 相关提交：`facbb73`、`dc792a6`、`1bcd4de`、`7d3b88f`。
- 未本地执行 Go 工具链，等待 CI 对 gofmt、定向测试、`go test ./...`、`go vet ./...` 给出可诊断结果。
- 协议限制：不同 wrapper 即使指向同一底层存储，也无法仅凭当前 Read/Write 接口识别别名；下一轮设计显式稳定的存储身份接口后，再扩展跨 wrapper 的数组元数据预检。


- CI 追踪补充：代码提交 `facbb73`、`dc792a6`、`1bcd4de`、`7d3b88f` 及开发日志提交 `e3fdbe3` 均触发 Actions，但对应 Run #5495、#5496、#5497、#5498、#5500 为 failure。检查 Run #5498 / #5500 的 Go 1.23 Job，均返回 `steps=[]`、`logs_url=null`；日志下载返回 BlobNotFound。失败仍不可诊断，不能归因于源码，也不能标记测试通过。需要先修复或更换 CI Runner/作业初始化环境，再验收。


## 2026-12-05 — Host ByRef 数组别名元数据单次采样

- 修改 `InvokePublicProcedureWithHostArguments`：在读取 Host 数组值之前，先根据非空 `ArgumentReferenceIdentity` 缓存 `ArrayArgumentMetadata` 快照。同一稳定身份的多个参数只调用一次 `ArrayMetadata()`，随后分别针对各自 VBA 参数声明执行校验。
- 每个参数槽仍保存独立的 metadata 防御性副本；无稳定身份的引用不跨槽缓存，避免把未知别名错误合并。
- 此修改仅减少同一存储身份的重复元数据采样，不改变后续数组值 Read、VBA staging、写回顺序及 rollback 语义。
- 提交：`6bcb94a`。
- 验收：Actions Run #5503 failure；Go 1.23 Job 返回 `steps=[]`、`logs_url=null`，无可诊断日志。本轮未本地运行 Go 工具链，不能宣称测试通过。
- 后续：补充跨 wrapper 相同 identity 的 ArrayMetadata 单次调用集成测试；并覆盖同一 identity 绑定到不兼容 Bounds/Fixed/ElementTypeIdentity 声明时，在任何 Host Read 前拒绝。


## 2026-12-05 — Host 数组元数据缓存的身份协议收紧

- 代码审阅发现：元数据缓存原先仅检查通用 `ArgumentReferenceIdentity`。但 Runtime 已单独定义 `ArrayArgumentReferenceIdentity`，明确表达数组引用参与别名身份分组的可选契约。
- 修正 `InvokePublicProcedureWithHostArguments`：只有实现 `runtime.ArrayArgumentReferenceIdentity` 且返回非空身份的引用，才允许跨 wrapper 复用 `ArrayArgumentMetadata` 快照。仅提供通用标量引用身份的数组 wrapper 不再触发元数据缓存。
- 这避免将“标量存储身份稳定”过度解释为“数组声明元数据也稳定”，同时保留后续通用 ByRef alias 分组规则。
- 提交：`03c8e94`（协议收紧）、`d8824cb`（注释格式）。
- 验收：本轮未获得本地 Go 工具链执行结果；CI 必须检查实际 Runner 和测试步骤。不可据此宣称 gofmt / go test / go vet 通过。
- 后续：增加一个只实现通用身份的 ArrayArgumentReference wrapper，断言每个参数分别读取 metadata；再增加实现 ArrayArgumentReferenceIdentity 的 wrapper，断言相同身份只读取一次。随后覆盖 rank / fixed-dynamic / Enum-UDT ElementTypeIdentity 冲突在 Host Read 前拒绝。


## 2026-12-05 — Host 数组身份协议真正分离与集成测试

- 复核上一轮的接口后发现，原 `ArrayArgumentReferenceIdentity` 只是组合 `ArrayArgumentReference` 与通用 `ArgumentReferenceIdentity`，并没有提供独立的数组元数据稳定性承诺。因此，单独对它做类型断言并不能构成真正的 opt-in；上一轮“身份协议已收紧”的描述不准确。
- 修正 Runtime 契约：`ArrayArgumentReferenceIdentity` 现在要求同时实现通用 `ArgumentReferenceIdentity`，并额外提供 `ArrayStorageIdentity() string`。两种身份必须指向同一底层存储，但数组身份额外明确承诺 wrapper 间声明元数据可共享。
- 修正 Host procedure metadata cache：只使用 `ArrayStorageIdentity()` 作为元数据快照缓存键；通用 ByRef alias staging 仍使用 `ArgumentReferenceIdentity()`。这样 scalar alias identity 不会自动变成数组元数据缓存许可。
- 新增集成覆盖：两个不同 wrapper 只有通用 ByRef identity、但元数据不同，必须分别读取元数据并在 Host Read/Write 前拒绝；显式提供相同 ArrayStorageIdentity 的 wrapper 只读取一次元数据，并对同一 Host 数组只进行一次 Read/Write。
- 代码提交：`053ea2c`（增加显式数组身份方法）、`363ff1e`（缓存使用新身份）、`a87b209`（集成测试）、`7166b55`（确保显式数组身份同时具备通用 ByRef 身份）。
- CI：Run #5513 failure；Go 1.23 Job 的 `steps=null`、`logs_url=null`，仍无执行日志。当前不能确认格式检查、编译、测试或 vet 结果；不得宣称通过。
- 下一步：修复/诊断 Actions Job 初始化可观测性；随后为显式数组身份加入空身份、身份不一致和不同 ArrayStorageIdentity 的回归覆盖，并进一步检查数组 ReDim/Erase 的声明元数据是否与 Host staging 保持一致。


## 2026-12-05 — Host 数组身份与 ByRef 存储身份一致性

- 调用链复核发现：如果 wrapper 的 `ArrayStorageIdentity()` 与 `ArgumentReferenceIdentity()` 指向不同身份，元数据缓存可能把不同存储位置合并，或使元数据分组与 ByRef staging 分组不一致。
- 在 Host procedure 预检阶段新增约束：非空 `ArrayStorageIdentity()` 必须与同一引用的 `ArgumentReferenceIdentity()` 完全相同；不满足时在调用 `ArrayMetadata()` 和 Host `Read/Write` 之前拒绝。
- 对数组引用的通用 ByRef identity 在元数据预检时采样一次并保留，后续别名分组复用该采样值，避免适配器身份方法被重复调用、也避免同一次调用中返回值不稳定造成分组漂移。
- 对不实现数组身份 opt-in 的引用，仍按原有通用 ByRef identity 分组，但不跨 wrapper 共享数组元数据快照。
- 新增 `TestStandardModuleHostArrayStorageIdentityMustMatchByRefIdentity`：身份不一致时断言返回明确错误，且元数据读取、Host Read、Host Write 均为零；通用身份方法恰好调用一次。
- 代码提交：`38ccde9`（身份一致性预检）、`8bef36e`（缓存身份采样并复用）、`74ed84b`（回归测试）、`ba60ba5`（格式整理）、`8987c8a`（明确 Runtime 身份契约）。
- CI：Run #5520 failure；Go 1.23 Job 仍返回 `steps=null`、`logs_url=null`，无可诊断步骤和日志。当前无法确认源码是否通过格式检查、编译、测试或 vet；本轮尝试克隆仓库进行本地验证，但执行环境无法解析 github.com，未能完成本地验证。
- 下一步：继续覆盖同一通用 ByRef identity 但不同 ArrayStorageIdentity 的情形、空数组身份 opt-out，以及动态数组生命周期（ReDim / ReDim Preserve / Erase）与 Host 元数据更新契约；CI 诊断恢复前，不将未执行的检查标记为通过。


## 2026-12-05 — 混合数组身份 opt-in 的别名预检覆盖

- 复核已有测试后，补足一个真实的协议边界：两个 Host 数组 wrapper 指向同一通用 ByRef identity，其中一个显式实现 `ArrayArgumentReferenceIdentity`，另一个只实现通用身份接口。
- 新增 `TestStandardModuleHostArrayMetadataOptInCannotHideByRefAliasMismatch`：opt-in wrapper 和普通 wrapper 分别提供不兼容 Bounds；解释器必须分别读取两份元数据，并依据通用 ByRef identity 将它们识别为同一别名位置，随后在 Host Read/Write 前拒绝。
- 测试同时断言两侧通用 identity 都只采样一次、两侧元数据各读取一次，Host Read/Write 均为零。这证明 opt-in 缓存不会遮蔽未 opt-in wrapper 的元数据差异。
- 代码提交：`e21e9e3`。
- 验收：提交后暂未返回 push workflow run；本轮未获得本地 Go 工具链执行结果。不得宣称定向测试、全量测试、gofmt 或 vet 已通过。
- 下一步：继续检查 Host 数组参数写回和解释器内部 ReDim/Erase 对 Host 引用的实际支持边界；当前 ReDim/Erase 实现以 interpreter variable cell 为中心，不能在没有明确 Host lifecycle contract 的情况下假设外部 Host 数组元数据会自动同步。


## 2026-12-05 — Host 动态数组未分配状态与 ReDim 写回

- 新增混合身份 opt-in 集成测试 `TestStandardModuleHostArrayMetadataOptInCannotHideByRefAliasMismatch`：同一通用 ByRef identity 下，一个 wrapper 提供数组身份 opt-in、另一个不提供；两份 Bounds 元数据不一致时必须分别采样并在 Host Read/Write 前拒绝。验证 opt-in 缓存不会隐藏普通 wrapper 的声明差异。提交：`e21e9e3`。
- 生命周期审查发现：Runtime 元数据明确允许动态数组处于未分配状态（`Bounds == nil`），但 Host 参数验证此前仍无条件按参数维度数量比较 rank，导致合法的未分配动态数组无法传给 `ByRef values() As Long` 并在过程内部首次 `ReDim`。
- 修正 rank 预检：仅当 Host 动态数组当前已分配（Bounds 非空）时才比较实际 rank；未分配动态数组的 rank 暂由参数声明约束，首次 ReDim 后再由写回值和适配器元数据建立实际 bounds。
- 新增单元测试 `TestValidateHostArrayArgumentMetadataAcceptsUnallocatedDynamicArray`，并新增端到端集成测试 `TestStandardModuleHostByRefUnallocatedDynamicArrayCanReDim`：从未分配 Host 数组开始，VBA 过程内 ReDim 为 0 To 1、写入两个元素，验证 Host 只 Read/Write 各一次，数组值和后续 metadata Bounds 同步更新。
- Runtime 接口文档补充生命周期要求：`ArrayMetadata()` 返回当前分配状态；成功 `Write` 一个重分配数组后，后续 `ArrayMetadata()` 必须反映新 bounds。该要求明确适配器责任，不假设解释器能自动修改外部 Host 元数据。
- 代码提交：`964c195`（允许未分配动态数组预检）、`3b588b0`（单元测试）、`3304fb9`（Runtime 生命周期契约）、`4407a2e`（ReDim 端到端集成测试）。
- 验收：截至文档更新时，最新提交未返回 push workflow run；本轮未获得本地 Go 工具链执行结果。不得宣称 gofmt、定向测试、全量测试或 vet 已通过。
- 下一步：增加 `ReDim Preserve` 在 Host ByRef 参数上的端到端覆盖，并验证 Preserve 失败不会触发 Host 写回；随后覆盖动态数组 `Erase` 写回后 Bounds 清空，以及后续再次 ReDim 的连续生命周期。


## 2026-12-05 — Host 动态数组连续生命周期回归

- 检查当前分支后确认，Host ByRef 数组已有独立的 ReDim Preserve、Erase、Preserve 写回失败回滚及多数组提交回滚测试。本轮避免重复实现，补足状态转换组合。
- 新增 `TestStandardModuleHostByRefArrayEraseThenReDimInSameCall`：同一次 Host ByRef 调用中先写入并 Erase 已分配动态数组，再 ReDim 为非零下界 5 To 6 并写入数据；断言最终 Host 数组和元数据 Bounds 一致，Host 仅执行一次 Read 和一次 Write。
- 新增 `TestStandardModuleHostByRefFailedReDimPreserveDoesNotWriteBack`：对未分配动态 Host 数组执行非法的 `ReDim Preserve`，断言解释器返回错误且没有 Host Write，原始未分配状态和元数据保持不变。
- 代码提交：`b8312b9`、`9f16dad`。
- 验收：截至本记录时 GitHub 尚未返回这两个提交的 push workflow run；当前环境未执行本地 Go 测试。以上新增用例尚未获得 CI 验证，不宣称通过。
- 下一步：持续检查 Host 数组 staging 对象类型/UDT/Enum 元数据在 Erase→ReDim 后的保留规则，并审查多参数共享数组时一个别名执行 Erase、另一个别名随后 ReDim 的一致性。


## 2026-12-05 — 跨 ByRef 参数别名的数组生命周期

- 新增 `TestStandardModuleHostByRefArrayAliasesEraseThenReDimAcrossParameters`，覆盖同一 Host 数组通过两个不同 wrapper、相同稳定 ByRef identity 传入同一个过程的情况。
- 过程先通过第一个别名写入并执行 `Erase first`，随后通过第二个别名执行 `ReDim second(5 To 6)` 并写入两个元素。验证两个参数共享同一个 staging 数组，最终 Host storage 和 Bounds 元数据一致。
- 同时断言底层 Host storage 只 Read 一次、只 Write 一次；两个返回的 updated 参数均反映最终 bounds。此用例覆盖别名共享不只适用于普通元素写入，也适用于动态数组生命周期操作。
- 代码提交：`7a93322`。
- CI：GitHub Actions Run #5536（ID `47394182128`）已创建，当前状态 queued，尚无测试结论。
- 下一步：检查 ByRef alias 中数组与 Variant 参数混合、对象/UDT/Enum 数组重分配后的元素声明身份，以及 Host wrapper 对同一 storage 的身份承诺边界。


## 2026-12-05 — 动态 Enum 数组 Erase / ReDim 声明身份

- 新增 `TestStandardModuleHostByRefDynamicEnumArrayEraseThenReDimPreservesDeclarationIdentity`。
- 使用模块级 Enum 声明 `Mode`，将带有声明 identity 的 Enum default 与已分配动态数组交给 Host ByRef 参数。
- VBA 过程在同一次调用中执行 `Erase values: ReDim values(3 To 4)`。
- 测试检查重新分配后的数组 Bounds、ArrayElementDefault、每个元素的 Enum 类型名与声明 identity，以及 Host ArrayArgumentMetadata 中的 identity 和 Bounds。
- 该测试覆盖动态数组重新分配后是否保留强类型声明身份；它与已有 fixed Enum-array Erase 测试互补。
- 代码提交：`89ea2f8`。
- 本地 Go 测试尚未运行；提交后暂未观察到对应 CI run，不能将该测试标记为通过。
