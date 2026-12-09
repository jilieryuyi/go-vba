# Development plan addendum — teardown dependency gates

Date: 2026-12-09

## P10-14 — cleanup dependency audit

- [x] Record resource ownership, dependency order, retry, callback-reentrancy, and error aggregation invariants.

## P10-15 — file and frame teardown dependency gates

- [x] Retain failed file streams and retry the exact stream.
- [x] Continue independent file closes and aggregate errors.
- [x] Gate dependent frame/Variant/LValue/Static/Environment cleanup on file close success.
- [x] Add deterministic file-close and frame-retention regression tests.
- [ ] Verify interaction with pending Host lease/enumerator/transaction cleanup.
- [ ] Verify reentrant cleanup callbacks that register new obligations.
- [ ] Run focused/full/race/vet/gofmt and Windows Automation validation.

## P10-16 — Static and parent Environment dependency gates

- [x] Preserve module/root/current Environment ancestors when a registered Static child fails cleanup.
- [x] Preserve ancestors of context-level Static environments when their cleanup fails.
- [x] Preserve parent chains when module Environment cleanup itself fails.
- [x] Continue cleanup in independent module branches when no new dependency is handed off.
- [x] Add failure-injection coverage for root -> module -> Static release ordering and retry.
- [ ] Add combined tests for multiple modules, shared Static aliases, and mixed independent failures.
- [ ] Verify interaction with pending Host callbacks and newly enqueued cleanup obligations.
- [ ] Run focused/full/race/vet/gofmt and Windows Automation validation.

## P10-17 — cleanup callback handoff audit

- [x] Centralize detection of context-owned cleanup obligations.
- [x] Refuse bulk Static reset while cleanup work is already pending.
- [x] Stop bulk Static reset when a Release callback hands off new cleanup work.
- [x] Defer remaining module/root teardown after a Static callback handoff.
- [x] Add regression coverage for retaining later Static scopes and parent environments.
- [x] Apply equivalent handoff protection to single-module Static reset.
- [x] Add single-module regression coverage for a successful Release that hands off cleanup work.
- [x] Add single-module coverage for failed Release plus callback handoff.
- [x] Add callback-handoff tests for Enumerator -> Host lease and Transaction -> Enumerator phase back-edges.
- [x] Add callback-handoff test for procedure Frame -> Host lease.
- [x] Add callback-handoff tests for Variant values and l-values.
- [x] Add explicit Clone retry-handle callback-handoff test using PendingObjectReferenceCleanup.Retry().
- [ ] Add context-level Static and module-variable callback handoff tests.
- [ ] Run focused/full/race/vet/gofmt and Windows Automation validation.

## P10-18 — explicit cleanup dependency tokens

- [x] Inventory queue execution order and identify later-phase callbacks that can enqueue earlier-phase obligations.
- [x] Enforce per-phase barriers after Clone, Variant, Frame, and LValue cleanup batches.
- [ ] Define explicit ownership/dependency tokens where a callback can outlive its source Environment.
- [ ] Replace conservative global phase barriers with precise dependency-aware scheduling where safe.
- [ ] Add invariant tests proving no dependent owner is released while a token remains outstanding.

- [x] Add LValue -> Frame back-edge regression to verify the final all-queue barrier.


## P10-18 continuation — module and context Static handoff regressions

- [x] Add module-variable Release -> Host lease handoff coverage; assert root storage remains alive until the transferred lease is drained.
- [x] Add context-level procedure Static Release -> Host lease handoff coverage; assert root storage remains alive and the context remains retryable.
- [ ] Define and implement explicit cleanup dependency token ownership and transfer semantics.
- [ ] Replace conservative global barriers only after token-aware scheduling has equivalent failure, retry, reentrancy, and independent-branch coverage.
- [ ] Run focused/full/race/vet/gofmt and Windows Automation validation.


## P10-18 continuation — explicit dependency token primitive

- [x] Add a concurrency-safe `CleanupDependencyRegistry` and pointer-based `CleanupDependencyToken` with unique IDs, owner inspection, ownership transfer, idempotent completion, pending counts, and prerequisite-owner queries.
- [x] Make token ID exhaustion sticky; issue MaxUint64 at most once and preserve all existing obligations without wrapping or reusing IDs.
- [x] Add tests for registration, unique identity, transfer without changing outstanding count, empty-owner rejection, idempotent completion, and concurrent transfer/completion convergence.
- [ ] Integrate token registration with actual Environment/Host cleanup ownership; queue entries must retain their token until the callback succeeds.
- [ ] Make teardown phase scheduling consult dependency tokens, preserving current conservative barriers as fallback.
- [ ] Add token-aware failure/retry and reentrant callback integration tests before removing any existing queue barrier.
- [ ] Run gofmt, focused tests, full suite, race, vet, and Windows Automation validation.


