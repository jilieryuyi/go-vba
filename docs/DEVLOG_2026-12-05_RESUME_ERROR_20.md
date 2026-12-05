# 2026-12-05 开发增量：Resume without error 映射为 VBA Error 20

## 实现

- 新增 runtime sentinel `runtime.ErrResumeWithoutError`。
- 将 VBA Error 20 加入统一错误目录，名称 `ResumeWithoutError`，描述 `Resume without error`；runtime.MapError 保留 sentinel cause 并映射 Number 20。
- Interpreter 执行 `Resume`、`Resume Next` 或 `Resume label` 时，如果当前过程没有 active error handler，不再返回通用 `ErrUnsupportedStatement`，而是返回 runtime error 20。错误继续走正常 MapExecutionError/Err recorder/On Error policy 流程。
- 新增 Interpreter 测试验证错误号与描述，以及 `On Error Resume Next` 能处理该运行时错误；新增 Runtime 映射测试。

## 规范依据

- Microsoft Learn — Resume statement：Resume 只能在 active error handler 中执行；否则为 Resume without error (Error 20)：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/resume-statement
- Microsoft Learn — Resume without error (Error 20)：https://learn.microsoft.com/en-us/office/vba/language/reference/user-interface-help/resume-without-error-error-20

## 提交

- Runtime mapping: `6025a70a3113450bbeb954585b574b543ddad991`
- Interpreter behavior: `5b610a36ac58a82e69e52553466b043bfcb73c9a`
- Interpreter tests: `104b6e4bee1ca131d969e47e41542e2e9ba5c0a1`, `3d5976a9973ab8dbb9d5fe07ac4f60c9b348f442` (all three forms: `Resume`, `Resume Next`, and `Resume label)
- Runtime tests: `54e2b98b44c3800e4b1fb36167cad0bbc83ecca8`
- Error mapping docs: b974b92b35e2022890f672c375dbd8392632dedc
- Go 1.23 CI and local gofmt/go test/race/vet have not yet been verified in this environment.

---
