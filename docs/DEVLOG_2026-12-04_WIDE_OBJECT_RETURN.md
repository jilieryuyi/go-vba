# 2026-12-04 — Object / Variant 宽类型返回的对象身份

- 新增 `internal/interpreter/class_wide_object_return_test.go`。
- `Function ... As Object` 与 `Function ... As Variant` 均从另一个 Project 返回同名 Customer 对象；验证宽类型返回不错误套用当前 Project 的强类型声明，并保留原对象实例及其 `VBATypeIdentity()`。
- 新增 Class `Property Get ... As Variant` 对照，验证属性返回同样保留对象实例和来源 Project identity。
- 这组测试与此前强类型对象返回测试形成边界矩阵：强类型 Customer 返回拒绝同名异 Project 对象；Object/Variant 宽类型返回允许携带该对象，同时不丢失实际对象身份。
- 测试提交：`99c2107`（`99c210787723f6385f2e3aa4ee5b6584371a9e40`）。
- 本环境没有执行本地 Go 工具链；尚未运行 `gofmt`、`go test ./...`、`go vet ./...`。本次提交未获得有效 CI Runner 结果前，不将新增用例计入已验收任务，也不宣称测试通过。
- 下一步：补齐 `Property Get ... As Object` 的正向路径及宽类型返回 Nothing 的语义；再检查对象数组经 Variant/Object 宽类型参数和返回值传递时的对象引用身份与数组复制边界。

## 补充：Property Get 与默认返回值

- 增加 `Property Get ... As Object` 返回 foreign Project 对象的正向用例；确认 Object 宽类型不按当前 Project 的 Customer 声明进行错误拦截，并保留原对象实例。
- 增加 Function / Property Get 的默认返回值矩阵：未赋值的 Object 返回 Nothing；未赋值的 Variant 返回 Empty。
- 新增用例提交：`eaa4fad`；修正重复测试名提交：`c541349`。
- GitHub Actions Run `47333231792`（测试提交）与 Run `47333254672`（文档提交）均快速 failure；对应 Job `runner_id=0`、`runner_name=""`、`steps=[]`。这表明 Runner 未启动，不能据此判断 Go 源码或测试失败。
- 后续提交 `c541349` 的 CI 结果仍待查询。本环境没有本地 Go 工具链，新增测试继续保持未验收。

- 修正默认返回值测试的调用形式：Class Module 的 Function 必须通过实例成员调用（`holder.NoObject()` / `holder.NoVariant()`），不能作为标准模块全局过程调用。修正提交：`ae31934`。
- 截至该记录时，前序 Actions Run 均以 `runner_id=0`、空 `steps` 快速失败；没有 Go 编译/测试输出。该环境也没有本地 Go 工具链，故本批测试尚未验收。

- 重命名 Variant Property Get 用例，使测试名与声明类型一致；Object Property Get 单独保留用例。提交：`b168b4d`。
- 复查 Go 1.23 Run `47333352809`：Job `145042366062` 的 `runner_id=0`、`steps=[]`，日志端点返回 BlobNotFound；工作流定义本身包含 checkout、setup-go、gofmt、`go test ./...`、`go vet ./...`，但这些步骤均未启动。当前失败属于 Runner/Actions 作业启动层，不能归因于代码测试。

## 补充：对象数组 ByVal / ByRef 传递边界

- 新增 `TestObjectArrayParameterPassingPreservesReferenceAndContainerSemantics`，通过真实解释器语句创建并初始化 `Customer()` 数组，再调用声明为对象数组参数的过程。
- ByVal 路径验证：过程内替换数组元素不写回调用方数组；调用方仍持有原对象引用。数组容器按值隔离，但对象元素仍是引用，不进行对象深拷贝。
- ByRef 路径验证：过程内替换数组元素会写回调用方数组。
- 修正测试使用的 AST 参数传递类型为 `ast.PassingMode`。测试提交：`00439dc`、`c906265`。
- 本轮仅新增解释器回归测试，没有修改生产运行时代码；待有效 Go 1.23 Runner 执行后才能验收。

## 补充：多维对象数组 Preserve

- 新增 `TestMultidimensionalObjectArrayPreserveRetainsObjectIdentity`。
- 使用二维强类型对象数组，验证 `ReDim Preserve` 扩展最后一维后，原有元素的对象实例指针不变，两个维度的上下界保持正确。
- 在扩容后的新区域写入另一个 Project 的同名 Customer，验证仍由声明类型身份校验拒绝；失败后再次读取原元素，确认既有引用没有被破坏。
- 测试提交：`4c91b35`。
- 本轮仍以回归测试为主，没有修改生产执行器逻辑。Go 1.23 Actions Job 仍有 runner_id=0 / steps=[] 的启动故障，尚无可用测试结果。

## 补充：Variant 返回对象数组

- 新增 `TestVariantFunctionAndPropertyGetReturnObjectArrayWithoutLosingReferences`。
- 通过 VBA 语句创建 `Customer()` 强类型对象数组，再分别经标准模块 `Function ... As Variant` 与 Class Module `Property Get ... As Variant` 返回。
- 验证返回值仍是数组、保留非零下界及数组长度，并逐项核对对象实例指针，确保返回过程没有把对象引用替换成副本或丢失。
- 本用例覆盖 Variant 对象数组的 Function / Property Get 读取路径；不代表 Variant 数组的 ByVal/ByRef 全部边界已经完成。
- 测试提交：`373035c`。尚未获得可执行 Go 测试的 CI Runner 结果。

