# 2026-12-05 开发增量：Intrinsic Automation VARTYPE 映射回归

## 本轮目标

为 Type Library 外部成员参数的 intrinsic Automation VARTYPE 推断补齐表驱动回归，重点防止大小写/空白差异造成映射漂移，以及用户定义类型因名称恰好与 VBA 内建类型相同而被错误推断。

## 变更

- 覆盖 Variant、Integer、Long、LongLong、Byte、Boolean、Single、Double、Currency、Date、String、Object 和 IDispatch 的映射。
- 验证类型名比较不区分大小写，并忽略首尾空白。
- 验证带有 Type Library identity 的限定类型即使名为 `Long`，也不会被名称规则误判为 VT_I4；限定类型必须交由 Type Library resolver 解析。
- 本轮仅增加平台无关的解释器回归测试，不改变生产运行时行为。

## 验收边界

本轮提交的是测试代码。当前没有可用的本地 Go 1.23 执行结果；GitHub Actions 需要检查是否已分配 Runner。未获得真实测试输出前，不将测试标记为通过。

## CI 复核

- Actions Run `47531881502` 对应本轮测试提交，但两个 Job 均在约一秒内结束为 failure。
- `Windows native Automation (Go 1.23)` 与 `Test (Go 1.23)` 的 `runner_id=0`、`runner_name=""`、`steps=0`。
- 没有 Runner 实际执行 checkout、gofmt、编译或测试。因此本轮测试仍属待执行，不得记为通过，也没有证据表明源码测试失败。
- 后续优先解决 GitHub Actions Runner 分配/执行环境问题，再运行定向测试、`go test ./...`、`go test -race ./...` 和 `go vet ./...`。
