# 2026-12-05 开发增量：外部属性访问器错误处理

## 本轮目标

在外部方法 Dispatch 错误已覆盖的基础上，补齐 Type Library 属性访问器的错误路径，确保读取、值赋值和对象引用赋值都遵守 VBA 的过程级错误处理规则。

## 测试变更

在 `internal/interpreter/external_registry_test.go` 新增 `TestExternalPropertyGetAndPutErrorsFlowThroughResumeNext`，构造同一外部属性 `Caption` 的三个访问器：

- `PropertyGet`：执行 `observed = widget.Caption`。
- `PropertyPut`：执行 `widget.Caption = "new caption"`。
- `PropertyPutRef`：执行 `Set widget.Caption = target`。

三个子场景分别验证：

1. Host Adapter 收到正确的 `InvokeKind`、DISPID 和成员名称。
2. 宿主返回 VBA 错误 438 时，`On Error Resume Next` 捕获当前访问语句并继续执行。
3. `Err.Number`、Description、Source、HelpFile 和 HelpContext 保留宿主元数据。

## 文档变更

更新 `docs/HOST_ADAPTER.md`，明确三种属性调用种类不能互相降级，属性访问器失败同样必须返回 HostError 交由当前 VBA 过程处理。

## 提交

- `5eef219` — 外部 Property Get / Put / PutRef 错误处理测试
- `65c18c2` — 属性访问器错误语义文档

## 验收状态

本轮未运行本地 Go 工具链。仍需执行 `gofmt`、定向测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...`。在 CI 无运行记录时，不得宣称测试通过。
