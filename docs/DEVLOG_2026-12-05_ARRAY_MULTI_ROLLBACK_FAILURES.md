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

## 回滚失败测试断言加固

- 在多回滚失败测试中增加三个数组的逐元素原值断言，并验证各 Host metadata Bounds 在补偿调用后回到原始范围。
- 该检查区分“adapter 返回恢复错误”与“测试 adapter 实际保存的值”：当前注入点是在写入原始值/Bounds 后再返回错误，因此数据内容可已恢复，但 adapter 仍报告不确定性；`StorageMayBeInconsistent()` 仍应为 true。
- 加固测试代码提交：`a9da7fdb5d1027935aa804dfcc55d00e5487579e`。
- 尚未获得有效 Go 测试执行结果。

## Host alias wrapper contract 明确化

- 在 `internal/runtime/array_reference.go` 补充 `ArrayArgumentReferenceIdentity` 行为契约：
  - 相同非空 ByRef identity 表示同一 Host 位置，必须在一次调用期间稳定且不能跨不同位置碰撞；
  - 解释器只读取一次，并使用首次出现的 wrapper 执行提交与补偿写回；
  - 因此共享 identity 的 wrapper 必须具有可互换的 Read/Write 语义；
  - 相同非空 `ArrayStorageIdentity` 还要求 metadata 描述同一声明/存储契约，且只采样首个 wrapper 的 metadata。
- 这是 Adapter 侧必须遵守的契约，解释器无法仅凭 wrapper 指针验证其真实性。
- 文档/API 注释提交：`dfef4610536b52531b9e94f979adff3da199ac7c`。
- 尚未运行 Go 测试；CI runner 启动问题仍待处理。

