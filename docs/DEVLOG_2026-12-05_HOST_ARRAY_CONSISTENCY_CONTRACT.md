# 2026-12-05 开发增量：Host Array 一致性与并发边界

## 本次审查

复核了以下实现：

- `internal/runtime/array_reference.go`
- `internal/interpreter/host_array_argument.go`
- `internal/interpreter/host_procedure.go`

当前调用流程先采样声明 metadata，再读取 Host 数组值，并检查 Read 返回值的 bounds 和 element declaration 是否与 metadata 一致。别名按稳定的 ByRef identity 合并；只有显式提供匹配的 ArrayStorageIdentity 时，才跨 wrapper 复用 metadata 快照。

## 本次文档修订

在 `ArrayArgumentReference` 接口合同中明确：

1. metadata 与 Read 必须描述同一个逻辑存储版本。
2. 解释器不会在 metadata、Read、Write 之间锁定 Host 存储。
3. 允许并发修改的 Adapter 必须自行同步，或自行提供版本检查。
4. metadata preflight 不是并发控制机制。
5. 成功写入重分配数组后，后续 metadata 必须反映新的 bounds。
6. 解释器会尝试补偿写入，但不能撤销 Adapter 无法逆转的外部副作用。
7. alias identity 必须在一次调用期间保持稳定。

## 设计边界

当前 Host API 没有统一的 Begin/Commit/Rollback 或版本令牌接口。因此不能宣称跨多个 Host location 的强原子事务，也不能仅靠解释器层面的快照阻止其他线程或外部系统在调用期间修改数组。

本次选择先把现有实现真正能够保证的行为写进接口合同，而不是引入未经验证的锁或伪事务抽象。

## 提交

- `f0249914`：澄清 Host Array metadata、Read、Write 的一致性与并发合同。

## 验收

本次是接口注释修订，没有执行 Go 测试。CI 是否实际分配 Runner 仍需继续确认。