## P10-18 continuation — context external-cleanup token integration

- [x] Attach a dependency registry to each EvaluationContext.
- [x] Register stable tokens when Host lease, enumerator, and rejected-transaction cleanup callbacks are handed to the context.
- [x] Complete tokens only after the associated callback succeeds; failed callbacks retain the same token across Close retries.
- [x] Make the external-cleanup phase predicate consult token ownership, retaining queue-length checks as a compatibility/fail-safe guard.
- [x] Add Close retry tests proving Host lease tokens survive a failed release and complete exactly after a successful retry; cover enumerator/transaction registration.
- [ ] Extend token ownership to Environment cell, Static, frame, Variant, and l-value cleanup obligations.
- [ ] Replace phase barriers only after every dependent queue has token-backed ownership and equivalent regression coverage.
- [ ] Run gofmt, focused tests, full suite, race, vet, and Windows Automation validation.


## P10-18 continuation — Environment dependency ownership

- [x] Give each Environment close attempt a stable context-owned cleanup token, reused across retries.
- [x] Complete/remove the token only after `Environment.Close()` succeeds; preserve it when any owned cell, clone rollback, or l-value release fails.
- [x] Gate project/root Environment teardown on outstanding child-Environment tokens in addition to the existing ancestor-blocking barrier.
- [x] Add a regression test where a module cell Release fails once: its token remains outstanding, the root cell is not released, and the next Close retries the child before releasing the parent.
- [ ] Extend explicit dependency edges to Static/frame/Variant/l-value prerequisites and independent branches.
- [ ] Replace conservative ancestor/global barriers only after dependency graph coverage and race/reentrancy tests.
- [ ] Run gofmt, focused tests, full suite, race, vet, and Windows Automation validation.


## P10-18 continuation — Static Environment token reuse

- [x] Centralize Context-owned Environment closure in `closeTrackedEnvironment`; one Environment pointer maps to one stable token across every teardown entry point.
- [x] Route both module Static reset APIs through the tracked close helper, so a failed Static release retains the same token that Context.Close observes later.
- [x] Add a regression test asserting token retention after failed Static reset and completion/removal after retry.
- [ ] Add explicit typed edges for Frame → LValue and Variant → Host Lease; current Environment token is an ownership/liveness gate, not yet a complete dependency graph.
- [ ] Obtain actionable CI diagnostics. The failed run currently exposes no job step summaries or uploaded artifacts through the GitHub Actions API.


## P10-18 continuation — Procedure activation dependency tokens

- [x] Reuse the Context's stable Environment-token map for retained procedure activation frames, with a distinct `context:procedure-frame` owner.
- [x] Complete a frame token only after `closeProcedureActivation`/Environment release succeeds; failed and panicking releases retain the token for the next Close.
- [x] Add a frame-token prerequisite check before persistent LValue cleanup.
- [x] Extend the partial-batch regression test to assert exactly one pending frame token after a partial failure and zero after retry.
- [ ] Add explicit LValue snapshot tokens and Variant-to-Host-Lease edges; current phase barriers remain in place.


## P10-19 continuation — Clone rollback dependency tokens

- [x] Give Context-owned `PendingObjectReferenceCleanup` handles stable tokens under `context:clone-rollback`.
- [x] Deduplicate token registration by cleanup-handle identity while preserving the retry queue.
- [x] Complete/remove the token only after `Retry()` succeeds; failed retries retain the same token.
- [x] Include pending clone tokens in the Variant-phase and overall teardown barriers.
- [x] Extend Context clone rollback coverage to assert one pending token before retry and zero after successful retry.
- [ ] Continue with Variant and LValue snapshot ownership; keep existing phase barriers until their handoffs are tokenized.


## P10-20 continuation — Context Variant cleanup tokens

- [x] Replace Context's bare pending Variant values with tracked cleanup entries that retain both the exact Variant graph and its dependency token.
- [x] Register `context:variant` tokens when temporary Host Variant release fails.
- [x] Complete each token only after the corresponding release retry succeeds; preserve the same entry/token across failed retries.
- [x] Include pending Variant tokens in the Frame-phase and overall teardown barriers.
- [x] Add regression coverage for one failed release, token retention, successful Context.Close retry, and token completion.
- [ ] Tokenize Environment-owned LValue snapshots next; retain the Frame-before-LValue phase barrier until ownership handoff is explicit.


## P10-21 continuation — Context-owned LValue snapshot tokens

