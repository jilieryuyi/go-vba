# 2026-12-04 — 数组元素赋值保留 Class Project Identity

- 修复 `arrayElementCellFromBase` 未把数组声明的对象元素类型和 Project Identity 复制到元素代理 cell 的问题。
- 该遗漏会使 `Set customers(i) = otherProject.Customer` 绕过普通对象变量已有的身份校验，即使 ByRef 数组参数入口本身已验证数组元素身份。
- 数组元素代理现在继承 `arrayElementObjectType` 与 `arrayElementObjectIdentity`；因此 `variable.assignValue` 的既有对象类型/身份验证也覆盖索引赋值和 ByRef 元素写回。
- 新增 `TestObjectArrayElementAssignmentEnforcesProjectIdentity`：同名 Customer 的 Billing 实例被 CRM 数组拒绝，CRM 实例被接受，并验证写回结果。
- 本轮只做了源码级检查；当前会话没有 Go 编译执行环境，不能宣称测试已通过。CI Runner 状态仍需单独确认。

- 追加修正：数组元素的默认值为 `Nothing` 时，不应把 `NothingKind` 当作普通标量声明类型再执行 `runtime.Convert`；对象数组元素应由对象类型及 Project Identity 元数据约束。元素代理现跳过该标量强制转换，避免正确对象引用也被错误转换成 Nothing。
- Actions Run `47317827562` 对应 Job 的 `runner_id=0`、`runner_name=""`、`steps=[]`，仍未实际启动 Runner；当前没有 Go 测试执行结果。
