# 2026-12-05 开发增量：修正非 comparable 外层错误导致的 panic

## 背景

上一轮为保留 HostError 外层包装链，在 MapError 中通过 `err != host` 判断传入错误是否就是 HostError 本身。Go 的 error 接口动态值不保证可比较：若某个自定义 error 的底层类型包含 slice、map 等字段，接口比较可能 panic。

这会使上一轮修复在某些合法的自定义 Adapter error 上引入新的崩溃。

## 修改

- 使用安全的指针类型断言判断是否为直接传入的 HostError。
- 仅在直接 HostError 指针相同的情况下采用原有直接错误分支。
- 外层包装错误仍完整保留在 RuntimeError.Cause 中。

## 回归测试

新增 `internal/runtime/errors_noncomparable_wrapper_test.go`，使用底层为 slice 的自定义 error，并通过 `errors.Join` 与 fmt 包装组合 HostError，验证 MapError 不 panic 且错误链可检索。

## 提交

- 修正：`fb69ea4`
- 测试：`c300ee8`

## 验收

当前会话没有本地工作树与 Go 工具链；尚未执行 gofmt、定向测试、全量测试、race 或 vet。GitHub push workflow 查询也未提供可确认的运行结果，因此保持待验收状态。
