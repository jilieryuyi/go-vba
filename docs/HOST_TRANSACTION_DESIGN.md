# Host 多位置事务能力设计提案

状态：设计讨论稿，尚未实现，不构成当前 API 契约。

## 1. 背景与问题边界

当前 Host ByRef 写回具备以下机制：

- \x60ArgumentReferenceIdentity\x60：识别同一逻辑 Host location 的别名。
- \x60ArgumentReferenceLease\x60：在一次调用的读取、VBA 执行、写回和补偿期间保护单个逻辑 location。
- Versioned reference / CAS：对单个 location 执行条件写入。
- 逆序 best-effort compensation：后续 location 写入失败时，尝试恢复此前已写入的位置。

这些机制可以降低单位置竞争风险，并改善多位置失败后的恢复能力，但它们不能提供跨多个 location 的原子可见性。即使所有 CAS 都成功，其他 Host 观察者仍可能在提交序列中看到部分新值；补偿也可能失败或与外部写入冲突。

本提案只讨论真正的多位置事务能力，不改变现有 Lease/CAS/compensation 的语义。

## 2. 设计目标

1. 在 Host 明确提供事务能力时，让一次 VBA ByRef 调用涉及的多个位置共享一个事务边界。
2. 读取阶段取得同一事务视图，避免对多个位置分别读取而形成混合快照。
3. 所有 staged write 由 Host 在一个 Commit 边界内原子发布。
4. Commit 失败必须满足失败原子性：事务不得留下部分已提交的新值。
5. 事务失败、VBA 执行错误、适配器回调 panic 时，事务都必须结束；结束失败应保留为独立结构化错误。
6. 现有不支持事务的 Host Adapter 无需修改，继续使用当前逐位置写回协议。

## 3. 非目标

- 不把多次 CompareAndWrite 包装成一个“事务”。
- 不把 Lease 等同于事务；Lease 仅是协作式互斥。
- 不承诺不同事务域或不同 Host 后端之间的分布式原子提交。
- 不要求所有 Host Adapter 都实现事务能力。
- 不在第一版中处理跨进程分布式事务、持久化恢复日志或两阶段提交。

## 4. 候选公共协议

建议先采用“事务协调器 + 单次调用事务对象”的两层协议，而不是在每个引用上增加独立 Commit 方法：

