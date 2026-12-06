# 三层过程转发中的嵌套 UDT 重复 ByRef 别名

日期：2026-12-07

## 目的

现有测试分别覆盖多层 ByRef 转发、重复 ByRef 别名、嵌套 UDT 字段代理。本用例将三者组合，检查嵌套 UDT 标量字段在多个过程激活帧之间转发时，重复别名是否保持同一调用方存储身份。

## 测试设计

新增 `internal/interpreter/byref_three_level_nested_udt_alias_forwarding_test.go`：

- 调用方将同一字段 `source.Payload.Value` 两次作为 ByRef 实参传入第一层过程。
- 第一层将两个 ByRef 形参继续转发到第二层。
- 第二层继续转发到第三层。
- 第三层通过第一个别名加 1，再通过第二个别名加 10。
- 调用方最终 `source.Payload.Value` 必须为 11。

本用例关注代理身份在三层过程帧中的保持，不涉及 Host 属性或外部副作用代理。

## 本轮范围与验证

仅新增回归测试，没有修改运行时。测试提交：`2235be7180c732f31f3b27b2410e834e572c3334`。

GitHub Actions 当前仍有 Runner 未分配的问题；本测试尚未执行，不能标记为通过。后续应与已有三层对象/接口转发、递归重复别名错误展开、嵌套 UDT 字段别名测试一起执行。

## 后续

若测试失败，优先检查 ByRef 形参绑定是否保留原始 cell / referenceIdentity，以及代理写回是否正确穿透每一层；避免在没有失败证据时改动运行时。
