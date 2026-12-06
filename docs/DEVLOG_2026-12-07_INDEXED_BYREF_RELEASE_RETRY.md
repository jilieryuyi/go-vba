# Indexed Property ByRef Panic 展开中的 Release 失败重试

日期：2026-12-07

## 本轮改进

扩展 `internal/interpreter/indexed_property_byref_frame_cleanup_test.go` 的对象引用 fake，使其能够注入一次瞬时 Close/Release 失败，并分别统计克隆数、释放尝试数和成功释放数。

`PanicNow` 在触发原始 panic 前注入一次 Release 失败。测试验证：
- 原始 panic 仍然原样传播；
- 调用方过程帧异常退出时，失败的引用不会被丢弃；
- 首次 `EvaluationContext.Close` 重试该引用并报告本次清理错误；
- 第二次 Close 完成清理；
- 成功释放的引用不会重复 Release；
- 总 Release 尝试次数等于克隆引用数加一次失败后的重试。

## 重要边界

fake 对象共享统计状态，测试验证的是同一 indexed ByRef 调用路径上的对象引用清理与重试闭环，不声称这是原生 Office COM 自动化服务器的实测结果，也不推导 VBA 语言规范语义。

## 提交

- 测试强化：`bdd89056041bca2c38e5c9da373a675f10d1d36e`

## 验证

没有可用的实际 Go Runner；本轮未执行 gofmt、go test、race 或 vet。Actions 的 runner 分配状态需重新检查。

## 后续

下一步检查该测试在执行顺序上的精确对象归属，必要时将 fake 改为按 Clone 序号记录引用身份，以区分索引快照、调用参数临时引用和根环境源引用；Runner 可用后运行 focused test 和完整 interpreter suite。
