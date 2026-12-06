# Indexed ByRef Release 失败引用身份精确断言

日期：2026-12-07

## 本轮改进

在上一轮的瞬时 Release 失败测试基础上，为 fake Automation 对象增加 Clone 序号与引用 ID。Panic 注入点记录当时最后取得的对象引用 ID，并将一次性 Release 故障限定到该引用。

异常展开后，测试不仅检查“有一个 Release 失败”，还检查失败的引用 ID 与 Panic 边界指定的索引快照 ID 一致。后续仍验证首次 Context.Close 重试、第二次 Close 完成，以及总 Release 次数仅比 Clone 数多一次（对应一次失败尝试的重试）。

## 语义边界

“Panic 边界最后取得的对象引用即持久索引快照”是本测试根据当前调用路径构造的实现级断言。必须在真实 Runner 上执行，并在需要时结合实际 clone 顺序日志进一步确认；目前不能声称已运行验证。

## 提交

- 引用身份精确断言：`f8b44da9420cc48029ac8142766bad99cd9ec748`

## 验证

尚未运行 gofmt、go test、race 或 vet。GitHub Actions 最近的 job 仍为 runner_id=0、steps=0。

## 后续

- 审核引用克隆顺序是否稳定，避免把“最后一个 Clone”过度等同于某类代理快照。
- Runner 可用后执行 focused test。
- 如顺序无法稳定保证，改为在 retainLValueVariantSnapshots 的测试 seam 直接标记 snapshot identity，而不是依赖全局克隆序号。
