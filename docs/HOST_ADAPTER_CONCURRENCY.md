# Host Adapter 并发与事务协议

本文定义 Host ByRef 参数跨越 VBA 解释器边界时的并发安全要求。它是 Host Adapter 的实现契约，不表示解释器已经提供锁、事务隔离或并发冲突检测。

## 1. 当前调用模型

`InvokePublicProcedureWithHostArguments` 的调用顺序为：

1. 解析过程和参数位置；
2. 对每个唯一 ByRef identity 获取可选 Host invocation lease；
3. 在 lease 生命周期内对数组参数采样声明元数据并完成类型/别名预检；
4. 对每个唯一 ByRef identity 读取一次原始值，建立解释器内 staging；
4. 在 staging 上执行 VBA 过程；
5. 过程成功后按首次出现顺序写回 Host；
6. 写回失败时，从失败位置开始逆序补偿已尝试的 Host 写入。

相同非空 `ArgumentReferenceIdentity` 会被合并为一个逻辑位置。首个 wrapper 是该位置的 Read/Write 代理；后续 wrapper 不会自动参与提交或回滚。数组元数据跨 wrapper 缓存还要求显式实现 `ArrayArgumentReferenceIdentity`，并保证 `ArrayStorageIdentity` 与 ByRef identity 相同。

## 2. 解释器当前不提供的保证

上述 staging/补偿机制只约束一次调用内部的写回顺序，不等价于数据库事务，也不是并发控制机制。当前接口没有要求解释器在 metadata、Read、执行、Write 之间持有 Host 锁，也没有统一的存储版本令牌。

因此不能假设：

- metadata 与随后 Read 一定来自同一个 Host 版本；
- Host 值在 Read 后不会被 UI、事件回调、其他 goroutine 或外部自动化客户端修改；
- Write 失败意味着 Host 完全没有发生修改；
- 补偿写回可以撤销已经触发的事件、通知、文件 I/O 或其他外部副作用；
- 相同 identity 的两个 wrapper 天然线程安全或可重入；
- 解释器的 staging 能阻止两个并发 VBA 调用发生 lost update。

Adapter 必须明确说明其实际提供的保证。不得将“单次 Read/Write”描述为“原子事务”。

## 3. Adapter 最低要求

### 3.1 单次操作安全

每个 Reference 的 `Read`、`Write` 和数组 `ArrayMetadata` 必须遵守 Adapter 自身的数据竞争安全约束。若多个 goroutine 可能并发访问同一对象，Adapter 应自行同步；不能要求解释器通过 Go 对象指针推断共享关系。

### 3.2 Identity 稳定性

在一次调用的完整生命周期内，identity 必须稳定且不得跨不同 Host 存储位置碰撞。共享 identity 的 wrapper 必须具有可互换的 Read/Write 语义。Identity 仅用于别名归并，不是锁，也不是版本号。

### 3.3 元数据和值的一致性

数组 Adapter 必须保证 `ArrayMetadata` 与紧随其后的 `Read` 之间的声明/存储关系符合其公开承诺。若允许并发重分配或声明变化，应通过版本检测或外部锁避免解释器把旧 metadata 与新数组值组合使用。

### 3.4 写回语义

`Write` 应尽可能采用单次逻辑替换：成功时值和数组元数据一致；失败时必须文档化是否可能已部分修改。解释器会尝试补偿，但 Adapter 不能把补偿失败隐藏为成功。

## 4. 推荐的并发策略

按宿主能力选择，不应由解释器强制采用一种锁策略：

- **调用方串行化**：适合 UI 线程绑定对象。所有访问必须回到同一宿主线程；禁止从任意 goroutine 直接调用。
- **对象级互斥锁**：适合纯 Go 内存对象。锁应覆盖一次完整 Host 调用事务，而不只是单个 Read/Write；锁的生命周期由 Adapter/调用入口管理。
- **乐观版本校验**：适合无法长时间持锁的存储。快照时读取版本，提交前比较版本；版本变化则返回明确冲突错误，不得覆盖并发更新。
- **宿主原生事务**：若 Office/外部存储提供事务或批量更新能力，Adapter 可在事务中实现 staging 提交；仍需定义失败与回滚边界。

