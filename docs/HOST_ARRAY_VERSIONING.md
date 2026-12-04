# Host Array 版本化快照与条件写回设计

本文定义数组 Host ByRef 的可选乐观并发扩展。它补足标量 `VersionedArgumentReference` 的能力缺口，但不改变现有 Adapter 的兼容性，也不把多 location 调用描述为原子事务。

## 1. 问题边界

当前数组调用先采样 `ArrayArgumentMetadata`，再执行普通 `ArgumentReference.Read`，最后通过普通 `Write` 提交。即使 Adapter 分别对三个操作加锁，也可能出现：

- metadata 来自版本 N，而 Read 已经读到版本 N+1；
- VBA 执行期间 Host 数组被外部 ReDim 或替换；
- 写回覆盖快照之后的外部修改；
- 回滚恢复了元素值，却没有恢复与值绑定的 Bounds、ElementDefault 或 ElementTypeIdentity；
- alias wrapper 的 metadata、Read 和 Write 实际指向不同版本。

`ArgumentReferenceLease` 可以由 Adapter 在整个调用期间排他保护 location；但 UI 线程亲和、长时锁或无法持锁的宿主需要乐观并发策略。

## 2. 设计目标与非目标

目标：

1. 让数组声明 metadata 与数组值从同一个 Host 版本读取。
2. 提交时同时比较版本并替换数组值与完整声明 metadata。
3. 版本冲突不得覆盖 Host 在快照之后的修改。
4. 失败补偿必须使用提交成功返回的新 token，不能盲写。
5. 同 identity alias 共享一个版本快照和一个提交代理。
6. 旧的 `ArrayArgumentReference` Adapter 无需修改。

非目标：

- 不提供多个 Host location 的跨位置原子事务。
- 不推断 Go wrapper 是否指向同一底层存储。
- 不从 Variant 自动推导 Host 专属 metadata。
- 不替代 Host lease、线程亲和或 Adapter 自身的数据竞争安全。
- 不承诺撤销 Host Write 已触发的外部副作用。

## 3. 建议的可选 Runtime 契约

建议新增独立扩展接口，不修改既有接口：

```go
type VersionedArrayArgumentReference interface {
    ArrayArgumentReference
    ReadArrayWithMetadataAndVersion() (
        value Variant,
        metadata ArrayArgumentMetadata,
        version string,
        err error,
    )
    CompareAndWriteArray(
        expectedVersion string,
        value Variant,
        metadata ArrayArgumentMetadata,
    ) (newVersion string, err error)
}
```

该接口的关键约束：

- `ReadArrayWithMetadataAndVersion` 必须原子返回同一时点的数组值、完整 metadata 和非空 opaque token。
- 返回值中的 Bounds、ElementDefault、ElementTypeIdentity 等必须通过现有 `ArrayArgumentMetadata.Validate` 规则验证；解释器仍逐个验证每个 VBA 参数声明。
- `CompareAndWriteArray` 必须原子比较 token，并在 token 匹配时同时替换值与完整 metadata。
- token 不匹配返回专用版本冲突错误，且不得修改 Host 存储。
- 普通写入错误按接口契约不得修改 Host 存储；若 Adapter 不能保证这一点，必须返回明确的“可能部分提交”错误状态，不能伪装成普通 CAS 冲突。
- 成功必须返回非空新 token。成功写入却返回空 token 属于契约违例，必须报告 storage uncertainty，不得盲目补偿。
- 补偿调用仍使用最新成功提交返回的 token；若补偿冲突，必须保留外部更新并报告 rollback error。
- metadata 参数必须深复制或采用不可变值语义，避免 Adapter 与解释器共享可变 Bounds/Variant 内存。

## 4. 调用流程

1. 解析过程参数与 ByRef 位置。
2. 获取已声明支持的 Host lease（若有）。
3. 对每个数组参数协商可选版本化能力；只允许在相同非空 ArgumentReferenceIdentity 的 alias wrapper 中协商。
4. 对每个唯一数组 location 读取一次原子三元组：value + metadata + version。
5. 在任何 VBA 执行前，逐项检查全部 alias 参数的声明类型、Project/Module/UDT/Enum identity、Bounds/rank 与 metadata 兼容性。
6. 将快照导入单一 staging 数组；所有 alias cell 共享 staging 值。
7. 执行 VBA；ReDim Preserve、Erase、元素赋值只修改 staging。
8. 按首次出现顺序对每个唯一 location 执行一次 CompareAndWriteArray。
9. 若后续 location 提交失败，逆序补偿此前成功提交的 location；每次补偿使用该 location 最近一次成功返回的新 token。
10. 汇总主错误、版本冲突、补偿错误和 storage uncertainty；释放 lease。

## 5. 与现有接口的协商及回退