## 补充：Variant 对象数组参数传递

- 新增 `TestVariantObjectArrayParameterPassingCopiesOrAliasesContainer`，分别验证 Variant 数组形参的 ByVal / ByRef 行为。
- 测试将对象引用放入 `Variant()` 数组，再由过程将其中一个元素替换为另一个对象实例。
- ByVal 应复制数组容器，调用方原元素不变；ByRef 应共享调用方数组变量，元素替换写回调用方。
- 两种方式都应保留元素所指向的对象实例，不执行对象深拷贝。
- 测试提交：`a69b940`。目前仅增加回归测试，尚未改变参数绑定实现；Actions Runner 需恢复后才能完成验收。

## 补充：动态数组形参的秩校验修正

- 检查 ByVal / ByRef 数组参数绑定时发现，秩校验无条件将实参数组维数与 `parameter.Dimensions` 长度比较。
- 对未携带固定维数声明的动态数组形参（`IsArray=true`、`Dimensions` 为空），这会把合法的已分配数组误判为维数不匹配。
- 修正为：仅当形参 AST 明确携带维数信息时，才比较实参数组的秩；未指定维数的动态数组形参不再被错误地按零维数组处理。
- 同时适用于 ByRef 与 ByVal 两条绑定路径。
- 代码提交：`d74d57a`。此前新增的 Variant 数组 ByVal / ByRef 测试现在可以覆盖该路径，但当前环境仍未能运行 Go 测试。

## 补充：数组作为 Variant 标量 ByVal 实参

- 新增 `TestVariantScalarByValParameterReceivesArrayWithIndependentContainer`。
- 与显式数组形参（`value() As Variant`）区分，测试将动态 Variant 数组传给普通标量形参 `value As Variant`。
- 在过程内替换 Variant 数组元素，并检查调用方数组中的原对象引用未变化，覆盖 Variant 标量参数承载数组值时的容器隔离路径。
- 该测试只定义 ByVal 行为，不据此推断 ByRef Variant 标量与数组形参具有相同规则。
- 测试提交：`fd33e91`。尚未通过有效 Go Runner 执行。

## 补充：未分配 Variant 动态数组的参数传递与显式秩校验

- 新增 `TestUnallocatedVariantArrayParameterPassingPreservesAllocationOwnership`：将尚未分配的 `Variant()` 动态数组分别传入 ByVal / ByRef 数组形参，过程内执行 `ReDim` 并写入元素。
- 预期 ByVal 只在局部参数变量上分配，调用方仍保持未分配；ByRef 则通过共享变量 cell 将分配结果和元素写回调用方。
- 新增 `TestExplicitArrayParameterRankRejectsMismatchedActualRank`：二维实参数组传入显式声明为一维的 Variant 数组形参，ByVal / ByRef 均应拒绝。
- 这两组测试补足了此前“未指定维数的形参不应被当作零维”修复的反向约束：未指定秩允许推断，显式秩仍必须匹配。
- 测试提交：`1496a6e`、`e11a41e`。当前尚无可用 Runner 执行这些测试，不能视为验收通过。

## 补充：数组生命周期操作与 Variant 标量引用传递

- 新增 `TestEraseDynamicArrayParameterRespectsByValAndByRefOwnership`：在数组形参内执行 `Erase`，验证 ByVal 仅清除局部数组，ByRef 清除调用方动态数组。
- 新增 `TestReDimPreserveParameterRespectsByValAndByRefOwnership`：在数组形参内执行 `ReDim Preserve` 并写入扩展元素，验证 ByVal 的边界变化不写回，ByRef 的边界和新元素写回，同时检查原有元素保留。
- 新增 `TestVariantScalarByRefParameterAliasesArrayContainer`：Variant 标量变量当前承载数组时，通过 ByRef Variant 标量参数修改数组元素，验证调用方看到同一容器的变更；与此前 ByVal Variant 标量容器隔离测试形成对照。
- 测试提交：`bfb799f`、`8d40226`。本轮只新增测试与开发记录，没有修改生产逻辑；由于 GitHub Actions Runner 未启动，以上测试仍未获得实际执行结果。

## 补充：Variant 函数数组返回值进入参数调用链

- 新增 `TestVariantFunctionArrayReturnCanBePassedToByValArrayParameter`：通过真实模块函数调用取得 Variant 数组返回值，再将该值作为 ByVal 数组形参实参；过程内修改元素后，检查函数返回值副本未被修改。
- 新增 `TestVariantFunctionArrayReturnCanBeAssignedThenPassedByRef`：将 Variant 数组函数返回值赋给变量，再以 ByRef 数组形参传入过程；检查元素修改写回该变量。
- 这两项测试覆盖“函数返回 -> 临时值/变量 -> 参数绑定 -> 数组元素修改”的不同路径。ByRef 测试特意先赋值给可寻址变量，不将函数调用表达式直接当作 ByRef 实参。
- 测试提交：`10d37b8`。本轮仍为测试覆盖扩展，没有修改运行时生产逻辑；需等待有效 CI Runner 执行。