不要在解释器内部新增全局锁。不同 Host 对象应能并行执行；Host 回调可能重入解释器，锁策略必须避免跨线程等待和重入死锁。

## 5. 后续 API 设计约束

若增加可选事务扩展接口，必须先解决以下问题再落地：

1. 锁/事务由谁获取和释放，如何保证所有错误路径释放；
2. 同一调用中多个 identity 如何排序获取锁，避免死锁；
3. 相同 identity 的多个 wrapper 如何共享同一 lease；
4. metadata、Read、Write、rollback 是否处于同一 lease；
5. Host 回调重入时采用可重入锁、拒绝重入还是线程亲和调度；
6. 版本冲突发生在执行前、提交前或部分提交后时，错误如何表达；
7. 多个 Host storage 无法提供共同事务时，如何准确报告部分提交与补偿失败。

未经上述设计和并发测试，不得把新增接口命名为原子事务保证。

## 6. 必须补充的验证矩阵

- 两个 goroutine 同时调用同一 Host location：无数据竞争；若使用乐观并发，至少一个冲突必须被检测。
- 两个 goroutine 调用不同 Host locations：允许并行，不被全局锁串行化。
- metadata 与 Read 之间发生数组 ReDim：拒绝不一致快照，或通过 lease 保证同版本。
- Host 在 VBA 执行期间被外部修改：提交前检测冲突，不静默覆盖。
- 同一 identity 的多个 wrapper：只获取一次事务 lease，且提交/回滚代理一致。
- Host 回调重入：行为确定，不死锁、不重复释放 lease。
- 第二个 storage 提交失败：验证首个 storage 补偿、错误聚合及实际不一致状态。
- 取消、panic/异常退出和所有提前返回路径：lease/锁均被释放。

在可运行的 Go race 环境中，至少执行相关并发测试及 `go test -race ./...`。Race 检测通过也不能替代语义级 lost-update / version-conflict 测试。

## 7. 当前结论

当前 GoVBA 提供的是单次调用内的 ByRef staging、别名归并、顺序写回和尽力补偿。Host Adapter 负责线程安全、版本一致性和外部副作用边界。下一阶段应先引入可选的 Host 调用 lease / version contract，并通过真实并发测试验证，再决定是否接入默认调用路径。


## 8. 可选的 ByRef invocation lease（已接入）

Runtime 新增可选扩展 `runtime.ArgumentReferenceLease`：

```go
type ArgumentReferenceLease interface {
    ArgumentReference
    AcquireArgumentLease() (release func() error, err error)
}
```

实现此扩展的引用可在一次公开过程调用期间保护自己的 Host location。解释器在数组 metadata 采样之前获取 lease，并一直持有到 Host Read、VBA 执行、Write/补偿回滚全部结束。旧的 `ArgumentReference` 实现无需修改，仍保持原有行为，但不会自动获得并发保护。

获取规则：

- 同一非空 `ArgumentReferenceIdentity` 只获取一次 lease。若首个 Read/Write 代理没有实现 lease 扩展，解释器会从同 identity 的其他 wrapper 中选择首个实现扩展者作为 lease provider；该 provider 必须保护同一 Host location。
- 没有 identity 的引用按 supplied argument 位置视为独立 location。
- 按稳定 key 排序获取，按逆序释放，降低多个 location 之间的锁顺序死锁风险。
- 获取中途失败时，已成功获取的 lease 立即逆序释放，且不执行 Host Read/Write。
- 所有正常返回、VBA 执行失败、Host 写回失败和补偿路径均通过 defer 释放 lease；释放错误会与调用错误合并返回。

该接口只为选择实现它的单个 Host location 提供调用期保护。它不把多个 location 变成一个原子事务；没有实现 lease 的引用仍由 Adapter 自行协调。Adapter 必须定义 lease 的重入策略、线程亲和要求和释放错误语义。若成功提交后释放失败，调用可能返回释放错误，但 Host 写入不因此自动撤销。


