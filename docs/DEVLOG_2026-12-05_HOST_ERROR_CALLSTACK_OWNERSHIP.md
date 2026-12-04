# 2026-12-05 开发增量：HostError 合并时隔离嵌套调用栈

## 问题

`runtime.MapError` 在 HostError 包装 RuntimeError 时，会复制 RuntimeError 以合并 Host 元数据，但原先浅拷贝了 `CallStack` 切片。调用方修改映射结果中的调用栈帧，可能反向修改 HostError 内部嵌套的原始 RuntimeError，破坏错误对象的所有权边界。

## 实现

- 在 HostError + nested RuntimeError 合并分支深拷贝 CallStack。
- 新增 `TestMapErrorHostWrapperCopiesNestedCallStack`，验证修改映射结果不会污染嵌套 RuntimeError。

## 提交

- 实现：`cb66d9296b13f13bf3d488b68dda7ee589acccd5`
- 回归测试初版：`b32edd6034914019e3dcf3ce1f46f2e65d57fa86`
- 测试字段兼容性修正：`1897e56cdf86b8f268f66ab3c1e32367e38564a4`

## 验收

未运行本地 Go 测试。GitHub Actions 仍需确认 Runner 是否实际分配；代码提交不代表测试已通过。
