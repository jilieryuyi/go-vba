- [2026-12-27 ParamArray named fixed-argument continuation](docs/DEVELOPMENT_CONTINUATION_2026-12-27_PARAMARRAY.md) | Removes the stale blanket rejection, preserves ParamArray-specific errors, and records focused verification/handoff.
- [2026-12-25 native event TypeLib self-reference and Invoke lease regressions](docs/DEVELOPMENT_PLAN.md#2026-12-25--reconcile-native-event-typelib-self-reference-and-invoke-scope-lease-regressions) | TypeLib fix committed; Invoke lease and exact-once cleanup investigations remain open.
- [2026-12-22 latest Go test report reconciliation](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-22_LATEST_TEST_REPORT_RECONCILIATION.md) | Reconcile stale panic, CoClass fixture, Windows ABI, interpreter compile diagnostics, and the remaining Property Get reproduction gate.\n- [2026-12-22 Go test build and typelib provider-resolution repairs](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-22_GO_TEST_TYPELIB_REPAIRS.md) | Interpreter test syntax, Windows calling-convention switch, and CoClass identity/transitive-dependency regressions.\n- [2026-12-22 AIX/Solaris WAL lease ACL and durability audit](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-22_AIX_SOLARIS_ACL_DURABILITY_AUDIT.md) | Owner/mode versus extended-ACL trust boundary, AIX directory-sync capability, Solaris sync behavior, and remaining native-platform work.\n- [2026-12-22 Recovery Lease Release quarantine and durability continuation](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-22_RECOVERY_RELEASE_QUARANTINE.md)
- [2026-12-21 Event Sink partial first-allocation output rollback](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_EVENT_SINK_PARTIAL_ALLOCATION_OUTPUT.md)\n- [2026-12-21 native TypeLib metadata cleanup hardening](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_TYPELIB_CLEANUP_HARDENING.md)
- [2026-12-21 Linux staging publication CI repair](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_LINUX_STAGING_CI_REPAIR.md)
- [2026-12-21 Windows unsafe.Pointer diagnostic inventory](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_WINDOWS_UNSAFEPTR_INVENTORY.md)
- [2026-12-21 Windows Automation vet audit continuation](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_WINDOWS_AUTOMATION_VET_AUDIT.md)
> **WARNING**
>
> This project is under active development and testing and is experimental. Its APIs, behavior, and VBA compatibility may change at any time. It is not yet intended for production use. Use it at your own risk.

- [2026-12-21 main-branch CI compile repair and validation plan](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_CI_COMPILE_REPAIR.md)

- [2026-12-18 language protocol coverage plan update](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-18_LANGUAGE_PROTOCOL_COVERAGE.md)
- [Development continuation and validation boundary (2026-12-11 17:20 +08:00)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTINUATION_1720.md)
- [Successful native Automation event subscription lifecycle regression (2026-12-11)](docs/DEVELOPMENT_STATUS.md)
- [Receipt publication gate-close ambiguity retry (2026-12-11)](docs/DEVELOPMENT_STATUS.md)
- [Recovery Lease gate-close error propagation and platform-audit correction (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_RECOVERY_LEASE_GATE_CLOSE_ERRORS.md)
- [CI validation-stage isolation (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_VALIDATION_ISOLATION.md)
- [Unsubscribe reentry during an in-flight STA Invoke (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_INFLIGHT_INVOKE.md)
- [Event unsubscribe cleanup-panic retry regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_PANIC_RETRY.md)
- [Native event-source cleanup retry serialization (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_CLEANUP_RETRY_CONCURRENCY.md)
- [Event unsubscribe ByRef cleanup retry (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_UNSUBSCRIBE_BYREF_RETRY.md)
- [Real STA event callback and connection-point teardown (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_REAL_STA_EVENT_CALLBACK_LIFECYCLE.md)

- [Event Sink in-flight handler-error lifetime regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_HANDLER_ERROR.md)

- [Event Sink in-flight panic lifetime regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_INFLIGHT_PANIC.md)

- [COM event callback STA affinity (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_COM_EVENT_STA_AFFINITY.md)

- [External Event object-argument ownership and lifecycle regressions (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_OBJECT_ARGUMENT_OWNERSHIP.md)

- [External Event object-argument ownership (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_OBJECT_ARGUMENT_OWNERSHIP.md)

## Latest CI evidence

- [GitHub Actions runner evidence 鈥?run 22704 (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_RUNNER_EVIDENCE_22704.md) | Both Go 1.23 jobs failed without exposed steps or job logs; no source-level test result or validation pass can be claimed.

# GoVBA

- [Apartment-bound failed Advise cleanup retry and CI evidence (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_MTA_ADVISE_CLEANUP_RETRY.md)

**GoVBA** is an independent VBA language implementation written in Go. It provides a maintainable VBA front end, interpreter, runtime, and host-integration boundary without depending on Microsoft Office internals.

The project is developed from the language specification upward. It is not a macro recorder, a VBA-to-Go transpiler, or a wrapper around Microsoft Office.

- [2026-12-14 main-branch development plan refresh](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-14_MAIN_BRANCH_PLAN.md) | Current priorities, validation boundary, and execution order.\n- [2026-12-14 session handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-14_MAIN_BRANCH_PLAN.md) | Next main-branch continuation steps.\n\n## Development process

The development workflow, progress-reporting rules, and compatibility evidence policy are documented in [`docs/DEVELOPMENT_RULES.md`](docs/DEVELOPMENT_RULES.md). Current implementation status and the task plan are maintained in [`docs/DEVELOPMENT_STATUS.md`](docs/DEVELOPMENT_STATUS.md) and [`docs/DEVELOPMENT_PLAN.md`](docs/DEVELOPMENT_PLAN.md), with dated status addenda linked below. The latest cross-session handoff is recorded in [`docs/SESSION_HANDOFF.md`](docs/SESSION_HANDOFF.md), with focused handoffs for active workstreams.

## Recent development notes

- [2026-12-21 owned Automation reference transaction cleanup-order audit](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-21_OWNED_REFERENCE_TRANSACTION_CLEANUP_AUDIT.md) | Begin/Stage/Commit/Rollback cleanup ownership and CI evidence boundary.

- [Foreign COM event sink lease release regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_FOREIGN_LEASE.md)



- [Concurrent Environment.Close serialization regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ENVIRONMENT_CONCURRENT_CLOSE.md)
- [Concurrent Context.Close serialization regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONCURRENT_CLOSE.md)

- [Context.Close final cleanup dependency gate (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CONTEXT_CLOSE_FINAL_GATE.md)

- [Cleanup event sequence exhaustion boundary (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SEQUENCE_BOUNDARY.md)

- [Cleanup event-history validation and ownership model (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_EVENT_VALIDATION.md)

- [Cleanup dependency ownership handoff races (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_OWNERSHIP_RACES.md)

- [Dense cleanup dependency traversal frontier (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_DENSE_CLEANUP_FRONTIER.md)

- [Cleanup dependency graph cycle validation (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_GRAPH_VALIDATION.md)

## Recent development notes

- [Cleanup dependency index invariants and sparse graph coverage (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CLEANUP_INDEX_BUCKETS.md)

- [One-sided cleanup dependency index regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ONE_SIDED_DEPENDENCY_INDEX.md)

- [Reentrant Context.Close callback ownership regression (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_REENTRANT_CLOSE.md)

- [Reentrant cleanup queue handoff coverage (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_REENTRANT_QUEUE_HANDOFF.md)

- [Cross-queue handoff under reentrant Close (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CROSS_QUEUE_REENTRANT_CLOSE.md)

- [Stale cleanup queue completion fix (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STALE_CLEANUP_COMPLETION.md)

- [Variant and LValue stale completion handling (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_VARIANT_LVALUE_STALE_COMPLETION.md)

- [Environment indexed LValue stale completion handling (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ENVIRONMENT_LVALUE_STALE_COMPLETION.md)

- [Environment Clone Rollback stale-handle handling (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ENVIRONMENT_CLONE_ROLLBACK.md)
- [Environment Clone Rollback concurrent retry race (2026-12-11)](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ENVIRONMENT_CLONE_RETRY_RACE.md)

## Project scope

- VBA source loading and project/module representation
- Lexical analysis, parsing, and syntax diagnostics
- Semantic analysis and name resolution
- Tree-walk interpretation
- VBA-compatible values, coercion, variables, arrays, procedures, classes, and error handling
- A host adapter boundary for external object models
- Compatibility tests and documented implementation status

**Out of scope for the language core:** reimplementing Excel, Word, PowerPoint, or the existing Go-based Office document engine. Those capabilities belong behind host adapters.

## Current status

- Overall phase: **P10 鈥?Host Adapter transaction safety and VBA error-handling compatibility (in progress)**
- Go module and project foundation: **initialized**
- Lexer: **initial subset implemented; coverage remains incomplete**
- AST: **foundational node model implemented**
- Expression parser: **initial Pratt parser subset implemented**
- Statement parser: **initial subset implemented** (assignments, expression statements, If blocks, Select Case, With...End With, While...Wend, For/For Each and Do...Loop constructs, labels, GoTo, Exit, RaiseEvent, ReDim, ReDim Preserve, and Erase statements)
- Procedure declarations: **initial subset implemented** (Sub, Function, Property Get/Let/Set, parameter modifiers, and return types)
- Module parser: **initial subset implemented** (Option statements, module variables/constants, arrays, Enum, user-defined Type, Attribute, Declare Function/Sub and Event declarations, and procedure integration)
- Semantic analyzer: **initial implementation in progress** (project/module/procedure scopes, declaration indexing, identifier reference collection, and module visibility resolution with VBA default access levels, Friend/Private/Public class-instance member visibility, Friend/constant modifier diagnostics, Property accessor visibility consistency (SEM010), and Option Private Module recognition (SEM011), plus per-module Option Explicit/Compare/Base/Private Module analysis, a project-level Option Explicit diagnostic pass, and a conservative built-in name catalog, and an initial loaded-project reference resolver (ordered unqualified imports are integrated into project analysis; qualified AST chains are checked and produce SEM012/SEM013 source diagnostics; unqualified and qualified reference ambiguity now produce SEM013 source diagnostics))
- Interpreter: **initial tree-walk execution implemented** (expression evaluation; scalar Dim/Const; assignments; block If; Select Case; For...Next; Do...Loop; While...Wend; For Each over Variant arrays; same-list GoTo labels; On Error Resume Next/GoTo 0/GoTo label; Resume Next; and process-local and module-level fixed/dynamic arrays with multidimensional bounds, ReDim, restricted ReDim Preserve, Erase, and Array/LBound/UBound. Module registration creates isolated module variable/constant environments and binds procedures to their owning module's environment and Option settings; ExecuteModule provides an explicit module execution entry. Named modules support ModuleName.Procedure calls, same-named procedures in different modules, ambiguity errors for unresolved unqualified duplicates, and Private procedure enforcement. Qualified module access supports Public variables, constants, and multidimensional arrays. Unique Public/Global module variables are also resolvable by unqualified names across registered modules; local/current-module declarations take precedence, duplicate public names return an ambiguity error, and Private members remain module-scoped. Public dynamic arrays support cross-module element access, ReDim/Erase, and ByRef element write-back. Sub/Function execution has isolated call frames, ByVal/ByRef, Optional defaults, named arguments, ParamArray, Missing, no-parentheses call statements, and procedure-local Static storage. Static variables persist per module procedure or per Class Module instance; Static Sub/Function also preserve their Dim locals, while parameters and Function result variables remain call-local. Class Modules support New ClassName, instance-isolated scalar and fixed/dynamic multidimensional array fields, Property Get/Let/Set including indexed setters, Class_Initialize, explicit ReleaseObject/Class_Terminate, class-typed fields, Me, runtime Private member enforcement, class method Optional/named/ParamArray binding, ByRef write-back for variables/properties/indexed properties/multidimensional array elements, and explicit default-member dispatch through VB_UserMemId=0. Class events support RaiseEvent, host SubscribeEvent, and initial Class Module WithEvents binding via field_event handler Sub names; subscriptions are canceled on reassignment, Set Nothing, failed initialization, and explicit object release. New class instances inherit only the project root environment, not the creator procedure frame. Lifecycle release remains explicit; COM reference counting/automatic destruction and Office/COM event bridges are not implemented. Remaining work includes module-level Property and UDT/Enum member qualification, cross-project module-variable imports/exports, project-reference resolution and Option Private Module cross-project export filtering, full VBA array/SAFEARRAY semantics, complete implicit default-member coercion, full module-reset/Static As New lifetime semantics, Resume retry semantics, and Err.)
- VBA runtime: **initial tagged Variant value model implemented** (special values, scalar subtype tags, bounded Decimal value storage (96-bit coefficient and scale-28 normalization), opaque host object references, defensive copies for Array/UDT; initial explicit numeric/string/Boolean coercion primitives and a bounded OLE Automation Date/CDate subset are implemented; locale-aware conversions and expression execution remain unimplemented)
- Standard library: **initial built-in object factories and functions implemented** (Collection, Scripting.Dictionary, type/conversion/string/math/date functions, FileLen/FileDateTime/GetAttr/CurDir, capability-backed Dir enumeration, and file-handle queries (FreeFile/EOF/LOF/Loc/Seek); locale-sensitive behavior, file statement syntax, and broader filesystem operations remain incomplete)

- Host adapter: **transactional ByRef integration is under active hardening** (scalar/array versioned snapshots, compare-and-write, alias identity, lease coordination, rollback, panic containment, and aggregated cleanup errors have initial implementation and regression coverage); Office-specific adapters, enumerators, Office/COM event connections, and capability policy remain unimplemented
- Variant runtime: **initial arithmetic, comparison, logical, object-identity, and binary dispatch subset implemented** (`Add`, `Sub`, `Mul`, `Div`, `IDiv`, `Mod`, `Power`, `Concat`, relational comparisons, `And`/`Or`/`Xor`/`Eqv`/`Imp`/`Not`, `Is`, and `EvalBinary`). The interpreter evaluator consumes this subset and applies module `Option Compare Binary/Text`; complete VBA coercion and Null semantics remain pending.
- Latest verified CI: run `46570515636` passed `gofmt`, `go test ./...`, and `go vet ./...` for host-backed VBA file stream primitives (file-number allocation, Input/Output/Append, line reads, EOF/LOF/Loc/Seek) and timezone-neutral Date arithmetic.

The authoritative progress record is [`docs/DEVELOPMENT_STATUS.md`](docs/DEVELOPMENT_STATUS.md). Nested `Resume Next` continuation is implemented for covered block paths; exact nested-statement retry for plain `Resume` remains an explicit compatibility gap. Recent Go 1.23 Actions runs have failed without job steps or downloadable logs, so recent changes must not be described as test-verified until a usable runner completes the suite. See [`docs/DEVELOPMENT_PLAN.md`](docs/DEVELOPMENT_PLAN.md), [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md), and [`docs/ROADMAP.md`](docs/ROADMAP.md).


| [Root-relative Recovery Gate cross-process regression](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_ROOT_RELATIVE_GATE_PROCESS.md) | Cross-process contention coverage for the captured-root acquisition path |

## Engineering principles

1. Treat VBA behavior, not superficial syntax similarity, as the compatibility target.
2. Keep language semantics independent from Office-specific object models.
3. Prefer explicit runtime representations over loosely typed shortcuts.
4. Make compatibility claims only when backed by executable tests and reference behavior.
5. Record design decisions, implementation status, and known limitations in the repository.
6. Build a readable, testable tree-walk interpreter before considering performance-oriented execution strategies.

## Development

The Go module path is `github.com/jilieryuyi/go-vba`. See the development plan for work packages and acceptance criteria.

## Documentation

- [Host atomic mutation adapter contract](docs/HOST_ATOMIC_MUTATION_ADAPTER_CONTRACT.md) | Database transaction requirements, idempotency, fencing, crash recovery, and Office/COM boundaries.
- [Atomic fixture rollback semantics](docs/DEVLOG_2026-12-10_ATOMIC_FIXTURE_ROLLBACK_SEMANTICS.md) | Ensure rejected Host mutations do not partially advance fencing high-water metadata.
- [Atomic bridge lease recovery integration](docs/DEVLOG_2026-12-10_ATOMIC_BRIDGE_LEASE_INTEGRATION.md) | Lease-compatible bridge wiring and recovery after an ambiguous Host commit.

- [Atomic fenced Host adapter conformance](docs/DEVLOG_2026-12-10_ATOMIC_HOST_ADAPTER_CONFORMANCE.md) | Model same-key replay, key-content conflicts, fencing rejection, and concurrent retries at one Host commit boundary.

- [Atomic fenced adapter boundary validation](docs/DEVLOG_2026-12-10_ATOMIC_ADAPTER_BOUNDARY_VALIDATION.md) | Validate context, request, mutation and observed state at the Host bridge boundary.

- [Explicit idempotency key at the fenced Host mutation boundary](docs/DEVLOG_2026-12-10_ATOMIC_FENCED_MUTATION_ADAPTER.md) | Pass stable mutation keys and fencing epochs into the Host's atomic mutation/receipt transaction.

- [Durable staging recovery publisher adapter](host_argument_transaction_staging_recovery_publisher.go) | Reload staged bytes by stable operation identity and delegate idempotent Host apply to the adapter.

| [ByRef storage mutation inventory](docs/BYREF_STORAGE_MUTATION_INVENTORY.md) | Confirmed variable, proxy, array, class ByRef, and cleanup mutation paths before synchronization design |

| [ByRef write preflight status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_BYREF_WRITE_PREFLIGHT.md) | Reject known non-writable destinations before publishing ByRef results |
| [Environment l-value dependency gate status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_ENVIRONMENT_LVALUE_DEPENDENCY_GATE.md) | Keep dependent Environment graphs alive while l-value cleanup tokens remain pending |
| [Environment l-value dependency gate plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_ENVIRONMENT_LVALUE_DEPENDENCY_GATE.md) | Remaining module/static/nested Environment regression and validation work |
| [Nested Environment l-value status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_NESTED_ENVIRONMENT_LVALUE.md) | Regression coverage for active child scopes and lexical parents during retryable teardown |
| [Nested Environment l-value plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_NESTED_ENVIRONMENT_LVALUE.md) | Remaining Module/Static scope and callback-enqueued cleanup coverage |
| [Module and Static Environment l-value status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_MODULE_STATIC_LVALUE.md) | Regression coverage for module variables and procedure Static scope retention |
| [Module and Static Environment l-value plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_MODULE_STATIC_LVALUE.md) | Callback-reentrancy and full validation follow-up |
| [Callback-enqueued Environment cleanup status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CALLBACK_ENQUEUED_ENVIRONMENT_CLEANUP.md) | Reentrant Release callbacks, pending-work propagation, and retry coverage |
| [Callback-enqueued Environment cleanup plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_CALLBACK_ENQUEUED_ENVIRONMENT_CLEANUP.md) | Remaining callback ownership audit and validation tasks |
| [Callback-enqueued variable cleanup status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CALLBACK_VARIABLE_CLEANUP.md) | Variable-owned object and clone cleanup reentrancy coverage |
| [Callback-enqueued variable cleanup plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_CALLBACK_VARIABLE_CLEANUP.md) | Module/Static coverage and clone rollback audit |
| [Module/Static reentrancy status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_MODULE_STATIC_REENTRANCY.md) | Context-level clone rollback and Module/Static callback cleanup tests |
| [Module/Static reentrancy plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_MODULE_STATIC_REENTRANCY.md) | Shared Environment aliases and class termination lifecycle audit |
| [Static alias handoff status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_STATIC_ALIAS_HANDOFF.md) | Shared Static Environment alias cleanup and Class_Terminate reset boundary |
| [Static alias handoff plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_STATIC_ALIAS_HANDOFF.md) | Cross-registry aliases and mixed cleanup failure coverage |
| [Cross-registry Static alias status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CROSS_REGISTRY_STATIC_ALIASES.md) | Module and context-level Procedure Static alias cleanup |
| [Cross-registry Static alias plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_CROSS_REGISTRY_STATIC_ALIASES.md) | Context.Close ordering and mixed cleanup outcomes |
| [Context.Close Static failure status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CONTEXT_CLOSE_STATIC_FAILURES.md) | Retry boundaries and mixed Static cleanup outcomes |
| [Context.Close Static failure plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_CONTEXT_CLOSE_STATIC_FAILURES.md) | Multi-module partial progress after a later failure |
| [Multi-module Static progress status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_MULTI_MODULE_STATIC_PROGRESS.md) | Successful earlier cleanup retained across later failure |
| [Multi-module Static progress plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_MULTI_MODULE_STATIC_PROGRESS.md) | CI diagnostics and lifecycle verification |
| [ByRef write preflight plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_BYREF_WRITE_PREFLIGHT.md) | Remaining validation and shared-storage work |

| [Environment Automation write-back status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_ENVIRONMENT_AUTOMATION_WRITEBACK.md) | Real Environment variable through Automation ByRef staging and write-back |
| [Environment Automation write-back plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_ENVIRONMENT_AUTOMATION_WRITEBACK.md) | Alias and typed-failure coverage before shared storage synchronization |

| [Environment dispatch integration status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_ENVIRONMENT_DISPATCH_INTEGRATION.md) | Verify interpreter variable references reach external dispatch requests |
| [Environment dispatch integration plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_ENVIRONMENT_DISPATCH_INTEGRATION.md) | Remaining end-to-end dispatch and lifecycle tests |

| [Interpreter dispatch-reference status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_INTERPRETER_DISPATCH_REFERENCE.md) | Bridge interpreter variable cells into host-neutral ByRef dispatch |
| [Interpreter dispatch-reference plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_INTERPRETER_DISPATCH_REFERENCE.md) | Remaining concurrency and native-adapter integration work |

| [Snapshot-only ByRef status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_SNAPSHOT_ONLY_BYREF.md) | Atomic snapshot revision support without a duplicate version callback |
| [Snapshot-only ByRef plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_SNAPSHOT_ONLY_BYREF.md) | Remaining regression and production adapter work |

| [Locked ByRef revision status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_LOCKED_BYREF_REVISION.md) | Runtime revision check under exclusive write lease |
| [Locked ByRef revision plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_LOCKED_BYREF_REVISION.md) | Regression coverage and production adapter inventory |

| [DispatchReference write-lease adapter contract](docs/DISPATCH_REFERENCE_WRITE_LEASE_ADAPTER_CONTRACT.md) | Production caller-storage lease requirements and COM apartment boundary |
| [DispatchReference lease status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_DISPATCH_REFERENCE_LEASE.md) | Current evidence boundary and next adapter inventory |
| [DispatchReference lease plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_DISPATCH_REFERENCE_LEASE.md) | P10-3 production adapter integration acceptance criteria |

| [Pre-effect recovery and terminal Conflict policy](docs/DEVLOG_2026-12-08_PRE_EFFECT_RECOVERY_AND_TERMINAL_CONFLICT.md) | Restart recovery before Host apply and fail-closed Conflict semantics |

| [Host-effect receipt reopen recovery](docs/DEVLOG_2026-12-08_HOST_EFFECT_RECEIPT_REOPEN_RECOVERY.md) | Crash after Host apply and before durable Applied receipt |

| [Receipt handoff race convergence](docs/DEVLOG_2026-12-08_RECEIPT_HANDOFF_RACE_CONVERGENCE.md) | Recovery convergence when stale Applying metadata races lease handoff |

| [Mutation and receipt handoff fencing](docs/DEVLOG_2026-12-08_MUTATION_RECEIPT_HANDOFF_FENCING.md) | Delayed Host mutation and receipt rejection after owner handoff |

| [Fenced Host adapter contract](docs/DEVLOG_2026-12-08_FENCED_ADAPTER_CONTRACT.md) | Lease-backed Host writes without an unfenced ApplyMutation requirement |

| [Host-boundary recovery fencing](docs/DEVLOG_2026-12-08_HOST_BOUNDARY_FENCING.md) | Pass lease token and epoch to the Host mutation boundary |

| [WAL recovery owner handoff](docs/DEVLOG_2026-12-08_WAL_RECOVERY_OWNER_HANDOFF.md) | Cross-handle epoch handoff and delayed stale-worker rejection |

| [Lease-fenced commit recovery](docs/DEVLOG_2026-12-08_LEASE_FENCED_RECOVERY.md) | Lease acquisition, fencing epoch publication, and guarded recovery transitions |

| [Fencing epoch publication contract](docs/DEVLOG_2026-12-08_FENCING_EPOCH_PUBLICATION.md) | Monotonic epoch publication and exact published-owner validation across registry implementations |

| [Array preflight early-exit ownership](docs/DEVLOG_2026-12-08_ARRAY_PREFLIGHT_EARLY_EXIT_OWNERSHIP.md) | Regression matrix for later-invalid and duplicate multi-target ReDim/Erase cleanup exits |

| Document | Purpose |
|---|---|
| [Optional ByRef accessor error unwinding](docs/DEVLOG_2026-12-08_OPTIONAL_BYREF_ACCESSOR_NESTED_ERROR.md) | Property Get/Let/Set nested Optional ByRef mutation, error propagation, and storage-boundary regressions |
| [Optional ByRef test import correction](docs/DEVLOG_2026-12-08_OPTIONAL_BYREF_IMPORT_FIX.md) | Remove a duplicate runtime import that blocked compilation of the Optional ByRef test package |
| [Batch manifest integrity and progress lookup](docs/DEVLOG_2026-12-08_BATCH_MANIFEST_PROGRESS.md) | Versioned checksummed immutable mutation manifests and read-only batch progress classification |
| [Development plan](docs/DEVELOPMENT_PLAN.md) | Work packages, task IDs, dependencies, acceptance criteria |
| [On Error automatic Err.Clear](docs/DEVLOG_2026-12-08_ON_ERROR_AUTOMATIC_ERR_CLEAR.md) | Verify Err properties clear on each On Error form |
| [Close retry after successful Commit](docs/DEVLOG_2026-12-08_CLOSE_RETRY_SUCCESSFUL_COMMIT.md) | Preserve committed transaction outcome when adapter Close panics and is retried |
| [Host transaction array/concurrency contracts](docs/DEVLOG_2026-12-08_ARRAY_CONCURRENCY_CONTRACTS.md) | Test array value+metadata atomicity, snapshot isolation, mixed writes, and concurrent Commit conflicts |
| [Partial Begin Close panic](docs/DEVLOG_2026-12-08_PARTIAL_BEGIN_CLOSE_PANIC.md) | Retain partially initialized transaction handles when Close panics and retry cleanup during context teardown |
| [Recoverable BeginOperation cleanup](docs/DEVLOG_2026-12-08_RECOVERABLE_BEGIN_OPERATION_CLEANUP.md) | Verify partial transaction handle ownership and adapter cleanup after BeginOperation panic |
| [Operation reservation contract](docs/DEVLOG_2026-12-08_OPERATION_RESERVATION_CONTRACT.md) | Specify durable OperationID reservation, duplicate rejection, fingerprint binding, and unknown outcomes |
| [Operation status lookup](docs/DEVLOG_2026-12-08_OPERATION_STATUS_LOOKUP.md) | Add read-only recovery lookup for reserved, completed, aborted, and unknown operations |
| [Typed operation recovery lookup](docs/DEVLOG_2026-12-08_TYPED_OPERATION_RECOVERY_LOOKUP.md) | Use a typed lookup request and stable not-found/fingerprint-mismatch errors |
| [Runtime recovery bridge](docs/DEVLOG_2026-12-08_RUNTIME_RECOVERY_BRIDGE.md) | Connect the public durable operation resolver to Runtime status lookup |
| [Read-only recovery lookup](docs/DEVLOG_2026-12-08_READ_ONLY_RECOVERY_LOOKUP.md) | Separate side-effect-free status observation from CommitDecided reconciliation |
| [Registry status lookup](docs/DEVLOG_2026-12-08_REGISTRY_STATUS_LOOKUP.md) | Adapt the registry's read-only Get operation to the recovery lookup capability |
| [Host transaction adapter conformance](docs/HOST_TRANSACTION_CONFORMANCE.md) | Public Runtime adapter contract and validation requirements |
| [Complete Err metadata reset assertions](docs/DEVLOG_2026-12-08_ON_ERROR_COMPLETE_ERR_METADATA_RESET.md) | Verify HelpFile and HelpContext are also reset by each On Error form |
| [Err.Erl nested procedure propagation](docs/DEVLOG_2026-12-08_ERR_ERL_NESTED_PROCEDURE_PROPAGATION.md) | Preserve the original failing callee line at a caller handler |
| [Err.Source project identity fallback](docs/DEVLOG_2026-12-08_ERR_SOURCE_PROJECT_IDENTITY_FALLBACK.md) | Distinguish omitted Source from explicit empty Source |
| [Caller recovers nested callee error across Host transaction](docs/DEVLOG_2026-12-08_HOST_NESTED_CALLEE_ERROR_CALLER_RECOVERY.md) | Verify nested VBA error propagation, Resume Next, and transactional ByRef Commit |
| [Error raised inside nested callee handler](docs/DEVLOG_2026-12-08_HOST_NESTED_HANDLER_ERROR_PROPAGATION.md) | Verify second error escapes active callee handler to caller and preserves Host transaction semantics |
| [Unhandled nested handler error rollback](docs/DEVLOG_2026-12-08_UNHANDLED_NESTED_HANDLER_ROLLBACK.md) | Verify an unhandled second error escapes the call and rolls back Host-backed ByRef state |
| [Resume retry within Host transaction](docs/DEVLOG_2026-12-08_HOST_RESUME_RETRY_TRANSACTION.md) | Verify Resume retries only the failed statement without replaying earlier ByRef writes |
| [Resume Next and Resume label Host transactions](docs/DEVLOG_2026-12-08_HOST_RESUME_NEXT_LABEL_TRANSACTION.md) | Verify skip and label-transfer recovery preserve earlier Host ByRef writes and commit correctly |
| [Nested Callee Resume isolation](docs/DEVLOG_2026-12-08_NESTED_CALLEE_RESUME_ISOLATION.md) | Verify Callee Resume retries locally while Caller handler and continuation remain independent |
| [Nested Resume Next and label isolation](docs/DEVLOG_2026-12-08_NESTED_RESUME_NEXT_LABEL_ISOLATION.md) | Verify nested skip/label recovery leaves the Caller error handler active |
| [Three-level error recovery](docs/DEVLOG_2026-12-08_THREE_LEVEL_ERROR_RECOVERY.md) | Verify Root/Middle/Leaf handler ownership and Host transaction commit behavior |
| [Three-level unhandled rollback](docs/DEVLOG_2026-12-08_THREE_LEVEL_UNHANDLED_ROLLBACK.md) | Verify unhandled Leaf errors unwind and restore Host ByRef state |
| [Host Commit after GoTo handler recovery](docs/DEVLOG_2026-12-08_HOST_GOTO_HANDLER_SUCCESSFUL_COMMIT.md) | Commit ByRef after VBA handles a runtime error |
| [Host Commit failure outside VBA handler](docs/DEVLOG_2026-12-08_HOST_COMMIT_FAILURE_OUTSIDE_VBA_HANDLER.md) | Keep post-procedure Host Commit errors visible |
| [Host Rollback + Close panic aggregation](docs/DEVLOG_2026-12-08_HOST_ROLLBACK_CLOSE_PANIC_AGGREGATION_E2E.md) | Preserve VBA and adapter cleanup failures at invocation boundary |
| [Host Stage panic / rollback](docs/DEVLOG_2026-12-08_HOST_STAGE_PANIC_ROLLBACK_E2E.md) | End-to-end Host ByRef Stage panic and safe rollback |
| [Host Commit panic / unknown outcome](docs/DEVLOG_2026-12-08_HOST_COMMIT_PANIC_UNKNOWN_OUTCOME_E2E.md) | End-to-end Host ByRef invocation and uncertain publication semantics |
| [StageBatch panic re-entry](docs/DEVLOG_2026-12-08_STAGEBATCH_REENTRANT_CLEANUP_PANIC.md) | Panic-safe deferred cleanup when StageBatch is re-entered from Release callbacks |
| [Reentrant owner cleanup retry](docs/DEVLOG_2026-12-08_REENTRANT_OWNER_FAILURE_RETRY.md) | Retain and retry owners registered reentrantly after Close when multiple Release attempts fail |
| [Reentrant cleanup error aggregation](docs/DEVLOG_2026-12-08_REENTRANT_CLEANUP_ERROR_AGGREGATION.md) | Preserve active and reentrant Release failures in one cleanup result and verify retry identity |
| [Mixed IUnknown/IDispatch commit cleanup](docs/DEVLOG_2026-12-08_MIXED_DISPATCH_UNKNOWN_COMMIT_CLEANUP.md) | Verify independent Release failures, committed publication, and retry across VT_UNKNOWN and VT_DISPATCH cells |
| [Dispatch ByRef borrowed-object cleanup](docs/DEVLOG_2026-12-08_DISPATCH_BYREF_BORROWED_OBJECT_CLEANUP.md) | Prevent preparation rollback from releasing caller-owned VT_DISPATCH objects exposed through borrowed snapshots |
| [Conversion panic diagnostics](docs/DEVLOG_2026-12-08_CONVERSION_PANIC_DIAGNOSTICS.md) | Prevent hostile panic-payload Stringer methods from causing a secondary panic while formatting conversion errors |
| [Reference-cell borrowed-object contract](docs/DEVLOG_2026-12-08_REFERENCE_CELL_BORROWED_OBJECT_CONTRACT.md) | Distinguish structural snapshots from independently owned COM references in ordinary ByRef cells |
| [Native ByRef callback panic containment](docs/DEVLOG_2026-12-08_NATIVE_BYREF_CALLBACK_PANIC_CONTAINMENT.md) | Keep host Read/Write callback panics inside Windows native DISPPARAMS preparation and writeback boundaries |
| [External native ByRef cell panic containment](docs/DEVLOG_2026-12-08_EXTERNAL_NATIVE_BYREF_CELL_PANIC_CONTAINMENT.md) | Guard custom AutomationReference writes while publishing decoded native ByRef results |
| [Direct native ByRef writeback panic containment](docs/DEVLOG_2026-12-08_DIRECT_NATIVE_BYREF_WRITEBACK_PANIC_CONTAINMENT.md) | Guard callbacks installed directly through SetWriteback in single and batch native synchronization |
| [Reentrant cleanup status addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-08_REENTRANT_OWNER_FAILURE_RETRY.md) | Regression coverage, verification status, and remaining validation |
| [Reentrant cleanup plan addendum](docs/DEVELOPMENT_PLAN_ADDENDUM_REENTRANT_OWNER_FAILURE_RETRY.md) | P10-RC-04 scope and acceptance criteria |
| [Native TypeLib acquisition](docs/DEVLOG_2026-12-07_NATIVE_TYPELIB_ACQUISITION.md) | Load registered OLE Automation type libraries and manage ITypeLib/ITypeInfo references |
| [Native ITypeInfo metadata](docs/DEVLOG_2026-12-07_NATIVE_TYPEINFO_TYPEATTR.md) | Read TYPEATTR and type-level documentation with COM-safe cleanup |
| [Native FUNCDESC and parameters](docs/DEVLOG_2026-12-07_NATIVE_FUNCDESC_PARAMETERS.md) | Enumerate native functions, parameter flags and supported scalar defaults |
| [Native VARDESC and library snapshot](docs/DEVLOG_2026-12-07_NATIVE_VARDESC_LIBRARY_SNAPSHOT.md) | Import native variables, constants and assemble a validated portable TypeLib library |
| [Native recursive TYPEDESC and references](docs/DEVLOG_2026-12-07_NATIVE_TYPEDESC_REFERENCES.md) | Resolve pointers, arrays, user-defined types and external TypeLib identities |
| [EXCEPINFO allocation boundaries](docs/DEVLOG_2026-12-07_EXCEPINFO_ALLOCATION_BOUNDARIES.md) | Exercise rollback when each staged COM error BSTR allocation fails |
| [Atomic EXCEPINFO BSTR rollback](docs/DEVLOG_2026-12-07_EXCEPINFO_ATOMIC_BSTR_ROLLBACK.md) | Stage COM error BSTRs atomically and release partial allocations on failure |
| [Typed COM event exception metadata](docs/DEVLOG_2026-12-07_TYPED_EVENT_EXCEPTION_METADATA.md) | Verify WCode, SCODE, HelpContext and COM-owned Description/Source/HelpFile BSTRs |
| [EXCEPINFO BSTR ownership regression](docs/DEVLOG_2026-12-07_EXCEPINFO_BSTR_OWNERSHIP_TEST.md) | Verify callback error descriptions are transferred as COM-owned EXCEPINFO BSTRs and released by the caller |
| [Automation EXCEPINFO to VBA Err](docs/DEVLOG_2026-12-07_EXCEPINFO_ERR_MAPPING.md) | Preserve COM exception metadata, HRESULT precedence, and raw puArgErr across the host boundary |
| [Native EXCEPINFO integration](docs/DEVLOG_2026-12-07_NATIVE_EXCEPINFO_INTEGRATION.md) | Connect Windows IDispatch::Invoke and outgoing event errors to structured VBA Err metadata |
| [WithEvents Err handoff](docs/DEVLOG_2026-12-07_WITH_EVENTS_ERR_HANDOFF.md) | Preserve callback failures in the interpreter's Err state while returning the original error to COM |
| [Typed Automation event errors](docs/DEVLOG_2026-12-07_TYPED_AUTOMATION_EVENT_ERROR.md) | Verify typed EXCEPINFO errors survive WithEvents callbacks and populate VBA Err |
| [WithEvents binding failures](docs/DEVLOG_2026-12-07_WITH_EVENTS_BINDING_FAILURE.md) | Cover event argument conversion failures, Err state, and suppression of ByRef write-back |
| [Event binding validation](docs/DEVLOG_2026-12-07_EVENT_BINDING_VALIDATION.md) | Cover named DISPID rejection and COM positional-argument normalization at the event boundary |
| [TypeLib event parameter DISPIDs](docs/DEVLOG_2026-12-07_TYPELIB_EVENT_PARAMETER_DISPIDS.md) | Record Microsoft's zero-based parameter DISPID rule and reject ambiguous event metadata |
| [Multiple inherited event sources](docs/DEVLOG_2026-12-07_MULTIPLE_INHERITED_EVENT_SOURCES.md) | Verify multiple outgoing source interfaces, inherited events, and optional defaults |
| [Missing optional TypeLib defaults](docs/DEVLOG_2026-12-07_MISSING_OPTIONAL_TYPELIB_DEFAULTS.md) | Preserve `VT_ERROR / DISP_E_PARAMNOTFOUND` as VBA Missing instead of Empty |
| [Extended TypeLib defaults](docs/DEVLOG_2026-12-07_EXTENDED_TYPELIB_DEFAULTS.md) | Preserve Currency, Decimal, Date, nested Variant, and FOPT-only metadata |
| [Pointer-backed TypeLib defaults](docs/DEVLOG_2026-12-07_POINTER_TYPELIB_DEFAULTS.md) | Accept cloned AutomationValue pointers and reject nil or ByRef defaults |
| [Automation panic payload preservation](docs/DEVLOG_2026-12-08_AUTOMATION_PANIC_PAYLOAD_PRESERVATION.md) | Preserve structured non-error panic payloads through clone rollback and retry |
| [Automation panic(nil) handling](docs/DEVLOG_2026-12-08_AUTOMATION_PANIC_NIL.md) | Detect nil panic payloads even with legacy GODEBUG=panicnil=1 behavior |
| [Automation cleanup panic(nil)](docs/DEVLOG_2026-12-08_AUTOMATION_CLEANUP_PANIC_NIL.md) | Preserve cleanup callback panic payloads and stable error classification |
| [DispatchReference callback panic handling](docs/DEVLOG_2026-12-08_DISPATCH_REFERENCE_PANIC.md) | Preserve identity/lifecycle callback panic payloads, including nil |
| [Windows native callback panic boundary](docs/DEVLOG_2026-12-08_WINDOWS_CALLBACK_PANIC_BOUNDARY.md) | Preserve typed panics across MTA/STA tasks and COM Connection Point calls |
| [Windows event sink panic containment](docs/DEVLOG_2026-12-08_WINDOWS_EVENT_SINK_PANIC.md) | Ensure IDispatch::Invoke and EXCEPINFO panic paths return failure HRESULTs |
| [COM interface reference panic containment](docs/DEVLOG_2026-12-08_COM_INTERFACE_REFERENCE_PANIC.md) | Protect AddRef/Release/QueryInterface and native IDispatch ABI entrypoints |
| [SAFEARRAY cleanup ordering and panic safety](docs/DEVLOG_2026-12-08_SAFEARRAY_CLEANUP_PANIC.md) | Preserve descriptor ownership across failed temporary cleanup and native callback panics |
| [Native ByRef cleanup panic containment](docs/DEVLOG_2026-12-08_NATIVE_BYREF_CLEANUP_PANIC.md) | Keep VARIANT, BSTR, interface, and SAFEARRAY cleanup retryable after panics |
| [COM event ByRef replacement panic safety](docs/DEVLOG_2026-12-08_EVENT_BYREF_REPLACEMENT_PANIC.md) | Preserve caller-owned interface, SAFEARRAY, and VARIANT values during failed replacement |
| [ByRef transaction conflict terminality](docs/DEVLOG_2026-12-08_BYREF_TRANSACTION_CONFLICTS.md) | Prevent stale native results from being replayed after a version conflict |
| [Mixed ByRef atomic publication](docs/DEVLOG_2026-12-08_MIXED_BYREF_ATOMIC_PUBLICATION.md) | Coordinate owned and ordinary cell validation and publication under one commit boundary |
| [Mixed ByRef cleanup and contention](docs/DEVLOG_2026-12-08_MIXED_BYREF_CLEANUP_CONTENTION.md) | Verify post-publication cleanup retry and coordinator lock-order liveness |
| [Automation panic payload status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-08_AUTOMATION_PANIC_PAYLOAD.md) | Implementation checklist and explicit CI validation state |
| [Development status](docs/DEVELOPMENT_STATUS.md) | Current phase, completed work, blockers, next actions |
| [Automation partial clone ownership fix](docs/DEVLOG_2026-12-07_AUTOMATION_PARTIAL_CLONE_FIX.md) | Roll back non-nil Automation clones returned alongside provider errors |
| [Automation partial clone status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-07_AUTOMATION_PARTIAL_CLONE_FIX.md) | Implementation and validation status |
| [Automation partial clone handoff](docs/SESSION_HANDOFF_2026-12-07_AUTOMATION_PARTIAL_CLONE_FIX.md) | Next adapter ownership audit tasks |
| [Malformed partial clone cleanup](docs/DEVLOG_2026-12-07_MALFORMED_PARTIAL_CLONE_CLEANUP.md) | Regression for invalid-but-closeable partial clone results |
| [Malformed partial clone handoff](docs/SESSION_HANDOFF_2026-12-07_MALFORMED_PARTIAL_CLONE_CLEANUP.md) | Next Windows VARIANT/SAFEARRAY re-entrancy audit |
| [SAFEARRAY reentrant cleanup fix](docs/DEVLOG_2026-12-07_SAFEARRAY_REENTRANT_CLOSE.md) | Native read pinning and deferred destruction across COM callbacks |
| [SAFEARRAY reentrancy status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-07_SAFEARRAY_REENTRANT_CLOSE.md) | Implementation and Windows validation status |
| [SAFEARRAY reentrancy handoff](docs/SESSION_HANDOFF_2026-12-07_SAFEARRAY_REENTRANT_CLOSE.md) | Follow-up native VARIANT and ownership audit |
| [SAFEARRAY copied interface lifetime](docs/DEVLOG_2026-12-07_SAFEARRAY_COPY_LIFETIME.md) | VT_DISPATCH, VT_UNKNOWN, nested arrays, deferred destroy retry, and partial decode rollback |
| [SAFEARRAY copy lifetime handoff](docs/SESSION_HANDOFF_2026-12-07_SAFEARRAY_COPY_LIFETIME.md) | VT_UNKNOWN, nested arrays, deferred destroy retry, and partial decode cleanup |
| [Partial Automation clone rollback](docs/DEVLOG_2026-12-07_PARTIAL_AUTOMATION_CLONE_RETRY.md) | Retryable cleanup when Automation clone returns both a non-nil clone and an error |
| [Partial Automation clone status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-07_PARTIAL_AUTOMATION_CLONE.md) | Regression and outstanding validation status |
| [Partial Automation clone handoff](docs/SESSION_HANDOFF_2026-12-07_PARTIAL_AUTOMATION_CLONE.md) | Next ownership-boundary audit tasks |
| [Partial lease plus later Retain panic](docs/DEVLOG_2026-12-07_PARTIAL_LEASE_LATER_RETAIN_PANIC.md) | Regression for non-nil partial lease, later retain panic, rollback failures, and retry drainage |
| [Partial lease panic status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-07_PARTIAL_LEASE_PANIC.md) | Implementation status and outstanding validation for the combined rollback scenario |
| [Partial lease panic handoff](docs/SESSION_HANDOFF_2026-12-07_PARTIAL_LEASE_PANIC.md) | Next-session context and remaining ownership-boundary audit tasks |
| [GoSub nested Property Get/Let Resume retry](docs/DEVLOG_2026-12-07_GOSUB_NESTED_PROPERTY_RESUME.md) | Full assignment re-evaluation and one-time GoSub Return restoration across nested accessor failure |
| [GoSub For Each writeback Resume and Resume Next](docs/DEVLOG_2026-12-07_GOSUB_NESTED_PROPERTY_RESUME.md) | Retry the yielded element or skip it while preserving the enumerator and GoSub Return frame |
| [Nested For Each + GoSub + Property Let Resume Next](docs/DEVLOG_2026-12-07_GOSUB_NESTED_PROPERTY_RESUME.md) | Skip failed accessor assignment while retaining both enumerators and the GoSub return frame |
| [Repeated Resume in nested GoSub Property Get/Let](docs/DEVLOG_2026-12-07_GOSUB_NESTED_PROPERTY_RESUME.md) | Retry the complete accessor assignment across repeated faults without replaying prior statements or recreating loop enumerators |
| [Mixed Resume and Resume Next in nested GoSub loops](docs/DEVLOG_2026-12-07_GOSUB_NESTED_PROPERTY_RESUME.md) | Retry one Property Let fault, skip the next, and preserve nested enumerators and GoSub return state |
| [Automation ByRef cell LIFO cleanup retry status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-07_AUTOMATION_CELL_LIFO_RETRY.md) | Dated implementation and CI verification record |
| [Host event callback panic containment](docs/DEVLOG_2026-12-07_WITH_EVENTS_CALLBACK_PANIC.md) | Convert panics from WithEvents, Automation, and public SubscribeEvent callbacks into errors while preserving causes |
| [WithEvents writable Automation signature validation](docs/DEVLOG_2026-12-07_WITH_EVENTS_WRITABLE_SIGNATURE.md) | Reject ByVal event handlers when the source interface requires writable ByRef parameters, including Variant handlers |
| [WithEvents optional Automation arguments](docs/DEVLOG_2026-12-07_WITH_EVENTS_OPTIONAL_ARGUMENTS.md) | Dispatch only the arguments declared by a shorter VBA sink when the source interface has trailing Optional parameters |
| [WithEvents runtime Optional validation](docs/DEVLOG_2026-12-07_WITH_EVENTS_OPTIONAL_RUNTIME_VALIDATION.md) | Omit extra event arguments only when runtime metadata confirms they are Optional; reject unexpected required values |
| [WithEvents Missing Optional defaults](docs/DEVLOG_2026-12-07_WITH_EVENTS_MISSING_OPTIONAL_DEFAULT.md) | Preserve Automation Missing placeholders so the VBA handler's own Optional default is evaluated |
| [WithEvents Missing ByRef storage](docs/DEVLOG_2026-12-07_WITH_EVENTS_MISSING_BYREF_STORAGE.md) | Do not read, snapshot, or write caller storage for an omitted Optional ByRef event argument |
| [WithEvents ByRef aliasing](docs/DEVLOG_2026-12-07_WITH_EVENTS_BYREF_ALIASING.md) | Preserve shared VBA ByRef cells inside Automation event handlers and write each aliased host location once |
| [Automation event staged-reference identity collision](docs/DEVLOG_2026-12-07_AUTOMATION_EVENT_IDENTITY_COLLISION.md) | Avoid false ByRef aliasing when distinct comparable host identities format to the same string |
| [Typed-nil Automation event reference identities](docs/DEVLOG_2026-12-07_TYPED_NIL_AUTOMATION_EVENT_IDENTITY.md) | Reject typed-nil adapter identities so unrelated ByRef locations cannot collapse into one alias group |
| [Typed-nil Automation DispatchReference handling](docs/DEVLOG_2026-12-07_TYPED_NIL_DISPATCH_REFERENCE.md) | Reject typed-nil event references before identity, read, or write operations and return contextual write-back errors |
| [Automation event ByRef write-back rollback](docs/DEVLOG_2026-12-07_AUTOMATION_EVENT_WRITEBACK_ROLLBACK.md) | Assert restoration attempts include the failing reference, run in reverse order, and preserve rollback errors |
| [Automation event aliased-wrapper write-back](docs/DEVLOG_2026-12-07_AUTOMATION_EVENT_ALIAS_WRITEBACK.md) | Verify one snapshot, one commit, and one rollback for multiple wrappers of the same host location |
| [Automation ByRef failed-target compensation](docs/DEVLOG_2026-12-07_AUTOMATION_BYREF_FAILED_TARGET_COMPENSATION.md) | Restore the current caller reference when its host Write mutates storage and then returns an error |
| [Automation reference lifetime guards](docs/DEVLOG_2026-12-07_AUTOMATION_REFERENCE_LIFETIME_GUARDS.md) | Validate borrowed references before snapshot, write-back, compensation, and retry; define operation-scoped identity uniqueness |
| [Automation event reference lifetime](docs/DEVLOG_2026-12-07_AUTOMATION_EVENT_REFERENCE_LIFETIME.md) | Guard WithEvents ByRef snapshots, forward writes, and rollback against expired host references |
| [Automation event reference borrowing](docs/DEVLOG_2026-12-07_AUTOMATION_EVENT_REFERENCE_BORROWING.md) | Define callback-scoped COM reference ownership and verify synchronous ByRef write-back before event dispatch returns |
| [Windows COM apartment affinity](docs/DEVLOG_2026-12-07_WINDOWS_COM_APARTMENT_AFFINITY.md) | Distinguish Go wrapper lifetime pins from COM apartment initialization, marshaling, and thread-affine Release |
| [Windows COM MTA executor](docs/DEVLOG_2026-12-07_WINDOWS_COM_MTA_EXECUTOR.md) | Add a locked-thread MTA executor with serialized callbacks, reentrancy handling, queue draining, and same-thread CoUninitialize |
| [For Each ByRef assignment recovery](docs/DEVLOG_2026-12-07_FOREACH_BYREF_ASSIGNMENT_RECOVERY.md) | Resume/Resume Next assignment recovery, repeated faults, and nested enumerator preservation |\n| [Automation cell reentrant LIFO coverage](docs/DEVLOG_2026-12-07_AUTOMATION_CELL_REENTRANT_LIFO.md) | Newer cleanup registered by a Release callback remains newest on retry |\n| [Automation ByRef cell LIFO cleanup retry](docs/DEVLOG_2026-12-07_AUTOMATION_CELL_LIFO_RETRY.md) | Reverse-acquisition cleanup order for failed owned cell values |
| [Automation cell LIFO session handoff](docs/SESSION_HANDOFF_2026-12-07_AUTOMATION_CELL_LIFO_RETRY.md) | Delivery, verification limits, and next implementation steps |
| [Automation transaction cleanup serialization](docs/DEVLOG_2026-12-07_AUTOMATION_TRANSACTION_CLEANUP_SERIALIZATION.md) | Serialize transaction cleanup callbacks and preserve retryable work during re-entry |
| [Automation transaction cleanup retry status](docs/DEVLOG_2026-12-07_AUTOMATION_TRANSACTION_RETRY_STATUS.md) | Non-blocking retry result distinguishes completed cleanup from an active pass or retained work |
| [Nested For counter Resume Next devlog](docs/DEVLOG_2026-12-07_NESTED_FOR_COUNTER_RESUME_NEXT.md) | Nested For counter overflow recovery without replaying the completed body |
| [For Each Exit For across nested Do](internal/interpreter/foreach_resume_next_error_test.go) | Mixed-loop Exit For target selection and enumerator cleanup |
| [Shared cleanup batch primitive](internal/interpreter/context_lifecycle.go) | Common retry-batch draining across all seven resource queues, retaining failed entries, joining errors, and preserving FIFO retry order |
| [All teardown retry queues](internal/interpreter/context_lifecycle.go) | Detached batches preserve newly registered clone, Variant, activation-frame, and l-value cleanup obligations |
| [Context cleanup queue transfer regression](internal/interpreter/context_lifecycle_test.go) | Newly registered lease/enumerator/transaction cleanup obligations survive Close and are drained on retry |
| [For Each Exit For cleanup failure recovery](internal/interpreter/foreach_exit_for_host_test.go) | Resume Next after failed enumerator Close; context teardown retries retained cleanup |
| [For Each Exit For cleanup tests](internal/interpreter/foreach_resume_next_error_test.go) | Enumerator release on early exit and nested-loop continuation regressions |
| [GoSub Resume Next and For Each devlog](docs/DEVLOG_2026-12-07_GOSUB_RESUME_NEXT_FOREACH.md) | Preserve Host enumerator and GoSub return state when Resume Next handles an error inside a GoSub target |
| [For Each Next-error recovery](docs/DEVLOG_2026-12-07_FOREACH_NEXT_RECOVERY.md) |
| [For Each Nothing assignment](docs/DEVLOG_2026-12-07_FOREACH_NEXT_RECOVERY.md) | Treat Nothing as an object reference during loop-variable assignment | Preserve enumerator state across Resume and Resume Next |
| [Mixed three-level loop control](docs/DEVLOG_2026-12-07_MIXED_LOOP_CONTROL.md) | Cross-loop Exit Do and nearest-loop Exit For semantics |
| [Nested Exit For regressions](docs/DEVLOG_2026-12-07_NESTED_EXIT_FOR.md) | Runtime tests for innermost-loop exit semantics |
| [Next recovery separator tests](docs/DEVLOG_2026-12-07_NEXT_RECOVERY_SEPARATORS.md) | Colon, comments, and mixed For / For Each nesting regressions |
| [Malformed Next recovery devlog](docs/DEVLOG_2026-12-07_MALFORMED_NEXT_RECOVERY.md) | Deep three-level and mixed For/For Each recovery for malformed multi-counter Next clauses |
| [Select Case list recovery](docs/DEVLOG_2026-12-07_SELECT_CASE_LIST_RECOVERY.md) | Recover valid Case tests after empty comma-separated items and preserve lazy evaluation |
| [WAL append validation devlog](docs/DEVLOG_2026-12-07_WAL_APPEND_INDEX.md) | Indexed per-operation transition validation for WAL appends, regression coverage, and CI status |
| [WAL Snapshot v2 integration contract](docs/WAL_SNAPSHOT_V2_INTEGRATION.md) | Compatibility boundary, compact-checkpoint API requirements, digest trust, and crash-safe recovery ordering |
| [WAL status addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-07.md) | Dated status supplement and task-plan completion count |
| [WAL append session handoff](docs/SESSION_HANDOFF_WAL_APPEND_INDEX_2026-12-07.md) | Current implementation state, verification blocker, and next work |
| [P10 execution backlog](docs/P10_EXECUTION_BACKLOG_2026-12-06.md) | Consolidated Resume/error-handling, Host Adapter, and verification acceptance criteria |
| [Procedure activation ownership](docs/PROCEDURE_FRAME_OWNERSHIP.md) | Ownership handoff and deterministic cleanup contract for procedure activation frames |
| [Procedure frame panic cleanup devlog](docs/DEVLOG_2026-12-06_PROCEDURE_FRAME_PANIC_CLEANUP.md) | Retry failed activation COM cleanup after panic unwinding without changing panic propagation |
| [Host argument ownership devlog](docs/DEVLOG_2026-12-06_HOST_ARGUMENT_OWNERSHIP.md) | Owned Host call arguments, returned object handoff, and retryable cleanup on errors and panics |
| [Session handoff](docs/SESSION_HANDOFF.md) | Latest session delivery, verification state, and next complete feature chain |
| [ByRef snapshot cleanup retry devlog](docs/DEVLOG_2026-12-07_BYREF_SNAPSHOT_CLEANUP_RETRY.md) | Retain failed COM Release cleanup for owned VT_BYREF SAFEARRAY snapshots |
| [Host lease release retry devlog](docs/DEVLOG_2026-12-07_HOST_LEASE_RELEASE_RETRY.md) | Retry failed legacy Host ByRef lease releases during context teardown |
| [Host lease acquisition panic handoff devlog](docs/DEVLOG_2026-12-07_HOST_LEASE_ACQUIRE_PANIC_HANDOFF.md) | Transfer failed cleanup obligations after a later lease acquisition panics |
| [Host lease LIFO retry and Close reentrancy devlog](docs/DEVLOG_2026-12-07_HOST_LEASE_CLOSE_REENTRANCY.md) | Preserve multi-lease LIFO cleanup and reject recursive context teardown |
| [Host invocation Close guard devlog](docs/DEVLOG_2026-12-07_HOST_INVOCATION_CLOSE_GUARD.md) | Prevent context teardown from inside Host ByRef callbacks |
| [Host transaction Begin panic devlog](docs/DEVLOG_2026-12-07_HOST_TRANSACTION_BEGIN_PANIC.md) | Define adapter cleanup ownership when Begin panics |
| [Rejected transaction cleanup context ownership](docs/DEVLOG_2026-12-07_TRANSACTION_CLEANUP_CONTEXT_OWNERSHIP.md) | Transfer rejected idempotent Begin cleanup obligations into EvaluationContext teardown |
| [With loop-control devlog](docs/DEVLOG_2026-12-06_WITH_LOOP_CONTROL.md) | New Resume Next / Exit For regression coverage and verification limits |
| [Parenthesized Property Get ByRef devlog](docs/DEVLOG_2026-12-06_PROPERTY_GET_PARENTHESIZED_BYREF_TEMPORARY.md) | Indexed Property Get argument-temporary isolation across recursive error unwind |
| [Indexed Property Let/Set devlog](docs/DEVLOG_2026-12-06_INDEXED_SETTER_PARENTHESIZED_BYREF_ERROR.md) | Parenthesized ByRef index temporary isolation across recursive setter errors |
| [Mixed indexed setter binding devlog](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Positional-plus-named arguments and ByRef index writeback for Property Let/Set |
| [Named-first indexed setter arguments](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Reordered all-named index arguments and ByRef writeback |
| [Optional indexed setter slots](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Omitted trailing Optional indices preserve the final Let/Set value slot |
| [Invalid named setter preflight](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Unknown named indices fail before index or value expressions execute |
| [Indexed setter argument ordering](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Duplicate named slots and positional-after-named calls fail before evaluation |
| [Property Let ByRef error semantics](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Completed ByRef writes remain visible after a later setter runtime error |
| [Indexed setter error handlers](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Property Let/Set propagate Err state to caller Resume Next and restore execution frames |\n| [Indexed Property Let named handler](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_NAMED_HANDLER.md) | Caller On Error GoTo handler and Resume Next behavior after indexed Property Let failure |\n| [Indexed Property Get/Set named handlers](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_GET_SET_NAMED_HANDLERS.md) | Caller named-handler propagation for indexed Property Get and Property Set failures |\n| [Indexed Property Let Resume retry](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_LET_RESUME_RETRY.md) | Bare Resume retries a failed indexed Property Let while preserving completed ByRef writes |\n| [Indexed Property Set Resume retry](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_SET_RESUME_RETRY.md) | Bare Resume retries a failed object-valued indexed Property Set |\n| [Nested Property Get failure dispatch](docs/DEVLOG_2026-12-06_NESTED_PROPERTY_GET_SETTER_DISPATCH.md) | Failed nested index getters prevent outer indexed Let/Set dispatch |\n| [Nested Property handler isolation](docs/DEVLOG_2026-12-06_NESTED_PROPERTY_HANDLER_ISOLATION.md) | Independent error handlers across nested Get, outer Let, and caller frames |\n| [Err.Clear in nested Property handlers](docs/DEVLOG_2026-12-06_ERR_CLEAR_NESTED_PROPERTY_HANDLERS.md) | Err.Clear resets error metadata without disabling enclosing handlers |\n| [Nested Get Resume re-evaluation](docs/DEVLOG_2026-12-06_NESTED_GET_RESUME_REEVALUATION.md) | Bare Resume retries nested getter evaluation in the failed setter statement |
| [Object Get Resume recreation](docs/DEVLOG_2026-12-06_OBJECT_GET_RESUME_RECREATION.md) | Retried object Property Set receives the newly created getter result |
| [Duplicate ByRef alias follow-up](docs/DEVLOG_2026-12-06_INDEXED_PROPERTY_MIXED_ARGUMENT_BINDING.md) | Same caller storage passed through positional and named index slots |
| [Scope dependency active-use review](docs/DEVLOG_2026-12-07_SCOPE_DEPENDENCY_ACTIVE_USE.md) | Required regression scenarios for dependency registration while scope Close waits for active use leases |
| [Atomic dependency registration](docs/DEVLOG_2026-12-07_ATOMIC_DEPENDENCY_REGISTRATION.md) | Reject OwnAfter registration when a prerequisite is already closing, closed, disowned, or no longer owned by the scope |
| [Dependency ownership races](docs/DEVLOG_2026-12-07_DEPENDENCY_OWNERSHIP_RACES.md) | Concurrent OwnAfter versus prerequisite Disown and TransferTo ownership invariants |
| [Dependency group transfer race](docs/DEVLOG_2026-12-07_DEPENDENCY_GROUP_TRANSFER_RACE.md) | Concurrent OwnAfter versus complete TransferResourcesTo dependency-group movement |
| [Group transfer versus Close](docs/DEVLOG_2026-12-07_GROUP_TRANSFER_CLOSE_RACE.md) | Concurrent complete dependency-group transfer versus source-scope shutdown |
| [Resource ownership invariants](docs/DEVLOG_2026-12-07_RESOURCE_OWNERSHIP_INVARIANTS.md) | Reusable cross-scope dependency and cleanup-ownership invariant assertions |
| [Native Invoke scope lease](docs/DEVLOG_2026-12-07_NATIVE_INVOKE_SCOPE_LEASE.md) | Regression coverage that scope.Close waits for the synchronous native Invoke lifetime |
| [Native Invoke lease failures](docs/DEVLOG_2026-12-07_NATIVE_INVOKE_LEASE_FAILURES.md) | Ensures Invoke releases scope leases on vtable and HRESULT failure paths |
| [ByRef IDispatch release retry](docs/DEVLOG_2026-12-07_BYREF_DISPATCH_RELEASE_RETRY.md) | Verifies failed COM Release retains native storage for a later cleanup retry |
| [Nested SAFEARRAY(VARIANT)](docs/DEVLOG_2026-12-07_NESTED_SAFEARRAY_VARIANT.md) | Recursive nested VARIANT arrays with ownership-safe cleanup and retry coverage |
| [Nested SAFEARRAY decoding](docs/DEVLOG_2026-12-07_NESTED_SAFEARRAY_DECODE.md) | Recursive native VARIANT array decoding, bounds and temporary cleanup coverage |
| [SAFEARRAY COM rollback](docs/DEVLOG_2026-12-07_SAFEARRAY_DISPATCH_ROLLBACK.md) | Partial decode rollback and retry of a failed COM Release |
| [Nested mixed COM rollback](docs/DEVLOG_2026-12-07_NESTED_MIXED_COM_ROLLBACK.md) | Nested SAFEARRAY with mixed IDispatch/IUnknown cleanup and independent Release retries |
| [Architecture](docs/ARCHITECTURE.md) | Component boundaries and runtime design |
| [Host Adapter API](docs/HOST_ADAPTER.md) | Public Go embedding API, Variant values, and host object invocation |
| [Idempotent Begin cancellation devlog](docs/DEVLOG_2026-12-07_IDEMPOTENT_BEGIN_CANCELLATION.md) | Avoid adapter transaction entry when an idempotent Begin request is already canceled |
| [Rejected transaction cleanup retry devlog](docs/DEVLOG_2026-12-07_REJECTED_TRANSACTION_CLEANUP_RETRY.md) | Retain rejected idempotent transaction handles when Close fails and expose explicit cleanup retry |
| [Runtime transaction Context cleanup](docs/DEVLOG_2026-12-07_RUNTIME_TRANSACTION_CONTEXT_CLEANUP.md) | Retain failed or panicking interpreter transaction Close handles for EvaluationContext teardown retries |
| [Recovery resolution validation](docs/DEVLOG_2026-12-07_RECOVERY_RESOLUTION_VALIDATION.md) | Validate durable recovery identity, decision invariants, cancellation, and adapter panic boundaries |
| [Recoverable invocation identity](docs/DEVLOG_2026-12-07_RECOVERABLE_INVOCATION_IDENTITY.md) | Bind caller-supplied stable operation IDs and canonical fingerprints to real VBA Host ByRef procedure invocations |
| [Host Array versioning](docs/HOST_ARRAY_VERSIONING.md) | Versioned array snapshots, conditional writes, rollback, and compatibility contract |
| [Project references](docs/PROJECT_REFERENCES.md) | Loaded project references, export visibility, and cross-project resolution contract |
| [Transitive project procedure dispatch devlog](docs/DEVLOG_2026-12-06_TRANSITIVE_PROJECT_PROCEDURE_DISPATCH.md) | Explicit multi-hop runtime invocation through loaded project-reference aliases |
| [Qualified project type frontend devlog](docs/DEVLOG_2026-12-06_QUALIFIED_PROJECT_TYPE_FRONTEND.md) | Dotted project-qualified type parsing and reference-aware semantic resolution |
| [Qualified project type runtime autoload devlog](docs/DEVLOG_2026-12-06_QUALIFIED_PROJECT_TYPE_RUNTIME_AUTOLOAD.md) | Multi-hop dependency discovery, New-only Class autoload, canonical semantic type bindings, and runtime identity validation |
| [Windows COM event sink](docs/DEVLOG_2026-12-07_WINDOWS_COM_EVENT_SINK.md) | Native IDispatch connection-point sink, named/optional argument mapping, and callback-scoped ByRef ownership |
| [Type Library runtime binding](docs/TYPELIB_RUNTIME_BINDING.md) | External Automation member binding, invocation dispatch, and adapter acceptance contract |
| [Invalid clone Release panic](docs/DEVLOG_2026-12-08_INVALID_CLONE_RELEASE_PANIC.md) | Invalid clone disposal, multiple rollback panics, reverse-order retries |
| [Rollback Release panic containment](docs/DEVLOG_2026-12-08_ROLLBACK_RELEASE_PANIC.md) | Preserve and retry cleanup when Release panics during clone rollback |
| [Automation clone panic rollback](docs/DEVLOG_2026-12-08_AUTOMATION_CLONE_PANIC_ROLLBACK.md) | Provider panic recovery, reverse rollback, and Begin snapshot pin balancing |
| [Automation value close retry](docs/DEVLOG_2026-12-08_AUTOMATION_VALUE_CLOSE_RETRY.md) | Retryable Release failures, cycle-safe cleanup, transactional ByRef conversion, panic-safe native VARIANT/SAFEARRAY teardown and serialized deferred cleanup retries and pinned SAFEARRAY reads and ordered partial-element cleanup and durable decode-scope retry and whole-decode scope leases  |
| [Multi-branch Array rollback](docs/DEVLOG_2026-12-08_MULTI_BRANCH_ARRAY_ROLLBACK.md) | Nested UDT resources, multiple Array branches, panic rollback order, and retryable cleanup |
| [Borrowed native VARIANT decode scope lease](docs/DEVLOG_2026-12-08_NATIVE_VARIANT_DECODE_SCOPE_LEASE.md) | Protect borrowed native VARIANT payload reads and cleanup registration from concurrent scope Close |
| [Nested Automation scope lease reuse](docs/DEVLOG_2026-12-08_NESTED_SCOPE_LEASE_REUSE.md) | Reuse an active outer lease during nested VARIANT decode while Close is pending |
| [ByRef dispatch cleanup field fix](docs/DEVLOG_2026-12-08_BYREF_DISPATCH_CLEANUP_FIELD_FIX.md) | Remove a stale field reference that blocked Windows/amd64 compilation |
| [IUnknown ByRef pending cleanup regression](docs/DEVLOG_2026-12-08_BYREF_UNKNOWN_PENDING_CLEANUP_TEST.md) | Cover independent IUnknown ownership cleanup after failed caller writeback |
| [IUnknown ByRef Release retry](docs/DEVLOG_2026-12-08_BYREF_UNKNOWN_RELEASE_RETRY.md) | Verify pending reference ownership survives a failed Release and can be retried |
| [COM interface ByRef alias type guard](docs/DEVLOG_2026-12-08_BYREF_INTERFACE_ALIAS_TYPE_GUARD.md) | Validate typed aliases, shared cells, COM reference counts, and writeback retries |\n| [Aliased IUnknown ByRef cleanup retry](docs/DEVLOG_2026-12-08_ALIASED_UNKNOWN_BYREF_RELEASE_RETRY.md) | Combine aliased caller storage, failed writeback, pending COM Release panic, and retryable scope cleanup |\n| [Reentrant cleanup status](docs/DEVLOG_2026-12-08_REENTRANT_CLEANUP_STATUS.md) | Verify non-blocking cleanup status during active COM Release callbacks and concurrent Close |\n| [Concurrent and reentrant cell cleanup](docs/DEVLOG_2026-12-08_CONCURRENT_REENTRANT_CELL_CLEANUP.md) | Cover simultaneous cleanup callers and late owner registration from Release callbacks after Close |\n| [Transaction cleanup reentrancy](docs/DEVLOG_2026-12-08_TRANSACTION_CLEANUP_REENTRANCY.md) | Verify late rejected Stage ownership, failed Release retry, and terminal-state arbitration after Commit |
| [Direct native ByRef writeback panic containment](docs/DEVLOG_2026-12-08_DIRECT_NATIVE_BYREF_WRITEBACK_PANIC_CONTAINMENT.md) | Guard public native ByRef writeback callbacks in single and batch synchronization |
| [ByRef argument error identity](docs/DEVLOG_2026-12-08_BYREF_ARGUMENT_ERROR_IDENTITY.md) | Preserve both ErrUnsupportedArgument and the underlying lvalue-resolution cause |
| [ByVal array declaration validation](docs/DEVLOG_2026-12-08_BYVAL_ARRAY_DECLARATION_VALIDATION.md) | Reject invalid ByVal array signatures centrally while preserving ByRef arrays and Variant ParamArray |
| [Compatibility](docs/COMPATIBILITY.md) | Compatibility levels, evidence, and test policy |
| [Roadmap](docs/ROADMAP.md) | Milestones and staged delivery |
| [Decision log](docs/DECISIONS.md) | Durable architectural decisions and rationale |
| [Testing strategy](docs/TESTING.md) | Unit, semantic, differential, and regression testing |
| [Language scope](docs/LANGUAGE_SCOPE.md) | Provisional VBA baseline, language scope, and host boundary |
| [Fixture conventions](testdata/README.md) | Test case IDs, sample layout, and evidence template |
| [Semantic diagnostics](docs/SEMANTIC_DIAGNOSTICS.md) | Semantic diagnostic codes and validation contract |

| [Filter intrinsic](docs/DEVLOG_2026-12-08_FILTER_INTRINSIC.md) | One-dimensional string-array filtering, include/exclude behavior, compare modes, and zero-based result bounds |
| [Earlier-phase cleanup enqueue handoff](docs/SESSION_HANDOFF_2026-12-08_EARLIER_PHASE_CLEANUP_ENQUEUE.md) | Retry-safe cleanup obligations registered after their teardown phase has drained |
| [Late Clone, Variant, and LValue cleanup handoff](docs/SESSION_HANDOFF_2026-12-08_LATE_CLONE_VARIANT_LVALUE_CLEANUP.md) | Retryable cleanup registration after Clone, Variant, and persistent-lvalue teardown phases |
| [Recursive Class_Terminate handoff](docs/SESSION_HANDOFF_2026-12-08_RECURSIVE_CLASS_TERMINATE_GENERATIONS.md) | Multi-generation instance creation and fresh Close snapshots during reentrant teardown |
| [Class_Terminate spawn-error handoff](docs/SESSION_HANDOFF_2026-12-08_CLASS_TERMINATE_SPAWN_ERROR.md) | Preserve both failed original instances and newly created children across retryable teardown errors |
| [Class_Terminate panic-after-spawn handoff](docs/SESSION_HANDOFF_2026-12-08_CLASS_TERMINATE_PANIC_AFTER_SPAWN.md) | Preserve original panic payload and both instances when termination panics after creating a child |
| [Static created during Class_Terminate handoff](docs/SESSION_HANDOFF_2026-12-08_STATIC_CREATED_IN_TERMINATE.md) | Retry disposal of method Static storage first initialized inside Class_Terminate |
| [Module Static alias-reset handoff](docs/SESSION_HANDOFF_2026-12-08_MODULE_STATIC_ALIAS_RESET.md) | Deterministic cleanup of shared Static environments with retry-safe alias retention |
| [Cross-module Static alias-reset handoff](docs/SESSION_HANDOFF_2026-12-08_CROSS_MODULE_STATIC_ALIAS_RESET.md) | Remove stale cross-module aliases after successful reset and preserve them on failure |
| [Static reset reentrancy handoff](docs/SESSION_HANDOFF_2026-12-08_STATIC_RESET_REENTRANCY.md) | Prevent nested Static resets from reentrant Host Release callbacks |

## Contributing

Every implementation task should have an ID from the development plan. A change is complete only when its tests pass and the development status, compatibility notes (where applicable), and decision log (where applicable) are updated.

## Recent teardown work

| [Environment clone-cleanup queue synchronization](docs/DEVLOG_2026-12-10_ENVIRONMENT_CLONE_CLEANUP_QUEUE_SYNCHRONIZATION.md) | Synchronize retry-handle registration, detached-batch retry, and cleanup diagnostics under concurrent Environment readers |

| Work item | Scope | Plan |
|---|---|---|
| [Context.Close concurrent admission stress](docs/DEVLOG_2026-12-10_CONTEXT_CLOSE_ADMISSION_STRESS.md) | 32-contender single-owner regression and atomic completion publication checks | 鈥?|
| [Context.Close retention admission fix](docs/DEVLOG_2026-12-10_CONTEXT_CLOSE_RETENTION_ADMISSION.md) | Reject late cleanup ownership transfers after a failed Close has sealed the context | 鈥?|
| [Context.Close compensation admission fix](docs/DEVLOG_2026-12-10_CONTEXT_CLOSE_COMPENSATION_ADMISSION.md) | Reject Host ByRef compensation retries once teardown has started | 鈥?|
| [Environment parent-child teardown regression](docs/DEVLOG_2026-12-10_ENVIRONMENT_PARENT_CHILD_LIFECYCLE.md) | Prevent parent teardown while child scopes remain live; reject children after parent close | 鈥?|
| [Environment failed-close child admission](docs/DEVLOG_2026-12-10_ENVIRONMENT_PARENT_CHILD_LIFECYCLE.md) | Checked and legacy constructors reject child creation after successful or retryable parent teardown; rejected legacy scopes remain inert | 鈥?|
| [Staging Store writer lease](host_argument_transaction_staging_writer_lease.go) | Per-directory cross-process mutation exclusion and verified stale-marker cleanup | 鈥?|
| [Staging cross-store crash test](host_argument_transaction_staging_cross_store_crash_test.go) | Verifies payload persistence before CommitDecided without unsafe recovery publication | 鈥?|
| [Staging persistence crash matrix](host_argument_transaction_staging_crash_boundaries_test.go) | Subprocess crash tests across temp-write, sync, publish, and directory-sync boundaries | 鈥?|
| [Teardown dependency matrix](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_MATRIX.md) | Resource ownership, dependency ordering, retry invariants, and uncovered cleanup gates | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [File-close dependency gate](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_FILE_CLOSE_DEPENDENCY_GATE.md) | Retry-safe file closure and protection of dependent frames and environments | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Static parent Environment gate](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_STATIC_PARENT_ENVIRONMENT_GATE.md) | Protects parent scopes while failed Static cleanup remains pending | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Cleanup callback handoff barriers](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLEANUP_CALLBACK_HANDOFF.md) | Defers later Static and parent teardown when Release callbacks enqueue new cleanup work | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Single-module Static handoff gate](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_SINGLE_MODULE_STATIC_HANDOFF.md) | Stops single-module Static reset when a Release callback transfers new cleanup work | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Cleanup queue phase back-edges](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLEANUP_QUEUE_PHASE_BACKEDGES.md) | Defers newly registered earlier-phase obligations to the next Close pass | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Late cleanup phase barriers](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLEANUP_QUEUE_PHASE_BACKEDGES.md) | Stops dependent cleanup immediately when Clone, Variant, Frame, or LValue callbacks enqueue pending work | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Variant and LValue cleanup handoff](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLEANUP_QUEUE_PHASE_BACKEDGES.md) | Regression coverage for late Variant/LValue callbacks that enqueue earlier Host lease cleanup | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |
| [Runtime Clone retry handoff](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLEANUP_QUEUE_PHASE_BACKEDGES.md) | Covers PendingObjectReferenceCleanup retry registering a Host lease during context teardown | [Plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_TEARDOWN_DEPENDENCY_GATES.md) |


| [Environment Close lease fencing status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_ENVIRONMENT_CLOSE_LEASE_FENCING.md) | Regression coverage for Environment teardown while single and batch DispatchReference leases are active |
| [DispatchReference lease plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_DISPATCH_REFERENCE_LEASE.md) | Lease, revision, cross-domain locking, and adapter conformance work |

- [Targeted Static alias reset status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_TARGETED_STATIC_ALIAS_RESET.md) | Cross-module aliases retained on failure and removed after targeted reset retry |

- [Staged ByRef alias revision status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_STAGED_BYREF_ALIAS_REVISION.md) | Shared staged snapshots now advance sibling alias revisions |

- [Shared storage coordination boundaries](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_SHARED_STORAGE_BOUNDARIES.md) | Distinguishes Environment lifecycle locks, proxy revisions, and invocation-local ByRef staging |


- [Active Class Host ByRef close status](docs/DEVELOPMENT_STATUS.md) | Context.Close retention during a live Host ByRef invocation lease
- [Active Class Host ByRef close plan](docs/DEVELOPMENT_PLAN.md) | Follow-up blocked lease-release coverage and Go 1.23 validation

- [Failed Class construction cleanup status](docs/DEVELOPMENT_STATUS.md) | Nested child cleanup ownership during constructor rollback

- [Class lifecycle panic boundary status](docs/DEVELOPMENT_STATUS.md) | Hostile panic payload formatting containment

- [Host adapter panic rollback status](docs/DEVELOPMENT_STATUS.md) | Host object factory panic inside Class_Initialize

- [Nested constructor rollback ownership](docs/DEVELOPMENT_STATUS.md) | Child cleanup retained after later Host adapter panic

## Latest development addenda
- [Host rename failure-window regressions](docs/DEVLOG_2026-12-10_HOST_COMMIT_ROLLBACK.md) | Distinguish pre-rename rollback from post-rename ambiguous commit reconciliation
- [Host commit rollback regression](docs/DEVLOG_2026-12-10_HOST_COMMIT_ROLLBACK.md) | Verify failed durable commits do not leak in-memory Host mutations or idempotency outcomes
- [Receipt directory-sync failure recovery](docs/DEVLOG_2026-12-10_RECEIPT_DIRECTORY_SYNC_REOPEN.md) | Reopen a published receipt after sync failure and retry directory durability confirmation
- [Host idempotency ledger reopen regression](docs/DEVLOG_2026-12-10_HOST_LEDGER_REOPEN.md) | Fresh Host-store/adapter reconstruction restores durable mutation outcome without replaying the side effect
- [Host mutation failure-window regressions](docs/DEVLOG_2026-12-10_HOST_MUTATION_FAILURE_WINDOWS.md) | Lease revoked between Observe/Apply and Host-commit/receipt-publication recovery
- [Concurrent successor/stale-owner Host mutation race](docs/DEVLOG_2026-12-10_ATOMIC_MUTATION_OWNER_HANDOFF_RACE.md) | Epoch-1/epoch-2 handoff race, stale-owner rejection, and exactly-once side effect
- [Concurrent atomic Host mutation deduplication](docs/DEVLOG_2026-12-10_ATOMIC_MUTATION_CONCURRENCY.md) | 16 concurrent duplicate requests, one Host side effect under the atomic idempotency contract
- [Atomic Host mutation observation validation](docs/DEVLOG_2026-12-10_ATOMIC_MUTATION_OBSERVE_VALIDATION.md) | Reject nil/canceled contexts and invalid requests or payloads before read-side Host observation
- [Durable staged-payload recovery fixture](docs/DEVLOG_2026-12-10_DURABLE_STAGED_PAYLOAD_RECOVERY_FIXTURE.md) | Reopen the file-backed staging store and WAL registry, reload the payload by OperationID, and verify the durable Host receipt is not republished
- [Nested typed-object array ReDim/Erase ownership](docs/DEVLOG_2026-12-10_NESTED_TYPED_OBJECT_ARRAY_REDIM_ERASE.md) | Preserve retained class instances, release truncated elements, and Erase nested dynamic array fields
- [Host Close reentrant cleanup finalization](docs/DEVLOG_2026-12-10_HOST_CLOSE_REENTRANT_FINALIZATION.md) | Preserve cleanup registered by Host Close and by reentrant Release callbacks during later cleanup retries; never repeat a successful Host Close
- [ByRef nested typed-object array writeback](docs/DEVLOG_2026-12-10_BYREF_NESTED_TYPED_OBJECT_ARRAY.md) | Forwarded ByRef replacement updates the nested UDT array and releases its final object owner
- [ByVal nested typed-object array isolation](docs/DEVLOG_2026-12-10_BYVAL_NESTED_TYPED_OBJECT_ARRAY.md) | Nested UDT object-array element replacement remains local to the ByVal snapshot
- [Mixed ByRef/ByVal nested UDT array semantics](docs/DEVLOG_2026-12-10_MIXED_NESTED_UDT_ARRAY_PASSING.md) | Same nested dynamic-array value passed through writable and snapshot parameters
- [Nested UDT array ByRef writeback](docs/DEVLOG_2026-12-10_NESTED_UDT_ARRAY_BYREF.md) | Nested record array-field mutation forwarded across procedure frames
- [Nested UDT array ByVal snapshot regression](docs/DEVLOG_2026-12-10_NESTED_UDT_ARRAY_BYVAL.md) | Recursive UDT 鈫?UDT 鈫?dynamic-array isolation at VBA call boundaries
- [Variable clone-cleanup batch panic handoff](docs/DEVLOG_2026-12-10_VARIABLE_CLONE_BATCH_PANIC.md) | Reentrant dedup, distinct-handle preservation, panic recovery, and FIFO retry
- [Variable completed clone-cleanup handoff](docs/DEVLOG_2026-12-10_VARIABLE_COMPLETED_CLONE_HANDOFF.md) | Prevent stale completed rollback handles from being re-queued
- [Context clone rollback panic handoff](docs/DEVLOG_2026-12-10_CONTEXT_CLONE_BATCH_PANIC.md) | Distinct callback-enqueued rollback handle, panic recovery, FIFO restoration, and token identity
- [Environment detached clone-batch panic regression](docs/DEVLOG_2026-12-10_ENVIRONMENT_DETACHED_CLONE_PANIC.md) | Reentrant same-handle deduplication, distinct-handle transfer, panic recovery, and FIFO retry restoration
- [Environment clone cleanup panic handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-10_ENVIRONMENT_CLONE_PANIC.md) | Current implementation, validation evidence, and next lifecycle audit
- [Class field access invocation leases](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLASS_FIELD_ACCESS_LEASES.md) | Direct scalar and indexed array field operations now participate in disposal admission
- [Class Static teardown admission and field ownership](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLASS_STATIC_TEARDOWN_ADMISSION.md) | Rejects new scopes during ordinary disposal, preserves Class_Terminate behavior, and synchronizes the fields pointer
- [Class Static concurrency regression coverage](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLASS_STATIC_CONCURRENCY_COVERAGE.md) | Same-key and distinct-key concurrent creation, expired-owner rejection, and CI runner diagnosis
- [Class Instance Static registry synchronization](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CLASS_STATIC_REGISTRY_SYNCHRONIZATION.md) | Serialize concurrent Static scope publication and disposal registry access
- [Checked Procedure Static Environment creation](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_CHECKED_PROCEDURE_STATIC_CREATION.md) | Reject expired owners before publishing persistent Static scopes
- [Activation frame Static-parent ownership fix](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_ACTIVATION_STATIC_PARENT_OWNERSHIP.md) | Align lexical lookup parent with Environment teardown ownership graph\n
- [Three-level Environment dependency regression](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_THREE_LEVEL_ENVIRONMENT_DEPENDENCY.md) | Parent-first Close, leaf retry, transitive ownership, and ordered ancestor teardown\n

- [Multi-pass sibling Environment cleanup status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_MULTI_PASS_SIBLING_ENVIRONMENT_CLEANUP.md) | Three sibling module scopes, independent retry budgets, aggregate blocker diagnostics, and shared-root retention\n\n| [Reentrant Host ByRef recovery enqueue status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-09_REENTRANT_BYREF_RECOVERY_ENQUEUE.md) | Regression for Host callbacks that enqueue new recovery obligations during an active batch |

| [Reentrant Host ByRef recovery enqueue plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-09_REENTRANT_BYREF_RECOVERY_ENQUEUE.md) | Failure-path and validation tasks for callback-enqueued recovery work |

| [Reentrant Host ByRef recovery handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-09_REENTRANT_BYREF_RECOVERY_ENQUEUE.md) | Current implementation and next validation steps |


- [StageArray recursive rollback and transaction integration plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-10_STAGEARRAY_RECURSIVE_ROLLBACK.md) | Partial nested Retain/rollback failure, panic/reentrancy, and ReadArray-to-Commit/Rollback acceptance criteria
- [Pending recursive clone cleanup handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-10_PENDING_RECURSIVE_CLONE_CLEANUP.md) | Adapter-owned retry handles across scalar/array Read and Stage operations

## Active ownership workstream

- [Cross-project Class object ownership handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-10_CROSS_PROJECT_CLASS_OWNERSHIP.md) | Separate Context-internal ownership from externally retained Class references; define Context.Close policy before changing disposal semantics.


- [Class ownership edge inventory](docs/CLASS_OWNERSHIP_EDGE_INVENTORY_2026-12-10.md) | Concrete source-level ownership edges and the owner-aware lease boundary for cross-project Class lifetime.

- [Owner-aware Variant clone design](docs/OWNER_AWARE_VARIANT_CLONE_DESIGN_2026-12-10.md) | Runtime clone call graph and backward-compatible owner-token propagation design.

- [Owner-aware Variant clone implementation](docs/OWNER_AWARE_VARIANT_CLONE_IMPLEMENTATION_2026-12-10.md) | Runtime owner-token primitive, opt-in clone API, and retryable lease tests.
- [Cross-project Class owner pin policy](docs/CROSS_PROJECT_CLASS_OWNER_PIN_POLICY_2026-12-10.md) | Defines how foreign Environment references pin the declaring Context and the required retryable Close barrier.


## 2026-12-10 Host array ownership follow-up

- [StageArray native lease status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-10_STAGEARRAY_NATIVE_LEASE.md) | Callback-scoped array and metadata-default lease ownership, failure retry, and panic coverage
- [StageArray native lease plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-10_STAGEARRAY_NATIVE_LEASE.md) | Regression completion and outstanding validation gates
- [StageArray ownership handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-10_STAGEARRAY_NATIVE_LEASE.md) | Next implementation boundary and CI evidence status
- [StageArray ownership devlog](docs/DEVLOG_2026-12-10_STAGEARRAY_NATIVE_LEASE_OWNERSHIP.md) | Contract and callback lifecycle details

## 2026-12-10 Nested UDT and object-array ownership follow-up

- [Nested UDT StageArray status](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-10_NESTED_UDT_STAGEARRAY.md) | Recursive UDT/object-array object-reference ownership coverage
- [Nested UDT StageArray plan](docs/DEVELOPMENT_PLAN_ADDENDUM_2026-12-10_NESTED_UDT_STAGEARRAY.md) | Partial-retain failure and end-to-end validation tasks
- [Nested UDT StageArray handoff](docs/SESSION_HANDOFF_ADDENDUM_2026-12-10_NESTED_UDT_STAGEARRAY.md) | Current coverage and next implementation boundary



### StageArray panic and native-release retry regression

- [StageArray callback panic + snapshot Release retry](host_argument_stage_array_panic_release_retry_test.go) | Injects a Host callback panic and a native Release failure in one StageArray call, then verifies the adapter preserves the cleanup obligation and blocks Host Close until retry succeeds.


## Latest StageArray regression

- [StageArray callback panic + Release retry regression](host_argument_stage_array_panic_release_retry_test.go) | Panic during Host StageArray plus failed callback-snapshot Release; verifies pending cleanup survives and Host Close waits for retry.


## Latest array transaction regression

- [Interpreter array mutation rollback](host_argument_transaction_external_conformance_test.go) | Mutates a ByRef array and its bounds in VBA, then raises a runtime error; verifies Host contents and metadata remain unchanged.

- [Staged array Commit failure](host_argument_transaction_external_conformance_test.go) | VBA mutates and resizes a ByRef array; a definitive Host Commit error must leave Host values and metadata unchanged without issuing Rollback.

- [Nested array Host ownership](host_argument_stage_array_ownership_test.go) | Host clones staged nested UDT/object references into persistent storage; adapter callback cleanup must not invalidate Host-owned leases.

- [Commit failure + Host-owned nested cleanup retry](host_argument_stage_array_ownership_test.go) | Verifies a definitive Commit error followed by a retryable Release failure in the Host's persistent nested UDT/object-array graph; adapter Close must remain retryable and idempotent.

- [Concurrent adapter Close barrier](host_argument_stage_array_ownership_test.go) | Holds the underlying Host Close callback while a second Close races; verifies rejection, no duplicate Host cleanup, and idempotence.

- [Close waits for active StageArray](host_argument_stage_array_ownership_test.go) | Blocks the Host staging callback and proves Close waits for the active operation before invoking Host cleanup.

- [Reentrant cleanup registration barrier](host_argument_stage_array_ownership_test.go) | Ensures a cleanup task registered during a detached Release retry is drained on a later Close pass before Host Close can run.

- [VBA String UTF-16 storage and indexing design](docs/DEVLOG_2026-12-10_BSTR_STRING_INDEXING_DESIGN.md) | Lossless BSTR representation, code-unit indexing, and migration acceptance criteria
- [Variant UTF-16 empty-payload clone preservation](docs/DEVLOG_2026-12-10_VARIANT_UTF16_EMPTY_CLONE.md) | Preserve allocated-empty versus nil UTF-16 storage through Variant.Clone


## 2026-12-11 鈥?Actions runner startup blocker

Run #22860 attempt 2 confirms both jobs failed before execution: runner_id=0, runner_name empty, steps=[], no logs, no artifacts; attempts 1 and 2 both show the same pattern. This is a runner/job startup or service-provisioning failure, not evidence of a Go test result. The workflow is active and points to `.github/workflows/ci.yml`. Go tests, race checks, vet, and Windows native tests remain unverified until GitHub assigns a runner and provides step results. See [CI validation isolation addendum](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_CI_VALIDATION_ISOLATION.md).


- [2026-12-11: Identity-safe temporary COM event sink leases](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_LEASE_IDENTITY.md)

- [2026-12-11: Event sink lease call-site migration](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_EVENT_SINK_LEASE_MIGRATION.md)

- [2026-12-11: STA/MTA Advise lease balance tests](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_MTA_ADVISE_LEASE_BALANCE.md)

- [2026-12-11: STA/MTA failed Advise cleanup propagation](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_MTA_ADVISE_FAILURE_CLEANUP.md)

- [2026-12-11: apartment-bound failed Advise cleanup retry](docs/DEVELOPMENT_STATUS_ADDENDUM_2026-12-11_STA_MTA_ADVISE_FAILURE_CLEANUP.md)