## 9. Lease 错误与异常退出的补充语义

解释器在释放多个 location 的 lease 时按获取顺序逆序尝试全部 release；某个 release 返回错误或 panic 不会阻止其他 lease 的释放。错误通过聚合错误返回。Host 调用期间发生 panic 时，调用入口的 defer 仍会尝试释放全部已获取租约，然后保留 panic 传播语义。

Adapter 的 release 实现应当幂等或至少满足“一次成功获取对应一次 release”的契约；调用方不应跨 goroutine 并发调用同一 release closure。


## 10. 可选的标量 ByRef 版本校验

Runtime 新增 `VersionedArgumentReference`，用于不适合在整个 VBA 执行期间持锁的标量 Host ByRef location：

```go
type VersionedArgumentReference interface {
    ArgumentReference
    ReadWithVersion() (value Variant, version string, err error)
    CompareAndWrite(expectedVersion string, value Variant) (newVersion string, err error)
}
```

`ReadWithVersion` 必须原子地返回同一快照中的值和非空 opaque token。`CompareAndWrite` 必须原子比较 token 并写入；token 不匹配时返回 `runtime.ErrHostArgumentVersionConflict`，且不得修改 Host 值。成功时返回新的非空 token。解释器提交前使用快照 token；若冲突则拒绝覆盖，并对本次调用中此前已提交的 location 尝试按各自最新 token 补偿。补偿本身也执行 compare-and-write，因此若期间又发生外部修改，会报告 rollback error 而不会覆盖外部更新。

当前版本令牌扩展只用于**标量 ByRef**。数组参数的 metadata 与数组值必须处于同一 Host 版本；当前接口尚未提供 versioned metadata snapshot，因此数组仍使用普通 Read，并应由 `ArgumentReferenceLease` 或 Adapter 自身同步保证 metadata/Read 一致。不要将标量版本令牌能力误认为数组快照保证。

该接口与 lease 可组合：若 Adapter 同时实现两者，解释器仍会在 lease 生命周期内执行 compare-and-write；否则由 CAS 检测从快照到提交之间的并发修改。token 必须由对应 reference 解释，解释器不解析、不排序，也不跨 location 比较。


## 11. 多位置 CAS 补偿失败

若一个 Host location 的 compare-and-write 已成功，而后续 location 提交失败，解释器会尝试用前者成功提交后返回的新 token 执行补偿 CAS。补偿期间若该 location 又被外部修改，补偿 CAS 必须失败并保留外部值；解释器通过 HostArgumentWriteError.RollbackErrors 暴露该失败，StorageMayBeInconsistent() 返回 true。此状态意味着调用未能恢复所有已提交位置，调用方必须按错误信息处理部分提交，而不能假设跨 location 具备原子性。


## 12. 同 identity alias 的版本能力协商

一个调用可能通过多个 wrapper 暴露同一个 Host location。解释器按 ArgumentReferenceIdentity 将它们归并为一个 staging location。若首个 wrapper 未实现 VersionedArgumentReference，解释器会在同 identity 的 alias wrapper 中寻找该可选能力；一旦找到，则通过该版本化视图读取快照并执行 CAS。不得从不同 identity 的 Host location 借用版本化能力。所有 alias 必须满足 ArgumentReferenceIdentity 契约：它们确实是同一可互换存储位置的视图。


## 13. 版本令牌契约违例

初始 ReadWithVersion 返回空 token 时，解释器必须在执行 VBA 过程之前拒绝该引用。CompareAndWrite 成功但返回空的新 token 属于 Adapter 契约违例：Host 值可能已经发生改变，解释器不得把它当作“CAS 未提交”而跳过当前 location 的状态报告，也不得通过重新读取一个 token 后盲目覆盖，因为读取后可能已经发生新的外部写入。此时应将当前 location 作为潜在不一致项报告。CompareAndWrite 返回普通错误或版本冲突时，Adapter 契约要求不修改 Host 值。


补偿 CAS 若返回 nil error 但空的新 token，同样属于契约违例。即使 Host 值可能已经恢复，也必须把该 location 记录为 rollback uncertainty：解释器无法确认新的版本状态，不能将该补偿报告为完全成功。


