# SAFEARRAY 临时 VARIANT 延迟清理回归

日期：2026-12-06

## 背景

BuildNativeAutomationSafeArray 为每个待插入元素创建栈上的 native VARIANT，并把 VariantClear 注册到 AutomationResourceScope。scope 在构建过程中关闭后，后续 Own 会立即尝试清理；如果清理失败，AutomationResourceScope.Own 会把失败的 cleanup obligation 保留在 scope 中，供后续 Close 重试。

旧代码在 Own 返回错误后又直接调用了一次 VariantClear。这会在同一次注册失败路径中重复清理同一个 VARIANT，并可能使后续 scope retry 再次清理已成功释放的资源。

## 本次变更

- BuildNativeAutomationSafeArray 在临时 VARIANT 的 scope.Own 失败时直接返回错误，不再执行第二次 VariantClear。
- 保留 AutomationResourceScope.Own 对失败 late registration 的持有行为；后续 scope.Close() 负责重试。
- 新增 Windows/amd64 回归测试：在第一个元素插入回调中关闭 scope，使第二个元素进入 late-registration 路径；第二个元素持有真实 BSTR，注入其首次 VariantClear 失败，验证构建过程不重复清理，后续 scope retry 恰好再清理一次，成功后不重复释放。

## 提交

- 336c016319f3b8efb6a2811422efd35b4f653cce — 修复重复清理。
- 054d857d977c74aa586e13918ae4dbafb47ecff0 — 增加回归测试。
- a2e80ddd77bc02d743e27ea01d6b84bc3d0e4e3c — 精简回归测试。
- 1af6cc83a515193470cad47e433851833032738b — 使用真实 BSTR 覆盖资源所有权路径。

## 验证状态

- 本轮没有可用的 Windows/amd64 本地执行环境。
- Push workflow run 47600306309（run 9591）与 47600373588（run 9594）均报告两个 Job 失败：Test (Go 1.23) 与 Windows native Automation (Go 1.23)。
- 两次 GitHub Jobs API 均返回 steps=null、logs_url=null，未提供可诊断的步骤或日志。因此这些结果不能证明测试已执行，也不能归因为源码测试失败；本批仍未验证。
- 新增回归测试带有 windows && amd64 build constraint，必须在 Windows/amd64 runner 上实际执行。

## 下一步

1. 恢复可诊断的 Windows/amd64 CI runner；执行 gofmt、go test ./... 和 go vet ./...。
2. 继续检查 native VARIANT 临时值在 SAFEARRAY 元素读取、写入、解码失败及嵌套资源转移时的所有权边界。
3. 对零元素 SAFEARRAY 的 Windows 表示与 VBA 语义进行参考验证；在取得证据前不改变可移植数组模型。
