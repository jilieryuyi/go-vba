# 2026-12-05 开发增量：Host Array Read 快照校验收敛

## 本次实现

将 `InvokePublicProcedureWithHostArguments` 中内联的 Host Array Read 快照校验提取为：

`validateHostArrayReadSnapshot(parameter, value, metadata)`

该校验在 VBA 过程体执行之前完成，依次确认：

1. Host Read 返回值确实是 VBA Array。
2. 实际 bounds 与 metadata preflight 快照完全一致。
3. 实际元素默认值携带的 Variant/Enum/UDT 声明与 metadata 一致。

失败时仍返回 `ErrUnsupportedArgument` 或带上下文的 bounds 检查错误；不会进入过程体，也不会触发 Host Write。该提取没有改变 metadata preflight、Host Read、staging、Invoke、Write-back 的既有顺序。

新增回归测试覆盖标量冒充数组以及缺失参数声明时的确定性拒绝。

## 设计边界

- 这项校验只能检测 metadata 与 Read 快照之间的可观察漂移，不能替代 Adapter 的并发同步或版本控制。
- Object element declaration 仍由 metadata 中的 ObjectTypeName/ObjectTypeIdentity 与参数声明校验；Array Variant 本身的元素默认值不能单独表达对象声明身份。
- 本次没有声称完成 Windows Office VBA 差分验证。

## 提交

- `e6ea0df7`：提取 Host Array Read 快照校验。
- `d134591b`：增加非数组快照回归测试。
- `c6983975`：补充缺失参数声明的错误路径测试。

## 验收

- 尚未取得 Go 测试执行结果。
- 对应 GitHub Actions Run `47406382987` 当前为 queued。
- 相邻 Run `47406364571`、`47406357482`、`47406133553` 均失败，但 GitHub 返回的 Job steps/logs 为空，暂时无法据此判断是否为代码失败或 Runner 未正常分配。
- 待 Run 完成后检查 gofmt、`go test ./...`、`go vet ./...`，不得将 queued 或无日志的失败视为通过。

## 下一批工作

1. 补齐 Host Array Read 快照的端到端测试：bounds 漂移、元素 subtype 漂移、Enum/UDT identity 漂移均必须证明过程体未执行且 Host Write 次数为零。
2. 覆盖 Host Array 多别名、多参数写回与失败补偿的组合场景。
3. 明确 Adapter 对 metadata/Read/Write 逻辑版本一致性的可测试约束；如需强并发保证，再评估版本令牌接口，而不是假设当前快照已提供事务隔离。


## 后续修正

CI 首次运行暴露测试文件 import 行被错误写入转义换行字符的问题。已在提交 `d0815043` 修正为正常 Go import 声明。修正后的 GitHub Actions Run `47406560503` 已排队，尚未取得执行结果。此前失败的 Run 不作为功能验收通过的依据。


## 2026-12-05 后续增量：Enum 声明身份对称校验

### 问题

VBA Enum 的运行时存储 subtype 是 Long。旧的 `equalHostArrayElementDeclaration` 仅在 expected 值带 Enum 注解时比较身份；当 expected 是普通 Long、actual 是带 Enum 注解的 Long 时，会因 Kind 相同而误判相等。这会让 Host Read 快照把普通 Long 与 Enum 数组声明混为一谈。

### 修复

- 比较 expected / actual 两侧的 Enum 注解是否同时存在。
- 两侧均为 Enum 时，比较大小写不敏感的声明名称和精确 declaration identity。
- 一侧为 Enum、另一侧为普通 Long 时拒绝。
- 新增 bounds 漂移、元素 subtype 漂移，以及 Enum -> Long / Long -> Enum / 跨声明 Enum identity 的回归测试。

### 提交

- `7a160d89`：修复 Enum 元数据对称比较。
- `98493fc4`：增加 Host Array 声明漂移回归测试。

### CI

Run `47406834641` 已创建并排队。此前多个 Run 失败且未提供 Job steps/logs；尚不能区分代码失败与 Runner/日志基础设施问题。本次新增代码尚未获得 Go 测试结果，不标记为验收通过。


## 2026-12-05 端到端补充：Enum identity drift 在过程体之前拒绝

- 在 `standard_procedure_argument_integration_test.go` 新增 `TestStandardModuleHostByRefArrayReadRejectsEnumIdentityDriftBeforeProcedureBody`。
- Host metadata 声明 `ProjectA.Mode`，Read 返回的数组元素却携带 `ProjectB.Mode`。两者底层均为 Long，只有 declaration identity 不同。
- VBA 过程体尝试将数组首元素改为 99；测试断言调用在快照校验阶段失败、Host 只 Read 一次、Write 为零，并且 Host 数组原值及 ProjectB identity 保持不变。
- 提交：`415f9b14`。
- 本地无法执行 Go 测试：运行环境无法解析 github.com，浅克隆失败。GitHub Actions Run `47407145080` 仍以 failure 结束，Jobs API 未返回 steps / logs_url；因此尚无编译或测试结果，不能宣称通过。


## 2026-12-05 后续增量：无身份 Host 数组引用保持独立 staging

- 新增 `TestStandardModuleHostByRefIdentitylessArraysKeepIndependentStages`。
- 两个 Host ByRef 数组引用都没有提供非空 `ArgumentReferenceIdentity`。过程分别修改两个数组，测试验证二者各自 Read 一次、Write 一次，且结果分别保留，不会因为空字符串身份被错误合并成同一个 staging。
- 该测试明确了 API 的保守行为：只有 Adapter 显式提供稳定、非空的 identity，解释器才合并别名；身份缺失时宁可独立处理，也不猜测两个引用指向同一存储。
- 提交：`8803da26`（测试初稿），`2f2a61b9`（修正测试表循环语法）。
- 验收：本地无法克隆仓库，执行环境无法解析 github.com；GitHub Actions 历史 Run 在 runner 分配前失败且没有 steps/logs。最新提交尚未获得有效 Go 测试结果。

