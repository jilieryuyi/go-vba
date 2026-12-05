# 2026-12-05 开发增量：Type Library Provider 边界校验

## 问题

Type Library resolver 通过可插拔的 `Provider` 加载外部库。原实现直接使用 Provider 的成功返回值：如果适配器错误地返回 `nil, nil`，解析器会在访问 `FindType` 时触发 panic；如果返回了与请求 identity 不一致的库，也可能把不相关的类型元数据带入后续绑定。

## 实现

- 新增统一的 `loadResolvedTypeLibrary` 边界函数。
- 对 Provider 返回值执行非 nil 检查。
- 对加载结果执行完整 Type Library identity 比对，拒绝身份替换。
- Provider 返回后再次检查 context，避免忽略取消信号的 Provider 让已取消操作继续进入解析。
- 外部 Alias 目标解析和显式限定类型解析统一走该边界。

## 回归测试

新增 `internal/typelib/resolver_provider_regression_test.go`，覆盖：
- 显式限定成员类型遇到 Provider 返回 nil snapshot。
- 外部 Alias 目标遇到 Provider 返回 nil snapshot。
- 两条解析路径遇到 Provider identity substitution。
- 正常 Provider snapshot 在两条解析路径下仍可成功解析。

## 验收状态

本轮提交：
- `0003e45` — Provider snapshot 边界校验
- `f15bad1` — 无效 Provider snapshot 回归测试
- `312fbf8` — resolver helper 注释格式整理
- `81d758f` — Provider 回归测试 gofmt 格式整理

GitHub Actions Run `47532125274` 对应最新格式整理提交，但两个 Job 均以 `runner_id=0`、`steps=0` 结束；Runner 未执行 checkout、编译或测试。当前没有测试通过证据，也没有源码失败日志。必须在 Go 1.23 环境执行 `gofmt`、定向测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...` 后才能验收。
