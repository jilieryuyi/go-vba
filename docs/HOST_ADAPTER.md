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