- [x] Represent fallback Context-owned LValue snapshots as tracked cleanup entries with stable tokens under `context:lvalue-snapshot`.
- [x] Register a token when a persistent snapshot cannot be attached to an active Environment.
- [x] Preserve the exact Variant graph and token through failed Close retries; complete only after object-reference release succeeds.
- [x] Include LValue tokens in the overall teardown obligation predicate and LValue-phase gate.
- [x] Add regression coverage for a transient Release failure followed by successful Context.Close retry.
- [ ] Extend token ownership into Environment-attached LValue batches. Their current Environment token already protects the containing scope; per-snapshot ownership handoff remains a separate follow-up.


## P10-22 — Cleanup dependency diagnostics

- [x] Expose a detached PendingOwners snapshot for diagnostics without leaking registry maps or token pointers.
- [x] Count only live obligations and preserve exact owner keys.
- [x] Add tests for grouped counts, caller mutation isolation, completed-token exclusion, and nil registries.
- [ ] Integrate owner snapshots into structured teardown diagnostics after the existing Close error contract is reviewed.


## P10-24：带 Owner 前置条件的原子 Token 转移

- [x] 新增 `CleanupDependencyToken.TransferFrom(expectedOwner, newOwner)`，在 Registry 锁内校验旧 Owner 并完成转移。
- [x] 增加 Owner 不匹配错误，拒绝过期回调覆盖新 Owner。
- [x] 覆盖正常转移、旧 Owner 拒绝、重复过期转移、并发竞争仅一个成功者。
- [ ] 将关键 Environment / Context 所有权交接点逐步迁移到条件转移 API，并验证完整 Close 重试链。


## P10-25：Environment Close 失败后的显式重试所有权

- [x] Environment 首次 Close 失败时，通过 `TransferFrom` 将 Environment 生命周期 Token 从 `context:environment` 转交给 `context:environment-retry`。
- [x] 后续 Close 只接受原始所有者或明确的 retry 所有者，拒绝意外 Owner 状态。
- [x] 将 retry Owner 纳入 Context 的未完成清理依赖判断，阻止父级资源提前关闭。
- [x] 增加失败转移、重试成功、Token 清零和依赖屏障测试。
- [x] 在嵌套 Static → Module → Project 的真实 Context.Close 路径验证失败后转入 retry Owner、父级保留及成功后 Token 清零。
- [x] 增加 procedure-frame 专属 Owner 的失败转移与重试成功测试，确保专属初始 Owner 不影响统一 Retry Owner。
- [x] 在独立 module Environment Release 失败测试中验证 Owner 转入 Retry、Project Root 保留、重试后 Token 清零。
- [x] 为 Environment 父子关系引入显式依赖边；后续逐步替代手工祖先屏障，并继续补充并发重入覆盖。


## P10-26：Environment 显式父子清理依赖边

- [x] `NewChildEnvironment` 在父级生命周期读锁保护下登记子 Environment 边。
- [x] 父级 `Environment.Close()` 在发布关闭状态前检查所有直接子边；任何子 Environment 尚未成功完成清理时，父级拒绝关闭并返回 `ErrEnvironmentCleanupPending`。
- [x] 子 Environment 只有在全部变量、Clone rollback 与 LValue 清理均成功后才发布 `closeComplete`，并从父级边集合中解除登记。
- [x] 增加直接调用 Environment API 的回归测试，覆盖子级首次 Release 失败、父级多次拒绝、子级重试成功及父级最终关闭。
- [x] 增加多层孙子节点与 sibling 独立分支测试，验证未完成分支阻止祖先而不阻止独立 sibling 完成。
- [x] 增加并发创建/关闭竞态测试（64 轮），覆盖子级先登记与父级先关闭两种合法结果。
- [x] 父级已关闭或正在关闭时拒绝新子级挂接，返回带有 `ErrEnvironmentParentClosed` 的失效子环境；该子环境不保留过期父指针。
- [ ] 在可运行 Go 工具链的 CI Runner 上执行 `go test -race ./internal/interpreter`；当前 Actions Runner 未启动，尚无 race 验证结果。
- [ ] 在依赖边覆盖充分后，逐步移除 Context.Close 中重复的手工祖先阻断逻辑。


## P10-27：显式报告子 Environment 创建失败

- [x] 新增 `NewChildEnvironmentChecked`，在父级生命周期读锁保护下原子检查并登记子节点；父级已关闭或正在关闭时返回 `ErrEnvironmentParentClosed`，不创建半初始化子节点。
- [x] 保留既有 `NewChildEnvironment` 非 error-returning 签名以兼容调用方；父级失效时返回 detached、expired Environment，所有声明入口统一传播父级失效错误。
- [x] 覆盖 Checked API、legacy API、普通/Typed/UDT 声明及关闭后的父级场景。
- [ ] 逐步将内部可传播 error 的创建路径迁移到 Checked API；保留必须兼容旧签名的外部调用入口。
- [ ] 在可运行 Go 工具链的 Runner 上执行 `go test -race ./internal/interpreter`。