\`\`\`go
type HostArgumentTransactionCoordinator interface {
    BeginHostArgumentTransaction(
        locations []HostArgumentLocation,
    ) (HostArgumentTransaction, error)
}

type HostArgumentLocation struct {
    Identity string
    Reference HostArgumentReference
}

type HostArgumentTransaction interface {
    Read(location HostArgumentLocation) (HostArgumentSnapshot, error)
    Stage(location HostArgumentLocation, value Value, metadata *HostArrayArgumentMetadata) error
    Commit() error
    Rollback() error
}

type HostArgumentSnapshot struct {
    Value Value
    Metadata *HostArrayArgumentMetadata
}
\`\`\`

以上仅为讨论用伪接口，字段和命名尚未定稿。尤其 Reference 是否应暴露给协调器，还是改为不透明 location handle，需要结合安全性和别名模型进一步验证。

## 5. 生命周期

1. 解释器完成参数绑定、ByRef 预检和 location identity 去重。
2. 若所有参与位置均可解析到同一个事务协调器，且协调器确认这些位置处于同一事务域，则调用一次 Begin。
3. 通过事务对象读取每个唯一 location 的值与必要元数据，建立本次调用的 VBA 工作副本。
4. VBA 解释执行期间只修改工作副本，不直接写 Host。
5. VBA 正常结束后，将所有 location 的最终值提交到事务对象。
6. Commit 成功即完成本次 Host 写回；之后调用独立 Close 释放事务对象/资源。Close 失败不改变已提交状态，错误必须明确标记 WritesCommitted=true，避免调用方盲目重试。
7. 若 VBA 执行失败或 staging 失败，调用 Rollback，不调用 Commit。
8. 若 Commit 返回错误，协议要求 Host 保证没有任何 staged write 对外可见；否则该事务能力不合格，不能被解释器启用。
9. Rollback/Close 失败作为独立错误附加到主错误链，不能覆盖原始执行错误。

## 6. 能力协商与兼容策略

建议采用全有或全无的 opt-in：

- 所有不同 location 都属于同一个协调器、同一个事务域：允许进入真正事务路径。
- 只有部分 location 支持事务：整次调用回退现有协议，或在显式严格模式下拒绝；默认行为需由 API 设计确定。
- location 跨越多个事务域：不得伪装成单事务；默认回退现有逐位置协议，并明确其非原子语义。
- 同一 identity 的别名必须映射到同一个事务 location；重复 identity 只读取和 stage 一次。
- 如果某个 alias wrapper 提供 Lease、另一个提供 Versioned capability，当前的 transaction identity 校验仍然有用，但它不能替代事务协调器自身对 location 集合的验证。

第一版建议默认回退，以免破坏已有嵌入场景；可以提供严格模式，让需要原子性保证的调用方在无法协商单事务时直接失败。

## 7. 错误与失败原子性

需要新增独立的结构化错误，而不是复用当前 HostArgumentWriteError 的补偿语义：

- Begin 失败：事务未开始，VBA 不执行。
- Read 失败：回滚已开启事务，VBA 不执行。
- Stage 失败：回滚事务，Host 不得暴露部分 staged 值。
- Commit 失败：Host 必须保证全体 staged 值均未提交；如果后端无法保证，则不得实现该能力。
- Rollback 失败：主错误与 rollback 错误均可通过 errors.Is / errors.As 检查，并报告事务状态未知。
- Close/release 失败：与 Commit 结果分开报告；Commit 已成功时，不能将其误报成“写回未提交”，应明确表达 WritesCommitted=true，避免调用方盲目重试。
- Rollback 失败：事务状态可能未知；保留原始 VBA/Stage/Read 错误和 Rollback 错误两个 cause。即使模型 Host 能保证 staged 数据仍不可见，也不能将该保证推广到任意外部后端。
- 任一 Host 回调 panic：转换成结构化 Adapter Panic 错误，并确保尽力 Rollback/Close。

建议错误至少携带阶段（begin/read/stage/commit/rollback/close）、事务标识、location identity（必要时脱敏）和是否能确定提交状态。

## 8. 与现有实现的关系

当前生产调用路径已引入 invocation-local `hostArgumentLocationRegistry`：在一次 Host ByRef 调用中，将非空 `ArgumentReferenceIdentity` 归一为一个 canonical location，并为每个输入参数保留反向映射；无身份引用仍按参数位置隔离。该注册表集中生成 Lease 分组键和 staging key，避免两套独立字符串规则逐渐漂移。注册表不跨调用存活，也不代表跨 Session 的事务域或全局 Host Location Registry。


| 现有能力 | 保留方式 | 事务路径中的职责 |
|---|---|---|
| Location identity | 保留 | 去重与 alias 解析 |
| Lease | 保留为可选保护 | 可由协调器内部管理；避免重复加锁 |
| Versioned CAS | 保留 | 非事务路径使用；事务路径不应逐位置 CAS |
| Compensation | 保留 | 仅用于旧协议，不作为事务回滚替代品 |
| Host array metadata | 保留 | Snapshot/Stage 必须和值一起纳入同一事务 |
| 结构化错误 | 扩展 | 区分事务阶段与最终提交状态 |

事务路径与旧路径必须在同一调用内互斥选择，不能先提交事务的一部分，再对剩余 location 使用 CAS/compensation。

## 8.1 Phase B 参考模型补充：事务域与 location scope

内存参考模型现已覆盖 coordinator/domain 全有或全无协商，以及 Begin 的 location scope：

- 所有参与 location 必须提供相同且非空的 coordinator identity 与 transaction domain identity。
- 任一 location 跨 coordinator/domain、缺失身份或不存在时，必须在 Begin 前拒绝；不得创建半初始化事务。
- 通过校验后，coordinator 只为 canonical location 集合建立快照；不相关 Host location 不进入该事务的可读/可写范围。
- 相同 canonical location 的 alias 只进入一次事务 location 集合。

对应 test-only 模型：`memoryHostTransactionCoordinator.beginForLocations`；测试覆盖单次 Begin、alias 去重、快照范围限制、混合 domain 预检拒绝和未知 location 预检拒绝。该模型仍不是公共 Adapter API，也没有接入 Session。

## 8.2 Phase B 参考模型补充：按 location 版本验证冲突

事务模型此前使用 store-wide 全局版本号验证快照。这会把事务范围之外的无关写入也当作冲突，过度扩大冲突范围。现已改为 per-location version：

- Begin 在同一读锁下捕获每个纳入快照的 location 值及其版本。
- Commit 在写锁下逐一验证事务快照中的 location 版本；任一参与位置（包括只读位置）发生变化，整个事务拒绝提交。
- 成功 Commit 后，只递增实际 staged location 的版本。
- 事务范围之外的 location 更新不会造成误冲突。
- Coordinator scoped Begin 只捕获声明位置的值和版本，二者来自同一个锁定快照，避免版本在解锁后读取导致快照不一致或数据竞争。

新增测试：
- Additional coverage: `TestRunMemoryHostTransactionAggregatesCommitAndCloseFailures` verifies that failed Commit and subsequent Close failure remain independently discoverable and that no staged value is published.
- `TestMemoryHostTransactionUnrelatedLocationWriteDoesNotCauseConflict`
- `TestMemoryHostTransactionDetectsConcurrentWriteToReadSnapshotLocation`
- `TestMemoryHostCoordinatorScopedSnapshotIgnoresUnrelatedConcurrentWrite`

该实现仍是 test-only 内存模型，不代表生产 Host adapter 的并发保证。当前采用保守的 snapshot-set validation：对 Begin 纳入的所有位置进行验证；未来可基于显式 ReadSet/WriteSet 优化，但不能削弱所需隔离级别。

## 8.3 Phase B 参考模型补充：显式事务生命周期状态

测试模型不再仅以一个 `closed` 布尔值表达所有终态。现有状态包括：

- `Active`：允许 Read / Stage / Savepoint；不允许 Close。
- `Committed`：Commit 已成功发布；不允许再次 Commit / Rollback / Stage。
- `CommitFailed`：Commit 失败（包括快照冲突）；不允许盲目重试同一个事务。
- `RolledBack`：Rollback 成功，暂存数据已丢弃。
- `RollbackFailed`：Rollback 返回错误；调用方必须将 Host 侧最终状态视为不确定，不能把它等同于成功回滚。
- `Closed`：资源释放尝试已经完成；通过 `terminalState` 保留 Close 前的业务终态。

生命周期规则：

1. Commit / Rollback 只允许从 Active 执行一次。
2. 活跃 Savepoint 存在时 Commit 被拒绝，但事务保持 Active，允许调用方先解决 Savepoint 再决定提交。
3. Commit 失败和冲突均进入 CommitFailed，禁止复用事务对象进行重试。
4. Rollback 失败进入独立的 RollbackFailed，保留原始错误；不得假装数据已成功回滚。
5. Close 只允许在业务终态后调用；Close 即使返回错误，也记录资源关闭尝试已完成，并保留原业务终态，避免重复 Close 或误以为 Commit 可撤销。
6. Close 在 Active 状态被拒绝时，不改变事务状态，事务仍可继续操作。

新增测试覆盖 Active Close 拒绝、Commit/Rollback 失败状态区分、关闭后业务终态保留、Close 失败不改变已提交结果，以及终态调用禁止复用。此状态机仍仅属于内存参考模型，尚未成为生产 Adapter 契约。

## 8.4 Phase B 参考模型补充：Panic-safe 清理与错误聚合

新增 test-only `runMemoryHostTransaction` 生命周期 harness，固定以下顺序：

1. 执行 VBA/业务 callback。
2. callback 成功时执行 Commit；失败时执行 Rollback。
3. 只要事务进入终态，就尝试 Close。
4. 将 callback、Commit/Rollback 与 Close 的多个错误通过 `errors.Join` 聚合，保证 `errors.Is` / `errors.As` 能发现各个原因。
5. callback panic 不被吞掉：先尝试 Rollback，再尝试 Close，最后以 `memoryHostTransactionPanicError` 重新 panic。包装值保留原始 panic payload；若 payload 是 error，则通过多错误 Unwrap 保留其错误链，同时附加 Rollback / Close 清理错误。

错误语义边界：

- callback error 是业务主因；Rollback 和 Close 错误是附加清理失败，不能覆盖主因。
- Commit 成功而 Close 失败时，结果仍是“已提交，资源关闭失败”；禁止重试 Commit。
- Commit 失败进入 CommitFailed，随后 Close 仅释放资源，不会把事务恢复为 Active。
- Rollback 失败进入 RollbackFailed；参考模型仍丢弃本地 staged overlay，但生产 Adapter 必须明确报告 Host rollback 是否具有原子性/是否存在不确定外部状态。
- panic cleanup 只负责尽力清理，不保证 Host Adapter 的回滚一定成功；清理错误附着在 panic wrapper 上，原 panic payload 保留。

同时移除了已不再参与冲突判定的全局 `baseVersion` 快照字段及 store-wide version 计数；冲突检查完全由每个参与 location 的 snapshot version 决定。该实现仍是测试模型，不是生产 API。

新增测试：
- `TestRunMemoryHostTransactionRollsBackAndClosesAfterPanic`
- `TestRunMemoryHostTransactionPanicPreservesRollbackAndCloseFailures`
- `TestRunMemoryHostTransactionAggregatesCallbackCommitAndCloseErrors`
- `TestRunMemoryHostTransactionCloseFailureDoesNotRetryCommittedWork`

## 8.5 Phase B 参考模型补充：释放 Savepoint 不等于提交

新增 `TestMemoryHostOuterRollbackDiscardsReleasedNestedWrites`，明确嵌套事务的合并语义：

- 内层调用成功并释放 Savepoint 后，其 staged writes 合并进父事务的 staged overlay。
- Release 不会向 Host storage 发布数据，也不会建立独立提交边界。
- 最外层事务随后 Rollback 时，父事务此前的写入和已释放 Savepoint 的内层写入必须一起丢弃。
- 只有最外层 Commit 才能发布这些合并后的写入。

这条规则防止适配器把 Savepoint Release 错误实现成局部 Commit，从而破坏最外层 Host ByRef 调用的原子性。测试仍属于 Phase B 内存参考模型，不是生产 API 行为的实现证明。


## 8.6 Phase C 公共 API 契约草案

公共接口的语义决策已单独整理到 `docs/HOST_TRANSACTION_API.md`。当前明确了以下边界：

- 事务协商单位是一次最外层 Host ByRef 调用；必须在 Host Read 和 VBA 执行前完成。
- 每个唯一 location 提供 coordinator identity、transaction domain identity 和 domain-local location identity；解释器只传递不透明句柄，不传递原始引用或 Office 对象指针。
- 默认兼容模式全调用回退旧协议；严格原子模式在能力不完整或跨域时、且在首次 Host Read 前拒绝。
- 同一 Session 的 Host ByRef 同步重入继续 fail-fast；普通 VBA 过程嵌套不创建 Savepoint。
- Commit 必须全有或全无；Savepoint Release 只合并 overlay，不是 Commit。

文档目前固定语义，不提前锁定 Go 方法签名。待单独评审 context/cancellation、descriptor 构造和错误类型后，再进入公共 API 代码与 Phase C conformance suite。

## 9. 实施前必须回答的问题

1. 公共 API 是由 Session 注册一个 coordinator，还是由每个 Host reference 暴露 coordinator capability？
2. HostArgumentLocation 是否公开原始引用，或使用不透明句柄？
3. Begin 时如何保证所有位置属于同一事务域？由 coordinator 返回域 ID，还是由引用提供稳定 domain identity？
4. 事务对象是否天然支持嵌套调用？若 VBA 调用另一个 Host procedure，应该复用父事务还是建立 savepoint？
5. Rollback 与 Close 是否分离？建议分离：Rollback 结束事务语义，Close 释放资源；如何表达“Commit 已成功但 Close 失败”？
6. 默认协商失败时回退旧协议，还是返回错误？是否提供 strict atomicity 选项？
7. 数组、UDT、对象引用和动态数组元数据如何在 Snapshot/Stage 中保持类型身份与引用身份？

## 9.1 VBA 内部错误处理与 Host 事务边界（必须遵守）

事务边界必须按“最外层 Host 发起的 ByRef 调用”定义，不能按每一个 VBA Procedure frame 定义。

- VBA 内部的 Sub/Function/Property 调用共享当前 Host 调用的工作副本；普通 ByRef 赋值仍遵循 VBA 语言语义。
- 内层 Procedure 抛出运行时错误时，若外层 VBA 的错误处理器（例如 On Error Resume Next 或 On Error GoTo）接管并继续执行，则内层在错误发生前完成的 ByRef 修改仍属于外层工作副本。不能因为内层 frame 返回错误就自动回滚一个事务 savepoint。
- 若错误未被 VBA 调用栈中的处理器接管，导致最外层 Host 发起的 Procedure 调用失败，则 Host 原始位置不得执行写回；真正的 Host 事务在最外层边界 Rollback。
- 若错误被外层 VBA 处理，最外层 Procedure 最终正常返回，则将工作副本的最终值作为一次 Host 提交提交。此时即使 Err 对象保留了最近一次错误信息，也不代表整个 Host 调用失败。
- 因此 Savepoint 只用于真正嵌套的 Host 事务参与者/可重入 Host 调用，并且必须先定义 Host re-entrancy 与共享事务域；不得把普通 VBA Procedure 嵌套直接映射为 Savepoint。

回归测试固定以上语义：
- `TestHostProcedureHandledNestedVBARuntimeErrorCommitsFinalByRefValue`：内层修改后抛错，外层 Resume Next 处理并继续修改，Host 只在最外层成功边界写回一次最终值。
- `TestHostProcedureUnhandledNestedVBARuntimeErrorDoesNotWriteBackByRef`：内层错误未被处理，最外层 Host 调用失败，Host 原始值保持不变且不发生 Write。

这项约束优先于早期模型中“任何内层错误都回滚 savepoint”的宽泛描述；后者仅适用于明确建立独立嵌套 Host 事务语义的场景。

## 9.2 同一 EvaluationContext 的 Host 回调重入策略

当前 Session / EvaluationContext 持有可变执行状态（currentModule、错误处理帧、调用深度、调用栈和变量环境），且公开 API 明确要求嵌入方串行执行。Host 的 Read、Write、identity、lease 等回调如果在一次 Host ByRef 调用尚未结束时，再次通过同一个 Session 进入 Host ByRef API，会覆盖外层调用状态，不能被误认为普通 VBA 内部 Procedure 调用。

当前生产策略采用 fail-fast：
- 最外层 Host ByRef 入口在任何 Host capability / Read 回调前标记该 EvaluationContext 正处于 Host invocation。
- 同一 context 的第二次 Host ByRef 入口立即返回 `ErrHostArgumentInvocationReentrant`，不读取参数、不获取 Lease、不执行 VBA。
- 外层调用无论正常返回、返回错误或 panic，均通过 defer 清除标记。
- 该 guard 不声称支持并发调用；Session 仍须由嵌入方串行使用。它只检测同一执行上下文中的同步回调重入。
- 不同 EvaluationContext / Session 之间的调用不由该 guard 限制；跨 context 共享事务仍需未来 coordinator 显式定义事务域。

后续若要支持真正的 Host re-entrancy，必须引入独立的 invocation context / transaction context 栈，并明确父子事务共享、savepoint、错误传播和 Host location 域。不得移除此 fail-fast guard，除非替代机制已由集成测试证明安全。

## 10. 分阶段实施建议

- Phase A：只完成协议设计与失败状态矩阵，不改生产调用路径。
- Phase B：实现内存版事务 Host fixture，验证多 location 原子可见性、读取快照一致性、回滚和错误聚合。
- Phase C：定义最小公共 API 与根包别名，补齐外部包可用的集成测试。
- Phase D：在 Session 调用管线中增加全有或全无协商，旧协议作为兼容回退路径。
- Phase E：增加 race / 并发观察者测试，验证 Commit 前观察者只能看到旧状态、Commit 后只能看到完整新状态。
- Phase F：完善文档和 adapter conformance suite。

在 Phase B 的内存事务 fixture 证明语义前，不应进入 Phase D 的生产路径重构。