- 同一 identity 的任何 wrapper 实现新接口时，可以协商该能力；版本快照与提交都必须使用同一个选定的版本化视图。
- 不同 identity 不得共享版本化能力。
- 同 identity 的 alias 必须满足现有可互换存储语义；若 wrapper 的 metadata 或版本能力声明冲突，应在 Host Read 前拒绝。
- 所有 alias 均不支持新接口时，继续使用当前 metadata snapshot + Read + Write 路径，行为保持兼容。
- Adapter 同时支持 lease 和版本化数组时，解释器可在 lease 生命周期内继续使用版本化接口；这不构成跨 location 原子事务。

## 5.1 Lease 与版本化数组视图的共同事务域

- `ArgumentReferenceIdentity` 只用于 ByRef alias 分组，不代表 wrapper 共享锁、事务或版本域。
- Adapter 若通过不同 alias wrapper 暴露 `ArgumentReferenceLease` 与 `VersionedArrayArgumentReference`，两个 wrapper 必须实现 Runtime 的 `HostArgumentTransactionIdentity`，并返回相同的非空 opaque transaction identity。
- 解释器在读取版本化数组快照前完成该校验；缺失或不一致时拒绝调用，不进入 VBA，也不执行 CAS。
- 该标识描述的是同一个底层事务/同步域，不要求 Go wrapper 指针相同；Adapter 仍负责保证 lease 生命周期覆盖快照、条件写入及补偿。
- 不支持共同事务身份的 legacy Adapter 继续使用既有兼容路径；当一次调用确实组合 lease 与版本化数组视图时，不允许把“相同 ByRef identity”当作共同事务域的替代证明。

## 6. 错误模型

至少区分：

- 初始快照错误：没有执行 VBA，不发生写回。
- 空初始 token：Adapter 契约错误，执行前拒绝。
- 提交版本冲突：当前 location 未修改；已提交的前序 location 需要补偿。
- 普通提交错误：按契约视为未修改；若 Adapter 无法保证，应返回明确的部分提交状态。
- 成功提交但返回空 token：当前 location 可能已改变，记入 rollback uncertainty，不得猜测 token。
- 补偿版本冲突：保留外部更新，记录 RollbackErrors。
- 补偿成功但返回空 token：即使值可能恢复，版本状态仍不确定，记录 RollbackErrors。
- 多位置部分提交：`HostArgumentWriteError` 保留主错误和每个补偿错误；`StorageMayBeInconsistent` 必须反映未能确认恢复的 location。

错误类型应复用当前 Host ByRef 错误聚合风格，但版本冲突 sentinel 应明确区分标量和数组，或通过共享基础 sentinel + 类型化上下文表达，避免调用方误判。

## 7. 验收矩阵

实现前后必须覆盖：

1. 原子快照：metadata 与 value 同 token；不一致 Adapter 不得进入 VBA。
2. 空初始 token：执行次数为零、Write 次数为零。
3. 快照后外部 ReDim：提交冲突，外部 Bounds 与元素值保持不变。
4. 快照后外部元素修改：提交冲突，不覆盖外部值。
5. 成功提交：value、Bounds、ElementDefault、ElementTypeIdentity、ObjectTypeName/Identity 等完整 metadata 一起更新。
6. 连续 ReDim Preserve：只提交最终数组一次。
7. Enum 与 UDT：元素声明 identity 在快照、staging、提交和补偿中保持。
8. 多维数组：rank、所有下界、Preserve 限制在版本化路径中保持现有语义。
9. 同 identity 多 wrapper：只读取一次原子快照，只提交一次；后续 alias 不重复 Read/Write。
10. alias 类型冲突：在 VBA 执行和 Host 数组值读取前拒绝。
11. 后续标量/数组 location 提交失败：已提交数组按最新 token 补偿。
12. 补偿期间外部更新：CAS 失败，外部更新保留并报告 rollback error。
13. 空 post-write token、空 rollback token：均报告 storage uncertainty。
14. lease + versioned array 组合：lease 全程持有，release 错误仍正确聚合。
15. legacy Adapter：不实现新接口仍通过旧路径工作。
16. `go test -race ./...`：Adapter fake 和并发场景无数据竞争。

## 8. 实施顺序

- P10-ARRAY-VERSIONED-RUNTIME-CONTRACT：新增接口、冲突/令牌错误与契约文档。
- P10-ARRAY-VERSIONED-SNAPSHOT：Host procedure staging 通过原子三元组预检并保留版本 token。
- P10-ARRAY-VERSIONED-COMMIT：值与完整 metadata 条件写回、alias 能力协商。
- P10-ARRAY-VERSIONED-ROLLBACK：多 location 补偿、空 token 与外部冲突处理。
- P10-ARRAY-VERSIONED-REGRESSION：Enum/UDT、ReDim Preserve、多维数组、legacy Adapter、race 验收。

每一步都要先有最小可运行测试，再接入生产调用路径；不得仅凭接口声明勾选完成。
