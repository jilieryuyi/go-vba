# 2026-12-03 开发增量：文件查询函数 Err.Number 集成回归

- 新增 `internal/interpreter/builtin_file_io_err_integration_test.go`，覆盖 EOF/LOF/Loc/Seek 查询函数在文件号无效或未打开时的 Err.Number。
- 扩展源码级错误矩阵：Print #、Write #、Close #、Line Input #、Input # 对未打开文件号的错误均验证进入 VBA `Err.Number` 状态，预期编号 52。
- 通过 VBA 源码执行入口与 `On Error Resume Next`，覆盖 `EOF(0)`、未打开文件上的 `EOF/LOF/Loc/Seek`。
- 统一断言 `Err.Number = 52`（Bad file name or number），验证内置文件查询函数错误能够进入 VBA 的 Err 状态，而不只是 Go 层返回错误。
- 代码测试提交：`40c6170cd310dcd52c9dcac2d6a979b250ed6175`。
- 验收状态：尚未执行本地 Go 工具链；必须等待 Go 1.23 Runner 实际执行 `gofmt`、`go test ./...`、`go vet ./...`。提交本身不构成测试通过证据。
- 下一步：继续扩展 Get/Put、EOF/短读/短写和访问模式错误矩阵；检查 Provider cause 是否稳定映射到 Err.Number/Description，并以 Go 1.23 CI 的真实 Runner 结果作为验收依据。


## Get/Put 错误边界补充

- 修复 binary_file_io_test.go 中重复声明的 TestRandomRecordOffsetRejectsOverflow，将最大 int64 记录号溢出验证和正常偏移验证合并到唯一测试中。
- 新增语句级错误处理回归：Binary Get 读取不足映射为 VBA 62（Input past end）；Binary Put 对只读文件写入映射为 VBA 54（Bad file mode）。
- 既有 Get/Put 源码级测试已覆盖 Binary/Random 标量、定长数组、多维数组、Variant、动态数组描述符及显式 UDT 布局；本轮不重复计入这些既有能力。
- GitHub Actions 本轮仍在 Job 创建后立即失败：runner_id=0、runner_name 为空、steps=[]。没有 Runner 实际执行，不能据此判断测试通过或失败；本轮 Go 测试尚未获得有效 CI 验收。
- 本轮未增加功能完成项；总体登记进度仍为 342/523（约 65.4%）。


## Binary/Random Put 短写诊断

- `PutFileBytes` 与 `PutFileRecord` 在底层 Writer 返回 `n < len(data), nil` 时，继续通过 `io.ErrShortWrite` 保持 VBA 61 映射，同时补充实际写入字节数、目标字节数和 Random 记录号上下文。
- 新增 Binary Put 与 Random Put 的短写 Provider 回归测试，验证 `errors.Is(err, io.ErrShortWrite)`、诊断文本和 `MapExecutionError` 的 VBA 61 映射。
- 本轮属于文件 I/O 错误可诊断性与回归覆盖增强，不计入新的语言功能完成项；登记进度维持 342/523（约 65.4%）。


## Binary/Random I/O 部分读写错误上下文

- 对 Binary Get 与 Random Get 的 io.ReadFull 错误补充实际读取字节数与目标字节数；Random 模式同时保留记录号。
- 对 Binary Put 与 Random Put 的 Writer 同时返回部分写入和 Provider error 的情况补充实际写入字节数；仍使用 %w 保留底层错误链，不改变既有 VBA 错误映射策略。
- 新增四组回归：Binary/Random 部分读取字节数、Binary/Random 部分写入时 Provider cause 可由 errors.Is 识别且诊断包含记录/字节上下文。
- 本轮不增加语言功能完成项；等待 Go 1.23 CI 的 gofmt、go test ./...、go vet ./... 实际执行后再评估任务状态。


## Binary/Random Put 短写入 Err.Number 端到端覆盖

- 新增源码级测试 TestGetPutShortWriteErrorsReachVBAErrNumber，覆盖 Binary Put 与 Random Put 在 Provider 返回短写入（n<len(data), nil）时的完整错误路径。
- 测试经过 Parser/Interpreter 执行 Open 与 Put，并通过 On Error Resume Next 读取 Err.Number，预期 61（Disk full）。
- Random 模式 Len=4，与 Long 的序列化宽度一致。
- 提交：b6c3c84afc6840b0ac3063eef9e795bb36880e5c、2cd9f475f95b6c135e10f71bfdc9f20e0cdcdbce、b98fd67ca4e1386636310a96983ac243c955a517。
- 测试待 Go 1.23 CI Runner 实际执行；不将未执行测试计入验收。


