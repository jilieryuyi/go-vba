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
- `Value` 是不透明 Variant 包装，提供常用标量构造器、`Kind` 和标量读取方法。

## 当前边界

当前公开 Session 首先支持注册 Class Module 源码并创建类实例。标准模块加载、完整工程/引用管理、公开事件连接、可注入宿主对象工厂及完整 Variant/数组/UDT 构造器仍在后续工作范围内。

一个 Session 及其对象必须由宿主串行访问；当前不承诺并发安全。GoVBA 不实现 Excel、Word 或 PowerPoint 对象模型，宿主应通过该调用边界连接自己的 Office 内核。
