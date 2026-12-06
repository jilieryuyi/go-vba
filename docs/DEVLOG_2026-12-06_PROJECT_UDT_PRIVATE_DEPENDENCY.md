# 2026-12-06 跨 Project UDT 私有依赖边界

## 本批次目标

补充跨 Project UDT 依赖图的可见性回归测试。VBA Project 导出的 Public UDT 即使自身可见，如果其字段依赖不可从引用项目访问的 Private UDT，也不能作为完整类型图导入到消费项目。

## 新增测试

`internal/interpreter/project_udt_dependency_graph_test.go`

新增 `TestImportReferencedUserTypeGraphRejectsPrivateNestedDependencyAtomically`：

- 类型库定义 Private `InternalRecord`。
- Public `PublicEnvelope` 的字段引用 `InternalRecord`。
- 消费项目通过 Project Reference 请求导入 Public 根类型。
- 断言类型图导入失败。
- 断言根类型、Private 依赖及根类型身份均未泄漏到消费项目。

该测试把“根类型可见”与“整个依赖图可见”区分开，防止只验证根声明访问级别而遗漏字段依赖的可访问性。

## 验证状态

测试已提交。提交后未观察到对应 GitHub Actions push workflow run；本轮没有本地 Go runner，因此尚不能声称该测试通过。需要在 Go 1.23 环境运行：

- `go test ./internal/interpreter -run TestImportReferencedUserTypeGraphRejectsPrivateNestedDependencyAtomically`
- `go test ./...`
- `go test -race ./...`

## 下一步

1. 如果测试揭示实现缺陷，修复图导入的可见性检查及事务式暂存/提交。
2. 覆盖 Private 类型通过多层 Public UDT 间接依赖的情形。
3. 覆盖循环 UDT 依赖图，确保循环检测与失败回滚不泄漏部分声明。
4. 将 Project Reference 别名解析、同名类型冲突和可见性检查统一纳入一个依赖图验收矩阵。


## 后续覆盖：多层间接私有依赖

提交 `f23907e` 在 `project_udt_dependency_graph_test.go` 新增 `TestImportReferencedUserTypeGraphRejectsDeepPrivateDependencyAtomically`。依赖链为：

`PublicRoot -> PublicMiddle -> PublicLeaf -> PrivateLeaf`

断言导入失败后四个声明均未进入消费项目，且没有残留任何对应的类型身份。这补充了直接私有字段依赖测试，验证多层递归图不会因中间节点均为 Public 而放过底层 Private 声明。

## CI 状态更新

提交 `f23907e` 对应 GitHub Actions run #10695，两个 job（Windows native Automation、Test Go 1.23）均显示 failure。Job steps 未返回，日志下载返回 BlobNotFound，无法判定失败来自代码测试还是 runner/日志基础设施。本轮不能标记为通过，需恢复可用日志后定位。


## 后续覆盖：循环 UDT 依赖

提交 `6dcd568` 在 `project_udt_dependency_graph_test.go` 新增两项回归测试：

- `TestImportReferencedUserTypeGraphRejectsMutualCycleAtomically`：Public `First` 与 `Second` 互相按值引用。
- `TestImportReferencedUserTypeGraphRejectsSelfCycleAtomically`：Public `Node` 的字段直接引用自身。

两项测试均要求导入返回包含 `cyclic` 的明确诊断，并验证失败后 `userTypes` 与 `userTypeIdentities` 均无部分写入。实现中已有 DFS visiting-set 检测，本批次先用回归测试固定该行为，不重复实现已有逻辑。

本提交目前未观察到对应 Actions run；没有可用执行结果，测试仍待 CI 验证。


## 循环依赖诊断路径增强

后续提交 `0236ee3`、`78052ba` 和 `7ced97d` 改进了 UDT 图循环诊断：

- 错误信息从仅包含 Project 身份，改为包含完整模块/类型路径，例如 `Types.First -> Types.Second -> Types.First`。
- 互相引用测试现在要求诊断同时标出 `Types.First` 与 `Types.Second`。
- 自引用测试要求诊断标出 `Types.Node`。
- 修正路径拼接，避免循环闭合节点在错误信息中重复两次。

