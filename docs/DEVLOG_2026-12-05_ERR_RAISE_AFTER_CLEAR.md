# 2026-12-05 开发增量：Err.Clear 后再次 Err.Raise 的元数据隔离

## 背景

VBA 的 `Err.Clear` 清空当前公开的 Err 属性，但 GoVBA 同时保留最近一次引发错误的信息，供无参数 `Error()` 查询。两类状态不能混用：保留历史记录不意味着后续 `Err.Raise` 可以重新使用清除前的 Description、Source 或帮助信息。

## 本轮测试

在 `internal/interpreter/err_object_test.go` 新增 `TestErrRaiseAfterClearDoesNotReusePreviousRaisedDescription`，覆盖：

- 先引发带有自定义 Description、Source、HelpFile 和 HelpContext 的错误。
- 执行 `Err.Clear` 后，再以单一错误号调用 `Err.Raise`，省略全部可选参数。
- 已知错误号必须采用错误目录中的标准描述；自定义错误号必须采用 VBA 的通用错误描述。
- 被省略的 Source、HelpFile、HelpContext 不得恢复清除前的值。
- `Error()` 必须反映第二次引发的错误，而不是第一次错误的历史描述。

该用例将“当前 Err 元数据”和“最近一次引发错误记录”作为两个独立状态进行验证。

## 验收状态

- 测试已提交：`a662603d225c1a57b3a5e69f8486c6d857590102`。
- 本轮未在本地运行 Go 工具链；尚未取得该提交对应的可诊断 Actions 结果。
- 因此当前只能确认测试代码已写入仓库，不能将其记为编译或测试通过。

## 后续

继续围绕错误状态生命周期补齐跨过程传播、处理器重入、`Resume` / `Resume Next` 后状态恢复，以及 Host Adapter 错误映射的组合回归；待 Go 1.23 CI 日志可用后统一执行定向测试、全量测试、race 和 vet。
