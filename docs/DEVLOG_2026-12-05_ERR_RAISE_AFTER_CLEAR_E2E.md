# 2026-12-05 开发增量：Err.Raise / Err.Clear 完整解释执行回归

## 本轮补充

在 `internal/interpreter/err_object_test.go` 新增 `TestErrRaiseAfterClearOptionalMetadataEndToEnd`，从 VBA 源码入口验证完整生命周期：

1. 开启 `On Error Resume Next`。
2. 首次 `Err.Raise` 写入自定义 Description、Source、HelpFile 和 HelpContext。
3. 执行 `Err.Clear`。
4. 仅传错误号再次执行 `Err.Raise 6`，省略全部可选参数。
5. 读取公开 Err 属性，并通过无参数 `Error()` 读取最近一次引发错误的描述。

预期结果：公开属性只包含第二次错误的标准信息；清除前的 Source、HelpFile 和 HelpContext 不得复活；`Error()` 返回第二次错误的描述 `Overflow`。

## 提交

- `3eb1fc81eab26f28f371483edb1758e6ef7dcf46` — end-to-end regression test。
- 前序直接对象级回归：`a662603d225c1a57b3a5e69f8486c6d857590102`。

## 验收边界

当前容器有 Go 1.23.2，但无法解析 github.com，不能 clone 仓库。GitHub Actions 最近的 Go 1.23 Job 持续出现 `runner_id=0`、空 steps，日志下载返回 BlobNotFound。故本轮没有可用的 gofmt、定向测试、全量测试、race 或 vet 结果。提交表示测试代码已入库，不表示已编译或通过。
