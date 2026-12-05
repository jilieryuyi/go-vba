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

## 当前边界

当前公开 Session 支持注册 Class Module 与标准模块源码、创建类实例、注册宿主对象工厂、调用公开过程、传递 ByRef 变量引用，以及跨 Session 项目引用。它还不是完整的 VBA Project 文件加载器：工程文件导入、模块自动发现、Type Library 引用解析、项目初始化/终止顺序和完整生命周期管理仍待实现。公开 Value 已覆盖常用标量、Decimal、Date、Array 和基础 UDT 字段；更完整的类型元数据、带声明身份的 UDT/枚举构造及高级数组分配策略仍待完善。公开事件订阅和 WithEvents 桥接也尚未完成。

一个 Session 及其对象必须由宿主串行访问；当前不承诺并发安全。GoVBA 不实现 Excel、Word 或 PowerPoint 对象模型，宿主应通过该调用边界连接自己的 Office 内核。

## ByRef Lease 的异常与清理契约

实现 `runtime.ArgumentReferenceLease` 的 Host Adapter 必须遵守以下约定：

- 传入 ByRef 的 `ArgumentReference` 不得是 Go typed-nil；解释器会在调用任何 identity、Lease、数组元数据或读写回调前拒绝此类引用，避免接口非 nil 但底层指针为 nil 时触发 panic。
- `HostArgumentTransactionIdentity()` 是 Host 回调；解释器在每次 Lease/versioned provider 配对校验中，对两侧 provider 各采样一次，并只比较这两个快照。Adapter 必须在一次调用期间保持事务身份稳定，不得依赖解释器重复调用该方法刷新事务身份。
- `ArgumentReferenceIdentity()` 必须在一次 Host procedure 调用期间保持稳定。解释器会在任何 Host Lease、元数据或值读取回调之前，对每个 ByRef 参数采样一次，并将该快照用于 Lease 分组、别名判定、数组元数据缓存及版本化引用选择；Adapter 不得依赖同一次调用中重复调用该方法来刷新身份。
- `AcquireArgumentLease` 成功时必须返回非 nil release 函数；release 函数应当可安全地由调用方执行一次。 实现可选 Lease 接口的引用也不得是 Go typed-nil；解释器会在获取任何 Lease 前将其作为协议错误拒绝。 如果返回 `nil, nil`，解释器会将其视为协议错误，并清理此前已经获取的 Lease。
- 如果获取过程失败但已经部分占有资源，应同时返回错误和 cleanup 函数。解释器会先执行该部分 cleanup，再按 LIFO 顺序释放此前成功获取的 Lease。
- 如果获取或释放回调 panic，解释器会尽可能清理此前已获取的 Lease。Adapter 应优先返回 error，而不是使用 panic 表示可预期的失败。
- release 返回错误或 panic 表示资源清理状态可能不完整；调用方应检查结构化错误，而不能假定 Host 状态已完全恢复。
- acquisition panic 被包装为 `HostArgumentLeaseAcquirePanicError`；invocation 期间 panic 且 Lease 清理也失败时，被包装为 `HostArgumentInvocationPanicError`。当原始 panic payload 是 `error` 时，`errors.Is` / `errors.As` 可同时遍历原始 panic cause 与 cleanup cause；原始 payload 始终可从错误的 `Value` 字段读取。
- 正常调用完成后发生的 Lease release failure 会作为 `HostArgumentLeaseReleaseError` 返回。`WritesCommitted == true` 仅表示本次调用的全部 staged Host writes 均已成功完成；它不是“至少写过一个 location”的标志，也不表示多个 location 具备底层全局原子性。
- 如果写回中途失败，即使前面已有 location 成功写入，`WritesCommitted` 仍为 `false`；部分提交和补偿是否失败，应检查 `HostArgumentWriteError`、`RollbackErrors` 与 `StorageMayBeInconsistent()`。因此，`WritesCommitted == false` 不能单独推出 Host storage 未发生变化或已恢复原状。

Lease 只保证遵守同一逻辑 Host location 的协作式互斥；它不自动构成多个 Host location 之间的全局原子事务。Adapter 必须确保同一 location 的别名共享一致的 Lease 互斥域，并避免在持有 Lease 时从其他路径绕过该互斥协议修改底层存储。

## Versioned ByRef 写回的失败原子性

- `VersionedArrayArgumentReference.CompareAndWriteArray` 必须把版本比较、数组值替换和声明元数据替换作为一个原子操作执行。
- **只要返回非 nil error（包括版本冲突），适配器就必须保证本次调用没有修改数组值与元数据。** 这不排除其他并发写入者在调用期间独立修改存储；适配器不能把并发写入伪装成自身修改，也不能在补偿时覆盖该并发结果。 解释器在当前版本化位置的 CAS 返回错误后不会使用旧 token 再做补偿；因为如果适配器先修改存储再返回错误，旧 token 可能已失效，盲目回滚既不可靠也可能覆盖并发更新。
- 成功返回必须提供非空的新版本 token。若适配器在修改后无法提供 token，解释器会报告写回结果不确定，并将 Host 存储标记为可能不一致。
- 无法满足“错误即未修改”保证的宿主引用，不应实现该可选版本化接口；应使用普通引用协议，并自行明确其 `Write` 的部分写入与补偿语义。
