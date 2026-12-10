# GoVBA Host Adapter 公共 API

根包 `github.com/jilieryuyi/go-vba` 提供不依赖 `internal/*` 的嵌入入口。

## 创建会话与类实例

```go
package main

import (
    "log"

    "github.com/jilieryuyi/go-vba"
)

func main() {
    session := govba.NewSession()
    source := `Private count As Long
Public Property Get Value() As Long
    Value = count
End Property
Public Property Let Value(newValue As Long)
    count = newValue
End Property
Public Function Add(delta As Long) As Long
    Add = count + delta
End Function`

    if err := session.RegisterClassModule("Counter", source); err != nil {
        log.Fatal(err)
    }
    counter, err := session.NewObject("Counter")
    if err != nil {
        log.Fatal(err)
    }
    if err := counter.LetMember("Value", govba.Long(40)); err != nil {
        log.Fatal(err)
    }
    result, err := counter.InvokeMember("Add", []govba.Value{govba.Long(2)})
    if err != nil {
        log.Fatal(err)
    }
    number, err := result.Int64()
    if err != nil {
        log.Fatal(err)
    }
    log.Println(number) // 42
}
```

## 调用协议

- `HostObject` 统一提供成员读取、Let/Set、方法调用、命名参数调用、索引属性和默认成员入口。
- `CallArgument{Name, Value}` 支持命名参数；空名称表示位置参数。
- 命名调用和属性赋值返回参数副本，其中包含 ByRef 写回结果。
- `AssignmentKind` 区分 `LetAssignment` 与 `SetAssignment`。
- `Value` 是不透明 Variant 包装，提供标量、Decimal、Date、Object、Array、UDT 构造器，以及数组边界/元素、UDT 字段和标量读取方法；`Clone` 提供防御性深拷贝，`Is` 按 VBA 对象引用身份比较。
- `Session.RegisterObjectFactory` 可注册由宿主创建的 `HostObject`，适配器会将其桥接为解释器的成员读取、调用、Let/Set 和默认成员协议；宿主对象身份通过 `VBAObjectIdentity` 保持稳定。

## 标准模块与多项目调用

`Session.RegisterModule` 注册标准模块。宿主可通过 `InvokePublicProcedure` 调用模块公开过程；对于 ByRef 参数，先用 `ReferenceVariable` 或 `ReferenceModuleVariable` 获取稳定变量引用，再通过 `ProcedureArgument.Reference` 传入。

多个 Session 可分别代表独立 VBA 项目。调用方通过 `RegisterProjectReference` 绑定项目别名，再使用 `InvokeReferencedPublicProcedure` 调用被引用项目的公开过程。项目身份可通过 `SetProjectIdentity` 设置。项目引用仍遵循解释器的冻结时机与执行协调器规则。

```go
library := govba.NewSession()
_ = library.SetProjectIdentity("Example.Library")
_ = library.RegisterModule("Math", `Public Function Twice(value As Long) As Long
    Twice = value * 2
End Function`)

client := govba.NewSession()
_ = client.RegisterProjectReference("Lib", library)
result, err := client.InvokeReferencedPublicProcedure(
    "Lib", "Math", "Twice",
    []govba.ProcedureArgument{{Value: govba.Long(21)}},
)
```

## Host-backed For Each 枚举器生命周期

解释器内部的 Host 集合枚举协议由 ForEachProvider、Enumerator 和可选的
EnumeratorCloser 组成。它是语言运行时与宿主集合之间的边界，不要求宿主
实现 Excel、Word 或 PowerPoint 的对象模型。

```go
type Enumerator interface {
    Next() (value Variant, ok bool, err error)
}

type ForEachProvider interface {
    VBAForEach() (Enumerator, error)
}

type EnumeratorCloser interface {
    Close() error
}
```

适配器实现时应遵守以下约定：

- 每次 VBAForEach 返回一个独立枚举会话；不得把同一可变游标隐式共享给
  同一集合的多个嵌套或重入循环。
- Next 返回 ok=false, err=nil 表示正常耗尽；适配器应保持耗尽状态稳定，
  不得在后续调用中意外重新开始枚举。
- 返回的 Variant 必须遵循 GoVBA 的值所有权约定。若元素包含需要显式释放的
  Host 对象引用，必须使用对应的 Variant/对象引用所有权协议，不能依赖
  Enumerator.Close 代替逐个元素的引用释放。
- 如果枚举器持有 COM cursor、数据库游标、文件句柄或其他外部资源，应实现
  可选的 Close() error。不持有外部资源的轻量枚举器无需实现它。
- Close 成功后应幂等；返回错误或发生 panic 表示释放尚未确认，调用方可能
  再次调用。适配器必须保证重试不会重复释放已成功释放的底层资源。
- 枚举器在 VBA 错误等待 Resume / Resume Next 时仍由原循环持有。
  不得在第一次 Next、元素赋值或循环体失败时提前关闭，也不得在恢复时
  重新调用 VBAForEach，否则会跳过或重复元素。
