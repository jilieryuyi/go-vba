# 2026-12-04 — 数组元素赋值保留 Class Project Identity

- 修复 `arrayElementCellFromBase` 未把数组声明的对象元素类型和 Project Identity 复制到元素代理 cell 的问题。
- 该遗漏会使 `Set customers(i) = otherProject.Customer` 绕过普通对象变量已有的身份校验，即使 ByRef 数组参数入口本身已验证数组元素身份。
- 数组元素代理现在继承 `arrayElementObjectType` 与 `arrayElementObjectIdentity`；因此 `variable.assignValue` 的既有对象类型/身份验证也覆盖索引赋值和 ByRef 元素写回。
- 新增 `TestObjectArrayElementAssignmentEnforcesProjectIdentity`：同名 Customer 的 Billing 实例被 CRM 数组拒绝，CRM 实例被接受，并验证写回结果。
- 本轮只做了源码级检查；当前会话没有 Go 编译执行环境，不能宣称测试已通过。CI Runner 状态仍需单独确认。

- 追加修正：数组元素的默认值为 `Nothing` 时，不应把 `NothingKind` 当作普通标量声明类型再执行 `runtime.Convert`；对象数组元素应由对象类型及 Project Identity 元数据约束。元素代理现跳过该标量强制转换，避免正确对象引用也被错误转换成 Nothing。
- Actions Run `47317827562` 对应 Job 的 `runner_id=0`、`runner_name=""`、`steps=[]`，仍未实际启动 Runner；当前没有 Go 测试执行结果。

# 2026-12-04 — UDT 数组字段整体赋值的项目身份校验

- 补齐此前只覆盖逐元素赋值、没有覆盖整体数组替换的路径：当 UDT 字段声明为某个 UDT 类型的数组时，整体赋值会逐个检查数组元素的 UDT 名称与声明身份。
- 同名但来自其他 VBA Project 的 UDT 元素现在会被拒绝；同项目元素正常接受。未分配的动态数组保留其未分配状态，不执行元素遍历。
- 新增 `TestUDTArrayFieldBulkAssignmentRejectsForeignProjectElements`，覆盖同项目接受与跨项目拒绝。
- 代码变更提交：`afc91a97`；测试构造修正提交：`ddf3978f`。
- 对应 Actions Run `47318227075` 仍以 `runner_id=0`、`steps=[]` 结束，没有 Go 编译或测试日志；本轮测试结果未验证。

- 补充端到端回归测试 `TestUDTArrayFieldAssignmentRejectsForeignProjectThroughLValue`：通过真实 UDT 字段左值执行整体数组赋值，验证同项目数组可写入、跨项目同名 UDT 数组被拒绝，并验证失败赋值不会破坏字段原值。
- 测试已提交：`46b04773`。对应 Actions Run `47318489097` 在查询时仍处于 queued，尚未产生执行步骤。

- 进一步补齐未分配动态 UDT 数组的身份检查：数组没有元素时，仍从 `ArrayElementDefault` 读取元素默认值携带的 UDT 声明身份，避免空数组绕过跨 Project 类型检查。新增端到端断言，覆盖已分配的外部 UDT 数组与未分配但带外部 UDT 默认类型的动态数组。
- 实现与测试提交：`a1868551`。该检查只在默认值确实为 UDT 时校验身份；对 Variant/Empty 默认值不擅自推断声明类型。

- 扩展到过程参数边界：新增 `TestByRefUDTArrayParameterRejectsUnallocatedForeignProjectArray`，使用同名 `Record`、不同 Project Identity 的未分配动态数组，验证它不能作为本项目的强类型 ByRef UDT 数组参数传入。该用例覆盖参数绑定入口，而不只是 UDT 字段赋值入口。
- 参数边界测试提交：`525d5e05`。

- 扩展 ByRef UDT 数组参数校验：原有逻辑只核对声明的数组元素默认值身份，不能防止运行时数组中混入单个外部 Project 的同名 UDT 元素。现在在参数绑定阶段复用完整数组校验器，检查默认元素类型以及所有已分配元素；新增混合身份数组测试，并验证同身份数组仍可通过。
- 参数逐元素校验实现与测试：`7cf12917`；随后修正校验调用的作用域：`c0a9e28f`。

- 扩展函数返回身份回归：在嵌套 UDT 函数返回测试中，除值复制语义外，明确断言返回值外层 UDT 与嵌套字段 UDT 的 Project/声明身份均与被调用模块的声明一致（`60caea67`）。
- 增加 UDT 动态数组生命周期集成测试：经 `ReDim`、`ReDim Preserve`、`Erase` 后，数组保持未分配状态且 `ArrayElementDefault` 仍携带原 UDT 名称和声明身份（`8c54f375`）。该测试验证解释器执行路径，而非仅验证 runtime 构造函数。

- 收紧上述两组回归测试的预期值来源：身份比较直接以同一运行时中声明变量/源值携带的身份为基准，不依赖退出模块执行上下文后的名称解析结果（`1072cec5`）。

- 将 UDT 身份校验扩展为递归声明图校验：验证外层 UDT 后，按当前模块的 UDT 声明遍历所有静态类型 UDT 字段；对 UDT 数组字段检查默认元素和每个实际元素，并继续递归其嵌套字段。Variant/Object 字段保持不透明，不把动态内容误判为静态 UDT 成员。
- 标量 UDT 字段转换、UDT 数组默认元素/实际元素校验均复用递归校验器。新增回归测试覆盖外层身份正确但内层标量字段或数组元素来自其他 Project 的情况（`7832493b`, `519f3d1f`）。

- 将递归 UDT 身份图校验接入过程边界：ByVal 参数、括号强制 ByVal 的 ByRef 参数、普通 ByRef 标量参数，以及函数/Property Get 的 UDT 返回值。ByRef UDT 数组参数继续通过数组校验器逐元素递归验证。
- 新增 `TestByValUDTParameterRejectsForeignNestedDeclaration`，覆盖外层 UDT 身份正确、嵌套字段却来自其他 Project 的 ByVal 调用拒绝场景（`86751b13`, `cb39ed9a`, `4ba22926`）。
- 这一阶段仍未声称支持 UDT 数组函数返回；该语法和返回存储路径需独立核实后再实现。
