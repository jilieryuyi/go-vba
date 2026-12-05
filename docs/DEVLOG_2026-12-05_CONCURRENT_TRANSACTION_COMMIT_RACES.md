# 2026-12-05 — Concurrent Host transaction commit races

## 本轮实现

新增 `internal/interpreter/host_argument_transaction_concurrency_test.go`，将前一轮顺序执行的重叠/不相交事务用例扩展为并发提交：

- 不相交位置：两个事务从各自快照开始并同时提交，两个提交都必须成功，最终两个位置都更新。
- 重叠位置：两个事务基于同一位置的相同版本同时提交，必须恰好一个成功；失败事务不得覆盖胜者的值，位置版本只增加一次。

测试使用屏障同时释放两个提交 goroutine，避免依赖固定调度顺序；断言只依赖事务冲突契约，不依赖哪个 goroutine 获胜。

## 范围说明

这些用例验证的是 `memoryHostTransactionStore` 这一测试模型的锁与版本冲突行为，不代表任意外部 Host Adapter 已满足并发安全要求。生产 Adapter 仍须自行保证：
- 快照读取和版本采样一致；
- 对提交涉及的位置进行原子冲突检测；
- 多位置发布具有单一可见提交边界；
- 不相交位置的并发提交不会因全局版本而产生不必要冲突。

## 验证状态

本轮通过 GitHub Contents API 写入并回读新测试文件。当前执行环境未提供可用的仓库本地工作树/Go 工具链，因此未运行 gofmt、定向测试、`go test ./...`、`go test -race ./...` 或 `go vet ./...`。不得将本轮描述为测试通过。

## 下一步

将相同并发契约落实到可复用的 Host Adapter conformance suite，而不只停留在内存测试模型；随后补齐多位置冲突、读集合与写集合分离、提交取消与关闭错误等边界。
