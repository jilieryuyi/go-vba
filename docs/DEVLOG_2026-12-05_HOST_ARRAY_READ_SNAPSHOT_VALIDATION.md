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
