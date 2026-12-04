# 2026-12-05 开发增量：Host 数组元数据中的 UDT 默认值深拷贝

## 本次实现

- 在 `internal/runtime/array_reference_test.go` 新增 `TestArrayArgumentMetadataCloneIsolatesNestedUDTDefault`。
- 测试覆盖 Host 数组元数据的复合快照：`ElementDefault` 使用带项目级声明 identity 的 UDT 值，内部同时包含 Long 与 String 字段。
- 克隆元数据后修改克隆值的两个字段，并修改克隆 Bounds；随后逐项验证原始 UDT 字段、Bounds 和 ElementTypeIdentity 不受影响。
- 该测试补足了此前只验证 Bounds slice 隔离、未验证 UDT 默认值内部字段隔离的覆盖缺口。Host ByRef 数组在预检、暂存与回滚期间依赖元数据快照，因此复合默认值也必须保持独立。

## 提交

- `d6b08ffe`：增加 UDT 元数据深拷贝回归测试。
- `58105dce`：修正测试使用的 Variant 字符串读取 API。

## 验收状态

- 已提交到默认分支。
- 当前环境没有执行本地 Go 工具链；GitHub Actions 在此前多次运行中于 runner 分配前失败（`runner_id=0`、空 runner name、空 steps）。因此本测试尚未获得编译或执行通过的证据，不标记为通过。
- 后续应先确认仓库 Actions runner / permissions 配置，再执行 `go test ./internal/runtime` 与 `go test ./...`。

## 下一步

- 将相同的深拷贝验证扩展到 Variant 数组默认值中嵌套的数组、对象引用与多层 UDT。
- 继续覆盖 typed Host ByRef 数组在多存储写回失败时的补偿路径，确保 rollback errors 的输入索引、逆序聚合与存储不一致标记同时正确。