该变更没有改变已有的 staging-map 原子导入策略。当前尚未获得本地测试或 GitHub Actions 的执行结果，不能据此认定测试通过。


## 跨 Project 循环与失败重试覆盖

新增提交 `09b0518`：`TestImportReferencedUserTypeGraphRejectsCrossProjectCycleAtomically` 构造 A、B 两个互相添加 Project Reference 的项目，分别声明 Public `ARecord` 与 `BRecord`，字段跨项目反向引用。测试要求诊断包含完整的 `Types.ARecord`、`Types.BRecord` 路径，并验证正式运行时没有残留类型或身份。

新增提交 `c045950`：`TestImportReferencedUserTypeGraphCanRetryAfterDependencyIsAdded` 首次导入因缺少依赖而失败，确认无部分注册；随后在引用项目中补充缺失 UDT，再使用同一个 resolver 重试，要求完整图成功注册且嵌套类型身份来自正确的 Project/Module。

CI 状态：
- `09b0518` 对应 Actions Run #10703，Go 1.23 与 Windows Native Automation 两个 Job 均失败；job steps 未提供，日志接口返回 BlobNotFound，无法判定失败原因。
- `c045950` 查询时未发现对应 Actions run。
- 当前没有可用的本地 Go 测试结果。上述新增测试仍待可靠执行验证。


## 同一 Project 多别名引用的 UDT 导入幂等性

提交 `470f386` 新增 `TestReferencedUDTGraphImportIsIdempotentAcrossAliases`：

- Consumer Project 通过 `PrimaryAlias` 与 `SecondaryAlias` 两个别名引用同一个 Library Project。
- 先经 PrimaryAlias 导入包含嵌套依赖的 `SharedRoot -> SharedLeaf`。
- 再经 SecondaryAlias 导入同一依赖图。
- 验证第二次导入不替换已有 AST 声明、不改变类型和身份注册数量，且两个 UDT 的 Project/Module 身份保持不变。

该测试用于区分“不同 Project 的同名类型冲突”与“同一 Project 的多个别名指向同一类型身份”两种情况。提交后未发现 Actions run；本地测试结果不可用，仍待 CI 验证。


## Diamond 依赖图的 UDT 去重

提交 `c9bdb88` 新增 `TestReferencedUDTGraphImportDeduplicatesDiamondDependency`，构造：

`RootRecord -> LeftRecord -> SharedRecord`

`RootRecord -> RightRecord -> SharedRecord`

测试验证共享节点 `SharedRecord` 经两条路径到达时只注册一次，所有四个 UDT 的身份均指向正确的 Library Project/Module，并且左右分支字段解析到同一个共享类型身份。实现现有的 DFS `imported` 集合以 Project/Module/Type 身份作为键；本次用 Diamond 图固定这一语义，避免按路径重复导入。

该提交尚未获得本地测试结果；需等待 GitHub Actions 执行确认。


## Project Reference Resolver 的快照生命周期

提交 `9c54f5e` 新增 `TestProjectReferenceResolverRequiresRebuildAfterNestedReferenceMutation`：

- 先构建 Consumer -> Intermediate 的 resolver，并缓存 Intermediate 的 nested resolver。
- 随后给 Intermediate 添加 Terminal Project Reference。
- 验证旧 nested resolver 仍保持构建时的快照，不会在没有同步机制的情况下悄悄改变。
- 从 Consumer 重新构建 root resolver 后，验证新的引用链可以解析 Terminal 中的 Public Enum，并保留 Terminal 的 ProjectIdentity。

提交 `3e0a019` 明确了 `ProjectReferenceResolver` 的生命周期约定：它是不可变语义快照；Project References 或被引用项目的模块声明发生变化后，调用方必须从根项目重建 resolver。这样可以避免缓存内容部分刷新、Symbol 指针来源不一致等隐蔽问题。

当前未取得本地 Go 测试结果；需要通过 CI 验证。
