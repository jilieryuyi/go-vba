# 2026-12-05 开发增量：Type Library CachingProvider

## 目标

为重复的跨 Type Library 类型解析提供可选缓存层，避免每次解析都访问底层 Provider，同时不改变既有 Provider 接口和调用方式。

## 实现

新增 `internal/typelib/cache.go`：

- `NewCachingProvider(source)`：包装任意现有 Provider。
- `LoadTypeLibrary`：成功且通过结构校验的快照才进入缓存。
- 缓存读取和发布使用读写锁保护。
- 每次向调用方返回独立 Clone，防止调用方修改污染缓存。
- Provider 错误、nil 快照、身份不匹配和结构无效快照均不缓存。
- `Invalidate(identity)`：失效单个类型库。
- `Clear()`：清空全部缓存。
- 使用全局 epoch 与 identity 版本号，防止失效操作之前启动的加载在失效之后重新发布陈旧缓存。
- 并发 miss 允许重复调用底层 Provider；该实现优先保证简单、可取消和无后台 goroutine，不承诺 singleflight。

## 回归测试

新增 `internal/typelib/cache_test.go`，覆盖：
- 缓存命中和底层调用次数。
- 返回快照的隔离性。
- 错误与无效快照不缓存。
- 单项失效和全量清空。
- In-flight 加载与失效竞态。
- 并发读取和调用方修改隔离。
- nil source、nil context 和取消 context。

## 使用方式

现有 Provider 可直接包装：

```go
provider := typelib.NewCachingProvider(existingProvider)
library, err := provider.LoadTypeLibrary(ctx, identity)
```

底层注册表或 Type Library 内容发生变化时，调用 `provider.Invalidate(identity)`；需要整体刷新时调用 `provider.Clear()`。

## 验收状态

本轮代码提交：
- `574b289` — 新增缓存 Provider。
- `c145f77` — 增加缓存隔离、失效和并发回归测试。
- `bf205f5` — 修正失效测试的底层调用次数断言。

GitHub Actions Run `47532376554` 对应最新测试修正提交，但两个 Job 均以 `runner_id=0`、`steps=0` 结束；Runner 未执行 checkout、gofmt、编译或测试。这属于执行环境阻塞，不是源码测试失败。没有真实 Go 1.23 执行日志前，不将本轮测试记为通过。后续验收应执行 `gofmt`、`go test ./internal/typelib`、`go test ./...`、`go test -race ./...` 和 `go vet ./...`。
