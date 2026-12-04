# 2026-12-05 开发增量：多个 Host 数组回滚失败的错误聚合

- 新增 `TestStandardModuleHostByRefArrayMultipleRollbackFailuresAreAggregatedInReverseOrder`。
- 同一过程修改三个独立 Host ByRef Long 动态数组。第三个数组首次写回在 Host 已变更后失败；随后按逆序恢复第三、第二、第一存储。
- 测试令第二、第一存储的补偿写回分别返回“已变更后失败”，验证解释器继续尝试剩余补偿，而不是遇到首个 rollback error 就提前终止。
- 断言主错误 InputIndex 为 3；RollbackErrors 按逆序收集为 [2, 1]；`errors.As` 可取得首个结构化 rollback error；`StorageMayBeInconsistent()` 在存在任意 rollback error 时为 true；每个 Host 存储只 Read 一次并执行提交/补偿两次 Write。
- 代码提交：`8a148fe31375b7e8dbff9a253111b0e978010a5e`。
- 验收：本地 Go 工具链未运行；新增测试尚未获得有效 CI 执行结果。
- CI 环境阻塞：此前 Job 在 runner 分配前结束（runner_id=0、空 runner name、空 steps）；需先检查仓库 Actions runner / permissions。

## 本次提交的 CI 状态

- Run #5581（ID `47398153533`）对应代码提交 `8a148fe`，结论 failure。
- Job 在约 2 秒内结束，Jobs API 仍返回 `runner_id=0`、空 runner name、`steps=[]`。因此没有证据表明 Go 编译或测试步骤已启动。
- 文档提交触发的后续 Run #5582–#5584 也为 failure；本轮仍未获得源码测试执行结果。

