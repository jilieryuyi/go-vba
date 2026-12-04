# 2026-12-05 开发增量：Host 数组身份协议拒绝空值

## 问题

Runtime 的 `ArrayArgumentReferenceIdentity` 是适配器主动选择的跨 wrapper 数组元数据共享协议。接口契约要求 `ArrayStorageIdentity` 非空，并且与通用 `ArgumentReferenceIdentity` 完全一致。

此前预检只在数组身份非空时检查二者是否一致。若适配器实现了该 opt-in 接口，却返回空数组身份或空 ByRef 身份，解释器会把它降级为不参与元数据缓存的普通引用继续执行。这与接口契约不符，也会让错误的身份声明延迟到后续别名分组阶段才暴露。

## 实现

- `snapshotHostArrayArgumentMetadata` 现在要求两个身份均非空且完全相等。
- 不满足契约时，在调用 `ArrayMetadata`、Host `Read` 或 Host `Write` 之前返回 `ErrUnsupportedArgument`。
- 没有实现 `ArrayArgumentReferenceIdentity` 的旧适配器仍保持兼容：它们不参与跨 wrapper 元数据缓存，原有按通用 ByRef identity 分组行为不变。

## 回归测试

新增 `TestSnapshotHostArrayArgumentMetadataRejectsEmptyOptInIdentitiesBeforeSampling`，覆盖数组身份为空、ByRef 身份为空、两者均为空；每个用例都断言错误可由 `errors.Is` 识别为 `ErrUnsupportedArgument`，且元数据采样、Host Read、Host Write 调用次数均为 0。

## 提交

- 生产代码：`69064df6ec7726026ff728148d43d219cad37904`
- 测试：`f5663273310196be24a9c6d2891ab7f2405e8f8a`

## 验收状态

本轮尚未取得可诊断的 Go 工具链执行结果。不得据此宣称 gofmt、定向测试、`go test ./...` 或 `go vet ./...` 通过。需要继续跟进 GitHub Actions；若 Runner 仍在无 steps/logs 的初始化阶段失败，应单独记录为 CI 基础设施问题，不将其归因为代码测试失败。

## 下一步

继续检查 Host ByRef 数组从 metadata preflight、Read snapshot、参数绑定、写回到失败回滚的完整链路，重点补齐 Host Read 与预检快照之间的声明身份一致性、数组整体替换后的元数据更新，以及多参数别名写回/回滚的组合测试。
