# 2026-12-06 Dispatch ByRef 引用生命周期保护

## 本批次目标

补齐 Automation Dispatch ByRef 补偿重试的引用生命周期约束，避免事务、调用或原生资源作用域已经结束后，运行时仍对失效引用执行恢复写入。

## 实现

- 新增可选能力接口 `DispatchReferenceLifecycle`，由引用适配器通过 `ValidateDispatchReference() error` 声明当前引用是否仍可安全访问。
- `AutomationDispatchReferenceSet.RetryCompensation` 在每次恢复写入前检查该能力。
- 生命周期校验失败时，不调用引用的 `Write`，并将该 binding 保留在待补偿队列中。
- 生命周期回调 panic 会被转换为普通错误，避免越过运行时补偿错误路径。
- 不实现可选生命周期接口的旧引用继续保持原有行为，保证接口向后兼容。
- 新增回归测试：先制造补偿失败，再令引用过期，验证重试不访问引用；恢复有效状态后再次重试，确认原始值成功恢复。

## 验收边界

生命周期检查只能证明适配器在检查时报告引用有效；适配器仍须保证从校验到写入之间的句柄稳定性。若底层资源可能并发释放，适配器应在自身内部通过锁、租约或事务句柄保证原子访问，而不能依赖本接口消除 TOCTOU 竞态。

## 验证状态

已提交实现和针对过期引用的回归测试。GitHub Actions 的 Go workflow（run #10690）显示两个作业均失败，但作业步骤列表为空，日志下载端点返回 BlobNotFound；因此目前无法判断失败发生在代码测试还是 runner/任务初始化阶段，也不能宣称全仓测试通过。需要在可用 runner 上重跑并取得实际步骤日志。

## 后续

1. 为 HostArgumentTransaction 与 DispatchReference 的联合写回定义单一提交/回滚边界。
2. 验证 Commit 已开始后的错误不得触发二次 Rollback，且 Close 不得改变已确定的事务结果。
3. 对跨 Project UDT 类型解析建立 project-qualified identity，避免仅按类型名合并不同项目中的同名类型。