- 正常耗尽与 Exit For 会结束该枚举会话；嵌套循环按内层先结束、外层后结束
  的顺序释放。若执行错误使循环无法继续，EvaluationContext 接管未完成的
  cleanup，并在 Close() 时重试。

EnumeratorCloser 是可选能力，不改变最小 Enumerator 接口，因此已有
Host enumerator 不需要为了兼容而增加方法。该内部协议目前不等同于根包的
公开 API；外部集成应使用仓库公开支持的 Session/HostObject 接口，不能导入
Go 的 internal/* 包。
## 当前边界

当前公开 Session 支持注册 Class Module 与标准模块源码、创建类实例、注册宿主对象工厂、调用公开过程、传递 ByRef 变量引用，以及跨 Session 项目引用。它还不是完整的 VBA Project 文件加载器：工程文件导入、模块自动发现、Type Library 引用解析、项目初始化/终止顺序和完整生命周期管理仍待实现。公开 Value 已覆盖常用标量、Decimal、Date、Array 和基础 UDT 字段；更完整的类型元数据、带声明身份的 UDT/枚举构造及高级数组分配策略仍待完善。公开事件订阅和 WithEvents 桥接也尚未完成。

一个 Session 及其对象必须由宿主串行访问；当前不承诺并发安全。GoVBA 不实现 Excel、Word 或 PowerPoint 对象模型，宿主应通过该调用边界连接自己的 Office 内核。

外部属性访问遵循相同规则，且必须保留 Type Library 中的调用种类：`PropertyGet`、`PropertyPut` 与 `PropertyPutRef` 分别对应读取、值赋值和对象引用赋值。适配器应按请求中的 `InvokeKind` 执行对应操作；任一访问器失败，都应返回结构化 HostError，由当前 VBA 过程的 `On Error` 处理。不要把 PropertyPutRef 静默降级为 PropertyPut，也不要在宿主层提前吞掉访问器错误。

## 外部 Dispatch 调用与 VBA 错误处理

通过 Type Library 注册的外部方法或属性，其 `DispatchMemberInvoker.InvokeDispatch` 返回错误时，会沿当前 VBA 语句的执行错误路径进入 `MapExecutionError` 和 `Err` 状态更新。适配器应返回带有明确 Number/Description/Source 的 `runtime.HostError`；若 Number 为零，运行时会尝试按底层 Cause 分类标准 VBA 错误号。

当调用方启用了 `On Error Resume Next` 时，外部 Dispatch 错误应作为当前调用语句的错误处理，后续语句继续执行；`On Error GoTo` 则由当前有效过程处理器接管。适配器不应自行修改解释器的 `Err` 对象，也不应吞掉需要由 VBA 错误处理器处理的失败。VBA 代码可通过 `Err.Number`、`Err.Description`、`Err.Source`、`Err.HelpFile` 和 `Err.HelpContext` 读取映射结果，并通过 `Err.Clear` 清理公开 Err 属性。

## HostError 的多重 Cause 与 VBA 错误映射

宿主可以用 `errors.Join` 将平台错误与额外诊断原因组合后传入 `runtime.NewHostError`。GoVBA 的错误映射按以下规则处理：

- HostError 提供非零 VBA 错误号时，该错误号和描述优先，不被 Cause 中可识别的解释器错误覆盖。
- HostError 错误号为 0 时，运行时尝试根据 Cause 链识别标准 VBA 错误，例如 `fs.ErrPermission` 映射为错误 70。
- HostError 显式提供的 Description、Source、HelpFile、HelpContext 在上述分类过程中保留。
- `errors.Join` 中的各个 Cause 均应继续可通过 `errors.Is` / `errors.As` 检查；附加诊断原因不会因 VBA 错误号分类而丢失。

这使 Office 内核适配器可以同时提供稳定的 VBA 错误语义和底层存储/自动化提供程序的诊断信息。

## Err.LastDllError 与宿主 DLL 调用

宿主通过公开 API `Session.RecordLastDllError(value int32)` 将最近一次原生 DLL 调用的系统错误码写入当前 Session 的 VBA Err 状态。应在 DLL 调用返回后立即记录，避免后续操作覆盖操作系统的线程局部 last-error 值。

```go
// Immediately after the native call:
if err := session.RecordLastDllError(int32(getLastError())); err != nil {
    return err
}
```

VBA 可通过只读属性 `Err.LastDllError` 读取该值；VBA 代码不能直接赋值。每个 Session 独立保存该值，`Err.Clear` 会将其重置为 0。 `Err.Raise` 和对 `Err.Number` 等普通属性的赋值不会代替宿主更新该值，也不会隐式清零；只有宿主再次调用 `RecordLastDllError` 或 VBA 执行 `Err.Clear` 才会改变/清除它。GoVBA 不执行或加载原生 DLL；调用 DLL、获取系统错误码及其平台差异均由宿主负责。

## Err.Raise 的项目来源默认值

- `Session.SetProjectIdentity` 设置项目身份后，`Err.Raise` 在 Source 未提供且当前 `Err.Source` 为空时，使用该项目身份作为默认 Source。
- 如果当前 `Err.Source` 尚有未清除的值，省略 Source 会沿用该值；显式传入 `Empty` 则会将 Source 设为空字符串。此规则与 VBA Err 对象的可选参数复用语义一致。
- 未显式设置项目身份的 Session 使用 `GoVBA` 作为默认来源标识。该默认值只用于 Err.Raise 的 Source；宿主错误仍可通过 `HostError` 提供自己的 Number、Description、Source 和 Help 元数据。

## ByRef Lease 的异常与清理契约

实现 `runtime.ArgumentReferenceLease` 的 Host Adapter 必须遵守以下约定：

- 传入 ByRef 的 `ArgumentReference` 不得是 Go typed-nil；解释器会在调用任何 identity、Lease、数组元数据或读写回调前拒绝此类引用，避免接口非 nil 但底层指针为 nil 时触发 panic。
- `HostArgumentTransactionIdentity()` 是 Host 回调；解释器在每次 Lease/versioned provider 配对校验中，对两侧 provider 各采样一次，并只比较这两个快照。Adapter 必须在一次调用期间保持事务身份稳定，不得依赖解释器重复调用该方法刷新事务身份。
- `ArgumentReferenceIdentity()` 必须在一次 Host procedure 调用期间保持稳定。解释器会在任何 Host Lease、元数据或值读取回调之前，对每个 ByRef 参数采样一次，并将该快照用于 Lease 分组、别名判定、数组元数据缓存及版本化引用选择；Adapter 不得依赖同一次调用中重复调用该方法来刷新身份。
- `AcquireArgumentLease` 成功时必须返回非 nil release 函数；release 函数应当可安全地由调用方执行一次。 实现可选 Lease 接口的引用也不得是 Go typed-nil；解释器会在获取任何 Lease 前将其作为协议错误拒绝。 如果返回 `nil, nil`，解释器会将其视为协议错误，并清理此前已经获取的 Lease。
- 如果获取过程失败但已经部分占有资源，应同时返回错误和 cleanup 函数。解释器会先执行该部分 cleanup，再按 LIFO 顺序释放此前成功获取的 Lease。 只有清理仍有失败项时才会保留 retry cleanup handle；若本轮已全部释放成功，不会把空清理任务挂到 EvaluationContext。获取回调 panic 时同样遵循这一规则。
- 如果获取或释放回调 panic，解释器会尽可能清理此前已获取的 Lease。Adapter 应优先返回 error，而不是使用 panic 表示可预期的失败。
- release 返回错误或 panic 表示资源清理状态可能不完整；调用方应检查结构化错误，而不能假定 Host 状态已完全恢复。
- acquisition panic 被包装为 `HostArgumentLeaseAcquirePanicError`；invocation 期间 panic 且 Lease 清理也失败时，被包装为 `HostArgumentInvocationPanicError`。当原始 panic payload 是 `error` 时，`errors.Is` / `errors.As` 可同时遍历原始 panic cause 与 cleanup cause；原始 payload 始终可从错误的 `Value` 字段读取。
- 正常调用完成后发生的 Lease release failure 会作为 `HostArgumentLeaseReleaseError` 返回。`WritesCommitted == true` 仅表示本次调用的全部 staged Host writes 均已成功完成；它不是“至少写过一个 location”的标志，也不表示多个 location 具备底层全局原子性。
- 如果写回中途失败，即使前面已有 location 成功写入，`WritesCommitted` 仍为 `false`；部分提交和补偿是否失败，应检查 `HostArgumentWriteError`、`RollbackErrors` 与 `StorageMayBeInconsistent()`。因此，`WritesCommitted == false` 不能单独推出 Host storage 未发生变化或已恢复原状。

Lease 只保证遵守同一逻辑 Host location 的协作式互斥；它不自动构成多个 Host location 之间的全局原子事务。Adapter 必须确保同一 location 的别名共享一致的 Lease 互斥域，并避免在持有 Lease 时从其他路径绕过该互斥协议修改底层存储。

## Versioned ByRef 写回的失败原子性

- `VersionedArrayArgumentReference.CompareAndWriteArray` 必须把版本比较、数组值替换和声明元数据替换作为一个原子操作执行。
- `VersionedHostArrayArgumentReference.ReadArrayWithMetadataAndVersion` 必须返回同一版本的数组值、完整声明元数据和非空版本 token。三者不能分别采样后拼接；公开适配层会在进入解释器前验证值与元数据的 bounds、rank、元素默认值及声明身份一致。快照不一致时调用会在 VBA 执行前失败。 如果快照回调 panic，公开适配层会将其转换为 `HostArgumentCapabilityPanicError`，并保留原始 panic 值（若为 error，可通过 `errors.Is/As` 检查），不会把该 panic 直接传播出适配层。 版本 token 也必须非空；读取时为空会在执行前返回 `ErrHostArrayVersionTokenInvalid`。成功写入却返回空 token 时，底层写入可能已经生效，适配层会返回同一错误，调用方必须将其视为提交后状态不可安全继续版本化，而不能假定写入未发生或自动重试。
- **只要返回非 nil error（包括版本冲突），适配器就必须保证本次调用没有修改数组值与元数据。** 这不排除其他并发写入者在调用期间独立修改存储；适配器不能把并发写入伪装成自身修改，也不能在补偿时覆盖该并发结果。 解释器在当前版本化位置的 CAS 返回错误后不会使用旧 token 再做补偿；因为如果适配器先修改存储再返回错误，旧 token 可能已失效，盲目回滚既不可靠也可能覆盖并发更新。
- 成功返回必须提供非空的新版本 token。若适配器在修改后无法提供 token，解释器会报告写回结果不确定，并将 Host 存储标记为可能不一致。
- 无法满足“错误即未修改”保证的宿主引用，不应实现该可选版本化接口；应使用普通引用协议，并自行明确其 `Write` 的部分写入与补偿语义。


## Host transaction conflict error contract

事务型 Adapter 检测到快照失效或乐观并发冲突时，应返回可由 `errors.Is` 识别的 `govba.ErrHostArgumentTransactionConflict`，并可附带具体 location、版本或宿主诊断信息：

```go
return fmt.Errorf("%w: location %q", govba.ErrHostArgumentTransactionConflict, locationID)
```

该错误必须是确定性失败：本次事务不得发布任何 staged location。不要只返回包含 “conflict” 的普通字符串，也不要把确定性冲突包装为 `ErrHostArgumentCommitOutcomeUnknown`。只有无法确认 Commit 是否已发布时，才使用 outcome-unknown sentinel。调用方应通过 `errors.Is` 判断冲突类型，不应解析错误文本。

## Host Adapter 一致性验收矩阵

当前仓库的 Host ByRef 协议由解释器内部接口承载，以下矩阵作为实现和回归验收标准。新增 Host Adapter 时，应为每种底层存储实现对应的测试替身，并复用这些行为断言；不能只验证“调用成功”。

| 能力域 | 必须验证的行为 | 关键回归测试 |
|---|---|---|
| Scalar ByRef | 单次读写、别名合并、写回失败、逆序补偿 | `host_procedure_transaction_test.go` |
| Versioned Scalar | 初始 token 非空、CAS 冲突不覆盖外部更新、提交后 token 非空 | `host_argument_lease_test.go` |
| Array ByRef | 声明元数据与值一致、ReDim/Erase 后元数据同步、补偿恢复 bounds | `host_procedure_repeated_redim_test.go` |
| Versioned Array | 原子快照、CAS 失败不修改值/元数据、冲突时不使用旧 token 补偿 | `host_procedure_versioned_array_test.go` |
| Mixed Array + Scalar CAS panic | 后续 Scalar CAS 发布后 panic 时，标记该 Scalar 结果未知，同时用数组提交后的新 token 逆序补偿先前 Array | `TestHostProcedureScalarCASPanicPreservesEarlierArrayCompensation` |
| Mixed Array/Scalar compensation failure | 后续 Scalar CAS 结果未知、前一 Scalar 补偿失败时，仍继续补偿更早的 Array，并按逆序聚合错误 | `TestHostProcedureMixedArrayScalarRollbackContinuesAfterScalarCompensationFailure` |
| Lease | 稳定排序获取、逆序释放、别名只获取一次、panic/error 后继续清理 | `host_argument_lease_test.go` |
| Array metadata panic + Lease | 元数据回调 panic 转换为结构化错误，并在 VBA 执行前释放已获取 Lease | `TestExternalSessionReleasesArrayLeaseWhenMetadataCallbackPanics` |
| Capability composition | 同一逻辑 location 的不同 wrapper 可分别提供 Lease 与 Versioned 能力，但必须共享非空 transaction identity | `TestHostProcedureNegotiatesLeaseAndVersionedProviderAcrossDifferentAliases` |
| Concurrent access | 多个独立 EvaluationContext 访问同一 Host location 时，Lease 必须保护整个 read/execute/write-back 区间 | `TestHostProcedureLeasePreventsLostUpdatesAcrossIndependentContexts`、`TestHostProcedureLeaseProtectsLocationWhenOnlyAliasProvidesLease` |
| Host transaction snapshot isolation | repeated Read after a competing Host write returns the Begin snapshot; stale Commit reports the typed conflict and preserves the competing value/version | `TestHostTransactionSnapshotRemainsStableAcrossExternalWrite` |
| Host transaction read-set validation | disjoint writes must not both commit when each transaction read a location changed by the other; validate the full declared dependency set to prevent write skew | `TestHostTransactionReadSetValidationPreventsWriteSkew` |
| Host transaction multi-location snapshot | `Begin` must expose one consistent snapshot across the complete declared location set; later reads cannot mix values from a subsequent Host publication | `TestHostTransactionSnapshotPreventsReadSkewAcrossLocations` |
| Host transaction mixed scalar/array conflict atomicity | A version conflict at either the scalar or array location prevents publication of every staged write; array value and declaration metadata remain paired | `TestHostProcedureMixedScalarArrayConflictPublishesNeitherStagedWrite` |
| Host transaction concurrent overlapping commits | Concurrent transactions over the same version snapshot must yield one successful commit and one typed conflict; the location version advances once | `TestHostTransactionConcurrentOverlappingCommitsHaveSingleWinner` |
| Failure aggregation | primary write、rollback、lease release 的 error/panic 全部可通过 errors.Is/As 追踪；释放不得短路 | `TestHostProcedureReportsInconsistentStorageWhenRollbackAndLeaseReleaseFail`、`TestAcquireHostArgumentLeasesAggregatesMultipleReleaseFailures` |

### Adapter 实现验收原则

1. **Location identity**：同一底层位置的 wrapper 必须返回相同且稳定的非空 identity；不同位置不得碰撞。
2. **Alias interchangeability**：同 identity wrapper 的 Read/Write 必须指向同一逻辑位置；解释器只选择一个 staging/write-back wrapper。
3. **Lease coverage**：Lease 可以由别名集合中的任意一个 wrapper 提供，但必须保护该 identity 对应的同一底层存储；Lease 必须覆盖读取、VBA 执行和写回/补偿。
4. **Version domain**：Lease 与 Versioned provider 分属不同 wrapper 时，双方必须返回相同非空 transaction identity；CAS token 不得跨 location 使用。
5. **Failure atomicity**：Versioned CAS 返回错误时，本次 CAS 不得修改值或元数据；普通 Write 则必须明确其补偿语义。
6. **Cleanup completeness**：释放按 LIFO 执行；某个 release 返回错误或 panic，不得阻止剩余 release；错误链必须保留所有 cleanup failures。
7. **Concurrency**：不同 Session/EvaluationContext 的串行化不能替代 Host 自身的同步。Host location 共享时必须由 Adapter 提供跨调用的互斥/版本控制。

当前测试覆盖的是解释器内部协议与模拟 Adapter 的行为。要让第三方包直接复用同一套 Go 测试函数，还需要将 ByRef reference/lease/versioned 接口提升为稳定的公开 API；不能要求外部适配器导入 Go 的 `internal/runtime` 包。



## 公开 Host Scalar ByRef 接口

根包现提供 `HostArgumentReference` 与 `Session.InvokePublicProcedureWithHostArguments`，允许外部应用把自己的标量存储位置直接绑定到 VBA `ByRef` 参数，不必导入任何 `internal/*` 包。

最小实现：

```go
type Cell struct { Value int64 }

func (c *Cell) Read() (govba.Value, error) {
    return govba.Long(int32(c.Value)), nil
}
func (c *Cell) Write(value govba.Value) error {
    n, err := value.Int64()
    if err != nil { return err }
    c.Value = n
    return nil
}

cell := &Cell{Value: 40}
_, updated, err := session.InvokePublicProcedureWithHostArguments(
    "Math", "Add",
    []govba.HostProcedureArgument{
        {Value: govba.Long(40), Reference: cell},
        {Value: govba.Long(2)},
    },
)
```

可选能力通过独立接口声明：

- `HostArgumentReferenceIdentity`：声明同一 Host location 的稳定别名身份。
- `HostArgumentLease`：在整个 ByRef 调用、执行、写回及补偿期间提供协作式互斥。
- `HostArgumentTransactionIdentity`：将 Lease 与版本化引用绑定到同一个非空事务域。
- `VersionedHostArgumentReference`：为标量位置提供版本快照与 failure-atomic compare-and-write。

`InvokePublicProcedureWithHostArguments` 返回更新后的参数副本；`Reference` 仍指向调用方原始 Host 引用。普通 ByVal 参数无需设置 `Reference`；传入的 `Value` 为 `Missing()` 时按缺省参数语义处理。

公开入口同时支持 Scalar 与 Array ByRef。数组使用独立的 metadata 与可选版本化 CAS 契约；scalar 使用 `VersionedHostArgumentReference`。两者都可参与同一调用的分阶段写回与尽力补偿，但这不等于宿主提供了跨所有位置的原子事务。`Session` 仍须由调用方串行使用；多个 Session 共享 Host 存储时，Lease/version 协议必须由 Adapter 自己实现并保持跨 wrapper 一致。


## 公开 Host Array ByRef 元数据接口

根包新增 `HostArrayArgumentReference` 与 `HostArrayArgumentMetadata`。`ArrayMetadata` 返回当前声明和分配状态：`ElementDefault` 表示元素 Variant 子类型/声明载体，`Bounds` 使用闭区间，空 bounds 表示尚未分配的动态数组；`Fixed`、Enum/UDT `ElementTypeIdentity` 及对象元素类型身份用于声明校验。`Clone` 会复制 bounds 与 Value payload，桥接器还会验证元数据结构。 `ArrayMetadata` 回调若 panic，公开适配层会转换为 `HostArgumentCapabilityPanicError`（capability 为 `array metadata`），保留原始 panic payload，避免预检阶段 panic 逃逸。 数组元数据预检发生在 Lease 获取之后；因此回调错误或 panic 必须沿调用错误路径返回，并由 invocation defer 释放 Lease。公开回归测试覆盖了这一顺序，同时确认此时尚未读取或写回数组值。

当前已公开 `HostArrayArgumentReferenceIdentity`（要求 `ArrayStorageIdentity()` 与 ByRef identity 为同一个非空值）和 `VersionedHostArrayArgumentReference`。后者通过 `ReadArrayWithMetadataAndVersion` 原子读取值、元数据与版本 token，并通过 `CompareAndWriteArray` 原子替换；token 必须非空，任何非 nil 错误都必须保证本次调用未修改值与元数据。数组基础能力、数组身份、数组版本快照/CAS 已在数组专用适配器中组合，且保留内部解释器所需的接口方法集。

数组基础元数据、`ArrayStorageIdentity`、版本化 CAS、Lease 和事务身份现已可组合。版本化数组必须同时实现 `HostArrayArgumentReferenceIdentity`；若同一逻辑存储的 Lease 与 Versioned Array 能力由不同别名 Wrapper 提供，两者必须实现 `HostArgumentTransactionIdentity` 并返回相同的非空事务身份。事务身份标识具体锁/版本域，不可仅凭 ByRef identity 推断。单独实现 scalar `HostArgumentReferenceIdentity` 不足以声明数组 metadata 可跨 wrapper 共享。并发修改数组时，Adapter 仍须保证 `ArrayMetadata` 与 `Read` 返回同一逻辑版本；实现版本化接口时则必须保证值与元数据原子快照及 CAS。公开包同时导出 `ErrHostArrayVersionConflict` 和 `ErrHostArrayVersionTokenInvalid`，可用于 `errors.Is` 判断。

最小实现形态：

```go
type HostArray struct { Value govba.Value }
func (a *HostArray) Read() (govba.Value, error) { return a.Value.Clone(), nil }
func (a *HostArray) Write(v govba.Value) error { a.Value = v.Clone(); return nil }
func (a *HostArray) ArrayMetadata() (govba.HostArrayArgumentMetadata, error) {
    bounds, err := a.Value.ArrayBounds()
    if err != nil { return govba.HostArrayArgumentMetadata{}, err }
    return govba.HostArrayArgumentMetadata{
        ElementDefault: govba.Long(0), Bounds: bounds,
    }, nil
}
```







### 获取失败与部分资源清理

`TestPublicSessionCleansUpEarlierLeasesWhenLaterAcquisitionFails` 覆盖多个 ByRef location 的获取中途失败：第二个 provider 在部分获取后同时返回 acquisition error 与 cleanup closure，解释器先执行该 closure，再逆序释放此前成功获取的 lease。即使部分 cleanup 返回错误，之前的 lease 仍会继续释放；原始 acquisition error 与所有 cleanup error 均可通过 `errors.Is` / `errors.As` 检查。获取失败后不会读取 Host 参数，也不会进入 VBA 执行。

## Lease 生命周期错误的公开类型

根包同时公开以下结构化错误别名，外部 Adapter 无需导入 `internal/interpreter` 即可通过 `errors.As` 检查：

- `HostArgumentLeaseAcquireError`：获取 lease 失败，并保留此前已获取 lease 的清理错误。
- `HostArgumentLeaseAcquirePanicError`：Adapter 在获取 lease 时 panic，并保留清理错误。
- `HostArgumentLeaseReleaseError`：释放 lease 失败；`WritesCommitted` 表示释放发生前所有 Host 写回是否已经完成。若为 true，调用返回错误不代表 Host 写入已撤销。
- `HostArgumentInvocationPanicError`：调用期间 panic 且 lease 清理也失败时，保留原始 panic payload 与清理错误。
- `HostArgumentAdapterPanicError`：写回/补偿期间 Adapter panic 被转换成可检查错误。
- `HostArgumentCapabilityPanicError`：`ArgumentReferenceIdentity` 或 `HostArgumentTransactionIdentity` 回调 panic 时，解释器将其转换为结构化错误；原始 panic payload 保存在 `Value`，若 payload 是 error，可通过 `errors.Is` / `errors.As` 检索。identity 回调在获取 Lease 前执行；transaction identity 回调在 Lease 已获取后执行，发生错误时仍会走正常 Lease 释放流程。

回归测试 `TestPublicSessionExposesHostLeaseReleaseError` 验证成功写回后 lease release 失败时，公开 API 返回可由 `errors.As` 识别的错误，`WritesCommitted` 为 true，且 Host 值保持已提交状态。调用方应区分“写回失败”和“写回成功但资源释放失败”，避免对后者盲目重试造成重复副作用。

## 写回失败与补偿错误

公开包提供 `HostArgumentWriteError` 和 `HostArgumentRollbackError`（均为解释器错误类型的公开别名）。`HostArgumentWriteError.InputIndex` 是首先写回失败的参数位置，`Cause` 是主写回错误，`RollbackErrors` 列出每个恢复失败的位置及其原因。可通过 `errors.As` 获取结构化错误，并通过 `errors.Is` 检查主错误或补偿错误。

`StorageMayBeInconsistent()` 在至少一个补偿操作失败时返回 `true`。这意味着宿主存储可能保留部分已提交状态；调用方应将其视为需要人工/业务层恢复的状态，而不能简单重试整次 VBA 调用。即使该方法返回 `false`，也只表示所有已尝试的恢复操作均返回成功，不保证中间写入对外不可见，也不构成跨位置强原子事务。

## 多位置原子事务的后续设计

当前公开协议仍采用逐 location 写回、单位置 Lease/Versioned CAS 与逆序 best-effort compensation；这些能力不提供多个 location 的原子可见性。真正的多位置事务需要 Host 在单一事务边界内提供一致读取视图和全体 staged writes 的原子 Commit。

设计讨论稿见 [HOST_TRANSACTION_DESIGN.md](HOST_TRANSACTION_DESIGN.md)。该文档中的接口仅为候选方案，尚未实现，也不是当前公开 API。解释器不会把多次 CAS 或 compensation 包装成原子事务。


### 嵌套过程中的外部调用失败

外部 Dispatch 返回的 HostError 不应在 Adapter 或成员访问层被转换成“已处理”状态。它必须作为当前 VBA 语句的执行错误进入过程级错误状态机：当前过程存在可用 handler 时由当前过程处理；当前 handler 已处于活动状态时，不得重入该 handler，应继续向外层过程查找可用 handler。外层 handler 捕获时，原始 HostError 的 Number、Description、Source 及帮助信息应保持不变。

回归测试 `TestNestedExternalDispatchErrorSkipsActiveMiddleHandler` 覆盖了这一边界：中间过程先进入自己的错误处理程序，再从该处理程序调用另一个过程；叶过程执行外部 Dispatch 并收到 HostError。错误越过活动中的中间 handler，由外层过程的非活动 handler 捕获。该行为与宿主调用来源无关，Adapter 不应自行实现或覆盖 VBA 的过程级 handler 搜索逻辑。


## Typed interface Property Get from Host adapters

The public `HostObject` contract exposes `ReadMemberWithNamedArguments` for Property Get calls that need named arguments or ByRef references. Concrete class objects and typed `Implements` views share this API.

For a typed interface view, member lookup and parameter-name validation use the static interface contract. Named parameters are translated to the corresponding private implementation parameter names only for dispatch. The returned argument slice retains the caller-visible interface parameter names and original reference objects; updated values are copied back in their original argument order. Unknown names and contract/implementation parameter mismatches are rejected before the implementation is invoked.

This keeps host invocation behavior consistent with VBA's static interface dispatch: two interfaces implemented by the same concrete class may expose the same member name with different parameter names without leaking the concrete implementation's private naming into the adapter contract.


## Host interface named-argument dispatch

The interpreter uses one shared remapping path for Host adapter calls through typed interface views. Property Get, method/function invocation, and Property Let/Set all validate named arguments against the public interface declaration before translating names to the private implementation declaration. Positional arguments remain positional, argument values and reference handles are cloned/preserved, and caller-owned slices are not rewritten.

Unknown interface parameter names and incompatible implementation parameter positions are rejected before dispatch.
## Lease-backed mutation recovery: token + epoch is mandatory

The root package's lease-backed mutation recovery API requires the strict
`HostArgumentTransactionLeaseFencedMutationAdapter` capability:

```go
ApplyMutationWithLease(
    ctx context.Context,
    request govba.HostArgumentTransactionOperationRequest,
    mutation govba.HostArgumentTransactionMutation,
    ownershipToken string,
    fencingEpoch uint64,
) error
```

The adapter must validate the ownership token as the currently accepted owner,
reject a fencing epoch lower than the durable Host-side high-water mark, and
perform that check together with compare-and-apply in one Host transaction.
The token and epoch must be bound to the same operation identity
(domain, OperationID, fingerprint). An epoch-only preflight check, a separate
token lookup followed by a write, or GoVBA's local lease validation is not
sufficient: a successor may acquire ownership between those steps.

A Host implementation should persist the accepted epoch (and the owner token
or an equivalent unforgeable owner generation) in the same transactional
domain as the mutation target. It must reject a different token at the same
epoch, reject every lower epoch, and make retries under the same current owner
idempotent by the stable mutation idempotency key. The older
`HostArgumentTransactionFencedMutationAdapter` remains usable for integrations
that manage fencing outside the lease-backed batch coordinator; it does not
satisfy this stricter lease-backed contract.

GoVBA passes the acquired token and epoch through its lease-bound adapter
directly to `ApplyMutationWithLease`. The Host adapter remains responsible for
the atomic enforcement and for documenting whether its storage system can
provide that guarantee across process restarts and concurrent clients.


## Lease-fenced staged commit publication

For crash recovery after `CommitDecided`, use
`RecoverStagedHostArgumentTransactionCommitWithLease` rather than the
legacy publisher-only recovery function when multiple processes can recover
the same Host domain. Its publisher receives the staged payload, ownership
token, and fencing epoch:

```go
func(
    context.Context,
    govba.HostArgumentTransactionOperationRequest,
    govba.HostArgumentTransactionPayload,
    string, // ownership token
    uint64, // fencing epoch
) (string, error)
```

The Host must atomically validate the current owner token and epoch while
publishing the staged payload, and return a stable result token for the same
OperationID. The coordinator holds the recovery lease until the operation
registry has durably transitioned to Committed or Unknown. Registry transitions
are also made through the epoch-fenced registry capability, so a stale worker
cannot publish a terminal state using an older epoch.

The older `RecoverStagedHostArgumentTransactionCommit` remains available for
single-process or externally coordinated integrations. It does not itself
provide cross-process lease fencing; callers must not treat it as equivalent
to the strict API.


## Recovering an ambiguous Host publication

For crash windows where Host publication may have committed but the process
lost the acknowledgement before persisting `Committed`, implement the durable
publication lookup used by
`RecoverStagedHostArgumentTransactionCommitWithLeaseAndLookup`.

The lookup is keyed by the full stable operation identity
(`DomainIdentity`, `OperationID`, and request fingerprint) and returns
`(resultToken, found, error)`. It must consult the Host's authoritative,
durable publication record—not an in-memory cache or a transport receipt.
When `found` is true, the result token must be non-empty and stable for that
operation. When `found` is false, the result token must be empty.

The coordinator invokes lookup only after acquiring the current recovery lease
and durably advancing the registry fencing epoch. If the Host proves the
operation was already published, GoVBA records that durable result without
calling the publisher again. If no result exists, it invokes the publisher
with the current token and epoch. The publisher must still be idempotent by
OperationID because a crash can occur after lookup returns not-found and
before or during publication.

The lookup is read-only and may safely report a result created by an earlier
owner. The subsequent state transition remains protected by the current
registry fencing epoch. Host publication itself must continue to enforce
token + epoch atomically.


### Typed publication receipt and payload binding

For stronger recovery guarantees, implement
`HostArgumentTransactionStagedPublicationReceiptLookupFunc` and use
`RecoverStagedHostArgumentTransactionCommitWithLeaseAndReceipt`. A durable
receipt contains schema version, domain identity, OperationID, request
fingerprint, payload SHA-256, committed state, and the stable result token.

Persist the receipt atomically in the same Host transaction as the business
mutations. Compute it with
`NewHostArgumentTransactionStagedPublicationReceipt`; recovery validates
the full operation identity and recomputes the digest from the exact staged
payload before accepting the result. A mismatched receipt is rejected and
must never trigger a fallback publish. A not-found lookup must return a zero
receipt and `found=false`.


### Atomic publish-or-load (preferred)

New adapters should implement
`HostArgumentTransactionStagedPayloadAtomicPublisher` and use
`RecoverStagedHostArgumentTransactionCommitWithAtomicPublisher`. Its
`PublishOrLoadStagedPayload` method replaces the unsafe two-call pattern of
lookup followed by publish.

The Host must serialize the receipt lookup and create-if-absent decision in
the same durable transaction as the business effects:

- If a committed receipt already exists for the operation identity, return it
  without applying the payload again. This read path may return the receipt
  even when the caller's lease token is no longer the original owner.
- If no receipt exists, atomically validate the current ownership token and
  fencing epoch, apply the payload, and create the receipt.
- The receipt must bind the exact payload digest and stable result token.
- Competing workers must observe one receipt and at most one application.
  A stale owner must never create a new receipt or apply effects.

A separate lookup followed by a publisher is not sufficient to guarantee
at-most-once application: two workers can both observe not-found. The atomic
Host method is the required boundary for that guarantee. Its implementation
must use the Host's real transaction/uniqueness primitive, not a process-local
mutex when multiple Host processes can write the same domain.


The idempotency uniqueness key must be stable across retries and should be
scoped by `DomainIdentity + OperationID`. Do not include the fingerprint or
payload digest in the uniqueness key: doing so would permit a conflicting
payload to create a second receipt for the same operation. When the key
already exists, compare the stored receipt's domain, OperationID, fingerprint,
and payload digest with the incoming request. Return the existing receipt only
when every field matches; otherwise return a conflict (the GoVBA recovery
wrapper rejects a mismatched receipt with
`ErrHostArgumentTransactionFingerprintMismatch`). A conflict must never
overwrite the original receipt or apply any additional business effects.