- 提交补充：`9a349650` 对新增集成测试执行了格式对齐修正；该提交不改变测试语义。


## 2026-12-05 后续增量：ReDim Preserve 元数据跨调用复用

- 新增 `TestStandardModuleHostByRefArrayReDimPreserveMetadataIsReusableNextInvocation`。
- 第一次 Host ByRef 调用执行 `ReDim Preserve`，扩展数组上界并写回；第二次调用重新执行完整的 metadata preflight 与 Host Read，再访问第一次调用新增的下标。
- 断言两次调用各自完成一次 Read/Write，第二次调用读到更新后的边界并成功将新增元素从 44 改为 45；Host metadata 始终与实际数组 bounds 一致。
- 该用例验证 Adapter 的成功 Write 契约不仅影响当前调用返回值，也必须更新后续调用读取的声明快照。
- 提交：`41f646ea`。
- 验收状态：等待 GitHub Actions；此前 Runner 失败没有测试步骤和日志，不能据此判断源码测试结果。

- CI 复查：Run `47407999949` 对应测试提交 `41f646ea`，Job 显示 failure，但 Jobs API 仍返回 `logs_url=null`、`steps=null`；没有可用的测试输出。不得将其归因为 Go 测试断言失败，也不能标记通过。


## 2026-12-05 后续增量：ByRef alias 与 ArrayMetadata 共享 opt-in 分离

- 新增 `TestStandardModuleHostByRefArrayAliasesWithoutStorageOptInSampleMetadataIndependently`。
- 两个不同 wrapper 提供相同的非空 `ArgumentReferenceIdentity`，但不实现 `ArrayArgumentReferenceIdentity`（因此没有 `ArrayStorageIdentity` opt-in）。
- 测试验证：解释器仍将二者作为同一 ByRef 存储进行一次 Read、一次 Write；与此同时，两个 wrapper 各自调用一次 `ArrayMetadata`，并在 preflight 阶段比较两份快照。
- 这覆盖了两个身份契约不能混淆的情况：通用 ByRef identity 足以合并调用 staging；只有额外声明数组存储 identity，才允许跨 wrapper 复用一份数组 metadata 快照。
- 提交：`a0fd6079`。
- 验收：待 CI；远端 Actions 近期 Job 仍可能返回无 steps/logs 的 runner failure，不能据此判断 Go 测试结果。


## 2026-12-05 后续增量：在 metadata preflight 阶段固定 ByRef identity

- 调整 `snapshotHostArrayArgumentMetadata`：对每个实现 `ArgumentReferenceIdentity` 的 Host array wrapper，在读取其 `ArrayMetadata` 之前采样一次通用 ByRef identity。
- `ArrayStorageIdentity` 仍然只由显式实现 `ArrayArgumentReferenceIdentity` 的 wrapper 提供；它只控制 metadata snapshot 是否跨 wrapper 复用，不再承担通用 ByRef identity 的采样职责。
- 这样 alias staging 使用的 identity 与 metadata preflight 处于同一采样阶段，避免先采样 metadata、稍后才读取 identity 所形成的时间窗口；每个 wrapper 的 identity 方法仍只调用一次。
- 扩展集成测试 helper，记录 metadata 读取时已经发生的 identity 调用次数，并断言身份采样先于 metadata 读取。
- 实现提交：`68b73299`；测试提交：`6548ed55`。
- 验收：待 CI。此前 Actions Job 缺少 steps/logs，且本地网络无法克隆 GitHub 仓库，当前不宣称测试通过。


## 2026-12-05 后续增量：拒绝标量与数组的 Host identity 冲突

- 新增 `TestStandardModuleHostByRefScalarArrayIdentityCollisionRejectsBeforeRead`。
- 测试构造一个 Long 标量 ByRef 引用和一个 Long 数组 ByRef 引用，并故意让二者返回同一个通用 `ArgumentReferenceIdentity`。
- 该身份声明不能把标量存储与数组存储合并成同一个 staging。过程调用应在 Host Read 之前因参数声明不兼容而拒绝，且两个引用均不得发生 Read/Write。
- 该用例将 identity 唯一性契约延伸到混合参数形态，防止 Adapter 的身份碰撞导致标量和数组共享错误的运行时值。
- 测试提交：`f2a5b57e`。
- 验收：等待 GitHub Actions；本地 Go 测试环境仍无法直接访问 GitHub 仓库，未获得测试通过证据。


## 2026-12-05 后续增量：显式区分别名参数的标量/数组形态

- 在 Host ByRef alias preflight 中新增按 identity 记录参数形态的检查。
- 同一非空 identity 若同时用于标量 ByRef 参数与声明为数组的 ByRef 参数，现在会在首次 Host Read 前直接拒绝。
- 该检查独立于类型键比较：即使标量与数组的基础元素类型相同，也不会因类型键相同而被错误合并为一个 stage。
- 对应回归测试：`TestStandardModuleHostByRefScalarArrayIdentityCollisionRejectsBeforeRead`。
- 实现提交：`7765fcc0`。
- 本轮未获得本地 Go 测试执行结果；CI 状态以对应 Actions Run 为准。
