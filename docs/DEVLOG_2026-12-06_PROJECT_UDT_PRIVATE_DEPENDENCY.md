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
