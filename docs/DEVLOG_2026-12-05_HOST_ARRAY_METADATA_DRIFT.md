# 2026-12-05 开发增量：Host Array 读取快照与 Metadata 漂移

## 本次实现

新增 `TestStandardModuleHostArrayReadSnapshotMustMatchMetadata`，覆盖两种 Host Adapter 一致性违约：

1. `ArrayMetadata` 声明的 bounds 与随后 `Read` 返回数组的实际 bounds 不一致。
2. metadata 声明的元素类型与随后 `Read` 返回数组的元素声明不一致。

两个子测试都要求：

- metadata 预检通过后才发生一次 Host Read。
- staging 阶段发现实际数组与 metadata 不一致。
- 在调用过程体之前拒绝该参数。
- 不发生 Host Write，避免把不符合声明合同的快照提交回 Host。

## 设计意义

这组测试把两个阶段的职责区分清楚：

- metadata preflight：在不读取 Host 数组值的前提下，先验证参数声明和 Adapter 提供的元数据。
- staging snapshot：读取实际数组后，再验证其 bounds 与元素声明确实符合刚才采样的 metadata。

这不能消除并发修改竞态；Adapter 仍须遵守接口合同，在一次调用期间保证 metadata 与 Read 描述同一逻辑版本，或自行提供同步/版本检查。

## 提交

- `aefaa039`：新增 Host Array metadata drift 测试。
- `4d8ef440`：修正测试断言，避免引用测试替身不存在的计数字段。

## 验收

尚未取得 Go 测试执行结果。建议运行：

- `go test ./internal/interpreter -run 'TestStandardModuleHostArrayReadSnapshotMustMatchMetadata$' -count=1`
- `go test ./internal/interpreter -run 'HostArray.*(Metadata|StorageIdentity)|HostByRefArray' -count=1`
- `go test ./...`
