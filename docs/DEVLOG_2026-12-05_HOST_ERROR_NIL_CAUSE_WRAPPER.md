# 2026-12-05 开发增量：修复无 Cause 的包装 HostError 比较 panic

## 问题

复查 MapError 的 HostError 分支时发现，针对“HostError 没有可映射 Cause、但被外层错误包装”的路径仍使用 `err != host` 判断是否为直接输入。

Go 接口值的动态类型若不可比较（例如底层为 slice 的自定义 error），接口比较会 panic。该问题在 HostError 带 Cause 的路径上此前已被安全类型断言规避，但无 Cause 分支遗漏了同样的修复。

## 修改

- 统一在 HostError 分支入口通过 `err.(*HostError)` 和指针身份识别直接 HostError。
- 无 Cause 分支改用 `!isDirectHost` 判断是否需要保留外层包装链。
- 删除该分支中对任意 error 接口值的直接比较。

## 回归测试

扩展 `internal/runtime/errors_noncomparable_wrapper_test.go`：

- HostError 的 Cause 为 nil。
- HostError 被 fmt.Errorf 与 errors.Join 包装。
- 外层包装使用 slice-backed、不可比较的 error 类型。
- 验证 MapError 不 panic，HostError 元数据保留，errors.Is 仍可检索外层包装及 HostError。

## 提交

- 实现：`30f146b`
- 测试：`b126a64`

## 验收

尚未执行本地 gofmt、定向测试、全量测试、race 或 vet。GitHub push workflow 结果需以最终查询为准。