## 14. 跨 wrapper 能力组合的额外约束

同一 identity 的多个 wrapper 可以分别提供 staging 代理、lease provider、版本快照/CAS provider；解释器按参数顺序确定性选择各项可选能力。但这种能力协商**不自动证明**这些 wrapper 共享同一把锁、同一版本域或同一个宿主事务。

Adapter 必须保证以下条件，否则不得让这些 wrapper 声明相同 identity：

- 所有 wrapper 指向同一个逻辑存储位置，且 Read/Write 视图可互换；
- lease provider 的 lease 覆盖版本快照 provider 与 CAS provider 所访问的同一底层存储；
- versioned snapshot 返回的 token 必须由被选中的 CAS provider 理解，且 token 的比较与写入针对同一版本域；
- 数组版本化快照的值、metadata 与 token 必须属于同一个原子快照；数组 CAS provider 必须提交到该快照对应的存储；
- 若 wrapper 之间无法共享这些语义，应使用不同 identity，并通过宿主级事务协调，而不能依赖解释器 alias coalescing。

解释器的确定性选择只消除“选中了哪个 wrapper”随 map 遍历变化的问题；它不能验证两个 Adapter wrapper 是否真的共享锁或事务上下文。Adapter 应在构造 wrapper 时建立共同的 storage/transaction handle，并在测试中验证 lease 持有期间版本快照与 CAS 均访问该 handle。

新增回归覆盖 lease provider 与 scalar versioned provider 分属不同 alias wrapper 的组合：lease 在 Host 调用期间持有，版本化快照与 CAS 只执行一次，release 时确认 CAS 已完成。该测试验证调用顺序，不替代 Adapter 对共享底层存储的真实性保证。


### 14.1 数组版本化 provider 的确定性选择

对于同一 ByRef identity 暴露多个 VersionedArrayArgumentReference 的情况，解释器按 supplied 参数顺序选择第一个具备版本化数组能力的 wrapper，并由该实例同时执行 ReadArrayWithMetadataAndVersion 与 CompareAndWriteArray。不得从一个 wrapper 读取快照、再从另一个 wrapper 执行 CAS；opaque token 只对产生它的版本域有效。

回归测试 TestHostProcedureVersionedArraySelectsFirstCapableAliasInArgumentOrder 覆盖两个 alias wrapper 都支持版本化数组接口的场景，断言只有第一个 wrapper 收到 snapshot 与 CAS 调用。该测试验证解释器选择规则；Adapter 仍须保证共享 identity 的 wrapper 指向同一逻辑数组存储，并遵守本节前述原子快照契约。


## 14.2 Lease 与版本化数组的共同事务身份

Runtime 提供可选 `HostArgumentTransactionIdentity` 契约。若同一 ByRef identity 的 lease provider 与 versioned array provider 由不同 wrapper 提供，二者必须返回相同的非空 opaque transaction identity。解释器在数组原子快照前校验该身份；缺失或不一致时拒绝调用，不读取版本化快照、不执行 VBA、不执行 CAS。

该身份用于证明两个能力视图属于同一 Host 事务/同步域，不替代 `ArgumentReferenceIdentity`：前者标识事务域，后者用于 ByRef location alias 合并。Adapter 应从同一个底层 storage/transaction handle 派生这两个 wrapper 的身份，不能仅为通过校验而返回相同常量。

当 lease 与 versioned array 能力由同一个 wrapper 提供时，也应实现该身份接口；当一次调用实际组合了 lease 与版本化数组视图时，解释器要求所选 provider 都实现并匹配该接口。没有 lease 的 legacy/versioned Adapter 不受该组合校验影响，但必须自行保证其并发安全。

## 14.3 版本化数组租约并发验证

集成测试 `TestHostProcedureVersionedArrayLeasePreventsLostUpdatesAcrossContexts` 使用 8 个独立 EvaluationContext 并发递增同一个 Host 数组元素，每个 Context 执行 25 次。Adapter 使用共享 mutex lease 覆盖 metadata preflight、原子数组快照、VBA staging 与 CAS。测试断言最终值为 200，且快照与 CAS 各执行 200 次。