### 后续修订与 CI 复查

- 将 Get/Put 端到端测试中的 Go 源码换行转义修正为实际换行，避免测试输入包含字面量反斜杠+n。
- 修正 Random Put 用例 Len=4，使其与 Long 序列化长度一致，确保测试能进入 Provider Writer 短写分支。
- 清理测试表误插入文本并整理 Binary/Random I/O 实现与测试文件格式。
- 修订提交：241555431e4f153e39edb30dabfe7c68803e9f2a（测试源码换行）、9fddc9f43d30050fd756275a9e7c701d42d85203（实现格式）、2f65e78b18a371a9f0f813addb74ca6de5f4e510（测试 import 格式）。
- Go 1.23 Run 47077466011 仍为 failure，Job steps=null、logs_url=null；无 Runner 执行证据。新测试未得到真实编译或运行结果，不计入已验收任务。


## 2026-12-03 — Sequential Write 部分写入诊断（待验收）

- 修改 internal/interpreter/builtin_file_io.go 的 WriteFileNumber：Provider 返回部分写入并附带错误时，错误信息包含文件号、已写入字节数和目标字节数，并通过 %w 保留 Provider 原始错误。
- Provider 返回 n<len(data)、err=nil 时，统一包装 io.ErrShortWrite，同时保留实际写入计数；MapExecutionError 仍可映射 VBA 61（Disk full）。
- 新增两组回归：短写入映射 VBA 61；Provider 部分写入错误通过 errors.Is 保留 cause 且诊断包含字节计数。该公共底层路径覆盖 Print # / Write # 的写入诊断。
- 实现提交：c2bbe80364f170dbbaf5149aaef12d4e841afe6e；测试提交：9ada2750594ad4754bab3238b58339a738725c60。
- 本批尚未取得 CI workflow run（查询为空）；不宣称 gofmt、go test ./... 或 go vet ./... 已通过，不增加完成任务数。登记进度保持 342/524（约 65.3%）。


## 2026-12-03 — Print # / Write # 短写入 Err.Number 覆盖（待验收）

- 新增 TestSequentialPrintWriteShortWritesReachVBAErrNumber，通过 VBA 源码打开 Output 文件并分别执行 Print #、Write #；将 Provider stream 替换为短写入实现，在 On Error Resume Next 后验证 Err.Number = 61。
- 测试覆盖 WriteFileNumber 公共底层写入路径的两种语言语句入口，确保 Print # / Write # 能继承部分写入诊断及 Disk full 错误映射。
- 测试提交：9c4259a2f74cc0446e4f8c036305c68bc78c1a48。
- 最新 Actions Run 47078122556 仍然 Job failure，Job 144154628219 的 steps=null、logs_url=null；没有 Runner 实际执行证据。不能据此判断新测试源码失败或通过。
- 总体登记进度保持 342/524（约 65.3%），新测试未计入已验收任务。


## 2026-12-03 — 显式布局 UDT 文件 codec（实现层，待 Office 差分验收）

- 新增 internal/interpreter/vba_udt_file_codec.go：使用 Host/VBA 布局解析器提供的字段偏移、字段 Kind 和记录总长编码/解码 UDT；不使用 Go struct 内存布局，也不自行猜测 Office 对齐规则。
- 当前 codec 支持固定宽度标量字段，保留 UDT 类型名与 destination identity；支持显式 padding；校验字段重名、字段区间越界、字段重叠、值/布局类型不一致及截断记录。
- 新增 vba_binary_codec_test.go 测试：显式偏移与 padding 往返、UDT identity 保留、重叠/越界/重复字段拒绝、类型不匹配及截断记录拒绝。
- 代码提交：e5eec44（codec）、7af18c7（测试）。尚未接入 VBA Put/Get 语句执行链；尚未使用 Microsoft Office 实测确认具体 UDT 字段偏移/对齐，也不覆盖固定长度 String、数组字段、嵌套 UDT、指针/对象字段。
- 该工作属于 codec 基础能力，不登记为完整 UDT 文件 I/O 兼容项；总体验收进度保持 342/524（约 65.3%）。