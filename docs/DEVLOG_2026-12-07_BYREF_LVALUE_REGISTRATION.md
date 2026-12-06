# ByRef LValue 快照注册路径与所有权注释校正

日期：2026-12-07

## 本轮改进

上一轮的 borrower 生命周期测试通过直接向 owner 的 `lvalueCleanup` 添加快照，验证了 Environment.Close 的所有权隔离，但没有直接覆盖生产注册入口。本轮将测试改为调用 `EvaluationContext.retainLValueVariantSnapshots`，由该方法在调用方当前 `Variables` 环境中登记两个快照，再关闭借用 ByRef cell 的子环境。

测试继续断言：
- borrower activation 关闭不释放快照；
- owner 关闭按逆序释放；
- B 失败后保留，A 成功后移除；
- owner 再次 Close 只重试 B。

同时修正 `host_member_ownership.go` 的注释：快照生命周期由解析 LValue 时的 owner Environment 管理，而不是笼统地描述为直到 EvaluationContext.Close。此为注释准确性修正，没有改变运行时逻辑。

## 提交

- 测试强化：`7c0fcd01645537ba89eaa386a8cb647a2a039e4e`
- 所有权注释修正：`233fc21624476305dcda9e5424e072adab47829c`

## 验证状态

尚未在 Go Runner 上执行；Actions 之前持续在 Runner 分配前失败。本轮不宣称测试通过。

## 后续

真实执行该测试和整个 environment cleanup / ByRef / indexed property 测试集。若进一步扩展，优先增加 caller procedure frame 自身退出时释放快照、而不是只在根 Environment.Close 时释放的集成级覆盖。