该测试验证语义级 lost-update 防护；仍需在 Go race 环境执行 `go test -race ./...`。它不证明多个 Host location 具备跨位置原子事务，也不验证任意外部回调的重入行为。

## 14.4 Lease 重入与线程亲和

`ArgumentReferenceLease` 是调用期资源，不隐含可重入性。Adapter 必须明确其 lease 是否可重入、是否绑定 goroutine/宿主线程，以及 Host 回调在持有 lease 时再次进入同一 location 的处理方式。若底层锁不可重入，Adapter 应提供确定的 fail-fast/调度策略，不能让回调无限等待自身持有的 lease。解释器不会在未知 Adapter 上自动升级为可重入锁，也不会通过全局锁解决该问题。

## 15. Lease acquisition 返回错误时的部分资源清理

`AcquireArgumentLease` 若在部分获取资源后返回错误，可以同时返回非 nil release closure；解释器会立即调用该 closure，再按逆序释放此前已成功获取的 location leases。Adapter 应确保这种错误路径返回的 cleanup closure 可安全调用，并且只清理本次尝试已获取的资源。若没有发生任何部分获取，应返回 nil release。清理函数的错误或 panic 会与原始 acquisition error 及此前 leases 的清理错误一起保留；不能因一个 cleanup 失败而跳过其他 location 的释放。
部分获取路径的 cleanup closure 即使 panic，解释器也会将 panic 转换为清理错误，并继续释放此前成功获取的 leases。Adapter 的 cleanup closure 应避免 panic；若确实发生，解释器只能报告异常，无法保证 Adapter 内部已释放全部资源。

## 14.5 EvaluationContext 的同步嵌套调用与并发边界

`EvaluationContext` 包含当前模块、变量环境、错误处理状态、调用深度、调用栈及待处理调用位置等可变执行状态。当前实现通过调用帧保存/恢复这些字段，支持 Host Adapter 在外层调用的同步回调中再次调用同一 Context 的公开过程；集成回归 `TestHostProcedureNestedInvocationRestoresOuterModuleContext` 覆盖了 Host ByRef `Read()` 回调触发内层调用、内外层模块包含同名过程、返回后外层继续按自身模块解析的场景。

这项保证不等于 `EvaluationContext` 可被多个 goroutine 并发执行。除非后续引入并验证完整的 Context 级同步与状态隔离，否则同一 Context 的执行入口应由调用方串行化；需要并行执行时使用独立 Context，并通过 Host Adapter 的 lease/version 协议协调共享存储。

该测试使用不同 Host location，不覆盖同一不可重入 Lease 在回调中被递归获取的情形。后者仍由 Adapter 明确选择可重入、fail-fast 或宿主线程调度策略；不得仅凭 Context 支持同步嵌套调用就推断同一存储 Lease 可重入。


## Scalar versioned ByRef transaction domain

When a scalar `VersionedArgumentReference` and an invocation lease are exposed by different wrappers for the same non-empty `ArgumentReferenceIdentity`, both wrappers must implement `HostArgumentTransactionIdentity` and return the same non-empty opaque value. The interpreter rejects a mismatch before calling `ReadWithVersion` or entering VBA. An alias identity alone identifies a logical location; it does not prove that a lease and a CAS token belong to the same lock or version domain. This is the scalar counterpart of the versioned-array rule.


## 14.6 Scalar lease transaction identity negative coverage

Scalar versioned capability composition is rejected if either wrapper omits `HostArgumentTransactionIdentity`, returns an empty identity, or returns an identity different from the lease wrapper. Regression tests cover empty and mismatched identities and assert that the versioned provider is not read, no CAS/write occurs, and any acquired lease is released. The matching non-empty path remains covered by `TestHostProcedureNegotiatesLeaseAndVersionedProviderAcrossDifferentAliases`. These tests verify interpreter negotiation; they cannot prove that an adapter's opaque identity truthfully represents its underlying lock/storage transaction.
