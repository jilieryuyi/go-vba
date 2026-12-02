# Variant Runtime Design

## Purpose

The runtime value layer represents VBA values independently of any Office application. It must preserve VBA subtype identity and special-value distinctions rather than treating every value as a Go interface or relying on Go's implicit conversions.

## Representation contract

A `Variant` is a tagged value. The initial tag set is:

| VBA value category | Runtime tag | Representation |
|---|---|---|
| Empty | `Empty` | no payload |
| Null | `Null` | no payload |
| Nothing | `Nothing` | no payload; distinct from a nil host object |
| Error / CVErr | `Error` | signed 32-bit error code |
| Boolean | `Boolean` | bool |
| Byte | `Byte` | unsigned 8-bit domain |
| Integer / Long / LongLong / LongPtr | distinct tags | signed integer payload |
| Single / Double | distinct tags | IEEE-754 payload |
| Currency | `Currency` | signed integer scaled by 10,000 |
| Decimal | `Decimal` | exact rational payload; a Variant subtype, not a legal `As Decimal` declaration |
| Date | `Date` | time value; OLE Automation serial conversion is a separate operation |
| String | `String` | immutable Go string |
| Object | `Object` | opaque host-owned reference |
| Array | `Array` | language-owned Variant sequence in this initial layer |
| UDT | `UserDefined` | named field map in this initial layer |

The tag is observable through `Kind()`; payload fields remain private. Constructors enforce the tag/payload relationship. Decimal, arrays and UDT fields are copied on construction and retrieval. Host objects retain identity and are never cloned by the language core.

## Semantic boundaries

- `Empty`, `Null`, `Nothing` and `Error` are separate values. No truthiness or implicit conversion is inferred from their tags.
- Scalar equality is subtype-sensitive in this initial API. It is not VBA's general `=` operator and must not be used as a substitute for coercion-aware expression evaluation.
- Array and UDT comparison, object identity, default members, late binding and host member access are deferred to later semantic/runtime operations.
- Currency uses a scaled integer to preserve four decimal places. Overflow and rounding rules belong to explicit conversion/arithmetic operations.
- Decimal uses `math/big.Rat` to avoid binary floating-point loss. VBA Decimal's precision and scale limits must be enforced by later Decimal operations; this representation alone does not claim full Decimal compatibility.
- Date stores an instant-like Go time value. VBA/OLE Automation date serials, negative date behavior, timezone policy and locale parsing are not implemented here.
- LongPtr is a distinct tag, but target bitness and overflow validation are deferred to execution configuration.
- Object is an opaque interface boundary. No Office-specific types or dependencies are introduced.

## Initial implementation

The first runtime increment provides tags, constructors, checked scalar accessors, defensive copies for Decimal/Array/UDT payloads, and limited scalar equality. It intentionally does not implement conversions, arithmetic, variable storage, ByRef, array bounds, UDT layout or host dispatch.

## Next steps

1. Define VBA coercion/error behavior for Empty, Null, Nothing and Error.
2. Add explicit numeric conversion functions with overflow and rounding tests.
3. Implement OLE Automation Date conversion and establish timezone/locale policy.
4. Add array dimensions/bounds and UDT declaration-backed field layouts.
5. Add storage locations and ByRef aliasing without coupling to host objects.


## Explicit conversion layer (initial subset)

`internal/runtime/coercion.go` adds `Convert(value, target)` and a structured `RuntimeError` carrying VBA-style error numbers:

- Error 94 is used for conversion from Null (Invalid use of Null).
- Error 91 is used for conversion from Nothing (Object variable or With block variable not set).
- Error 13 is used for unsupported or invalid conversions (Type mismatch); numeric range failures use VBA error 6 (Overflow).
- Empty converts to numeric zero, Boolean False, and an empty String in the supported conversion paths.
- Boolean numeric representation follows VBA's -1/0 convention.
- Integer conversions use exact rational arithmetic and round midpoint values to even; Byte, Integer and Long enforce their storage ranges.
- Currency scales by 10,000 and rounds midpoint values to even, with signed 64-bit range enforcement.
- Decimal conversion preserves exact rational input. It does not yet enforce VBA Decimal's precision/scale envelope.
- String parsing is invariant-culture and intentionally does not claim locale-sensitive VBA behavior.

Named entry points are now exposed for CByte, CInt, CLng, CLngLng, CLngPtr, CSng, CDbl, CCur, CDec, CBool and CStr. CDate remains deferred until OLE Automation Date semantics are implemented. These entry points currently share the same limited conversion core and do not yet reproduce every edge case of the corresponding VBA built-ins or the implicit coercion rules of every operator. Date conversion, Null propagation in expression evaluation, Error propagation, object default properties and locale-aware conversion remain unimplemented.


## OLE Automation Date and CDate (initial subset)

`internal/runtime/date.go` implements the serial conversion boundary independently of `time.Time.Unix()` timestamps:

- The serial epoch is 1899-12-30. Whole-day offsets and the absolute fractional day are handled separately; negative serials therefore retain the OLE Automation time-of-day convention (for example, -1.25 means the prior day at 06:00).
- Fractions are rounded to millisecond precision. `DateFromOADate` validates finite input and the supported Automation date range.
- `DateToOADate` reads civil clock fields and ignores the Go location/offset. The returned Date uses UTC only as a neutral storage convention; VBA Date itself has no timezone.
- `CDate` is exposed through `Convert(..., DateKind)`. Empty maps to serial zero; numeric values are interpreted as Automation serials.
- String parsing is deliberately restricted to unambiguous ISO-style forms (`YYYY-MM-DD` and ISO date/time variants). Locale-dependent forms such as `02/03/2024` are rejected rather than guessed.

OLE Automation serials are not a reversible textual representation: -0.5 and +0.5 identify the same civil date/time, and conversion back emits the canonical positive half-day serial. This is a deliberately bounded implementation; locale-aware parsing, Date-to-String formatting, VBA date arithmetic and reference-environment differential validation remain open.


## VBA Decimal numeric envelope (initial implementation)

`Decimal` construction now passes through `normalizeDecimal` in `internal/runtime/decimal.go`:

- The coefficient is bounded by the unsigned 96-bit maximum `79228162514264337593543950335`; the sign is stored by the rational numerator.
- Scale is limited to 28 decimal places. Values are rounded using midpoint-to-even, consistent with the conversion policy used by the current numeric runtime subset.
- When a value cannot fit at scale 28, the implementation reduces scale until the rounded coefficient fits. Values that cannot fit even at scale zero return VBA overflow error 6.
- `Decimal` and `CDec` share this normalization path, so values cannot bypass the envelope through the public constructor.

The payload remains a `big.Rat` for exact finite-decimal representation after normalization; it is not a native 96-bit storage implementation. Binary floating-point inputs are converted from their exact binary rational value before quantization. Differential checks against Microsoft VBA are still required to confirm every CDec rounding and scale-selection edge case.


## Variant arithmetic operators (initial subset)

`internal/runtime/operators.go` introduces host-independent entry points `Add`, `Sub`, `Mul`, `Div`, `IDiv`, `Mod`, `Power` and `Concat`.

- Numeric operands are read through the existing exact-rational conversion path. Decimal participation retains the Decimal subtype and therefore enforces its current precision envelope; Currency + Currency and Currency - Currency / multiplication paths retain Currency where the scaled result fits. Other arithmetic results currently use Double.
- `/` and `^` return Double. `\`-style integer division is exposed as `IDiv`; `Mod` and `IDiv` first round operands to integers using the runtime's current midpoint-to-even primitive. Division by zero maps to runtime error 11.
- Null propagates as Null. Error values propagate without losing their error code. Nothing produces error 91. `Concat` converts supported operands through `CStr`; Empty therefore contributes an empty string.

This is an initial operator layer, not full VBA expression semantics. In particular, VBA's complete subtype promotion matrix, `+` string/date coercion, locale-aware comparison, Decimal/Currency overflow and rounding details, `Power` edge cases, and exact `IDiv`/`Mod` behavior still require reference-environment differential tests. The parser/evaluator has not yet been wired to these functions.


## Variant comparisons and binary dispatch (initial subset)

`internal/runtime/comparison.go` adds `CompareValues(left, right, op, mode)` and the shared `EvalBinary(op, left, right, mode)` dispatcher. Relational operations cover equality, inequality, less/less-equal, greater/greater-equal. The dispatcher routes the arithmetic and concatenation primitives introduced earlier as well as these comparisons.

- Numeric scalar subtypes compare by numeric value rather than requiring identical Variant tags. The current numeric conversion path therefore gives Boolean its VBA -1/0 representation and Empty numeric zero.
- Two String values compare lexically. `CompareBinary` is case-sensitive; `CompareText` currently applies Unicode lower-casing, not locale-aware collation.
- Two Date values compare by civil date/time. Date compared with a numeric scalar uses its OLE Automation serial value.
- Null propagates as Null; Error propagates with its code; Nothing raises error 91. Arrays, UDTs and objects are not comparable in this subset.

This implementation is deliberately bounded. Mixed string/numeric/date coercion follows only the current invariant numeric parser, not complete VBA implicit-conversion rules. `Option Compare` is not yet connected to module execution context; locale-aware text comparison, object identity/default members, array/UDT comparison and Microsoft VBA differential validation remain outstanding. `EvalBinary` currently excludes `And`, `Or`, `Xor`, `Eqv`, `Imp` and `Is` until their distinct semantics are modeled.
\n\n## VBA 逻辑运算与一元 Not（初始子集）\n\n新增 `LogicalBinary`，覆盖 `And`、`Or`、`Xor`、`Eqv`、`Imp`；新增 `EvalUnary(UnaryNot, value)`。这些运算不是 Go 风格短路运算：当前实现按 VBA Boolean 的 -1/0 约定执行位运算。两个 Boolean 操作数返回 Boolean；整数型操作数（Byte、Integer、Long、LongLong、LongPtr）返回 LongLong。\n\n当前明确限制输入范围：不接受 Single/Double、Currency、Decimal、String、Date、Array、UDT 或 Object 的隐式转换；Null 目前统一传播为 Null，Error 保留错误码，Nothing 产生错误 91。Null 与确定值组合时的 VBA 特殊逻辑结果尚未完成参考环境验证，因此暂不实现三值逻辑简化。逻辑运算已纳入 `BinaryOperator` / `EvalBinary`；一元 `Not` 通过独立 `UnaryOperator` / `EvalUnary` 暴露。\n\n测试覆盖 Boolean 真值表、整数位运算、Not、Null/Error/Nothing 和不支持类型。该实现只证明受限子集的 Go 行为，不代表完整 VBA Variant 逻辑兼容；仍需 Microsoft VBA 差分测试、精确子类型提升规则及 AST evaluator 接入。\n

## 对象身份比较 Is（首版）

新增 `ObjectIs(left, right)`，并通过 `BinaryIs` 接入 `EvalBinary`。该运算比较对象引用身份，不读取或比较宿主对象字段；同一指针的两个 Variant 返回 True，即使两个不同对象的字段内容相同也返回 False。Nothing Is Nothing 返回 True，Nothing 与已赋值对象引用比较返回 False。

为避免把 Go 值相等误当作对象身份，当前 Host Adapter 对象必须由非 nil 指针承载；值类型对象返回不可比较错误。通过 `ObjectValue` 传入的 typed-nil 指针会规范化为 Nothing。非对象、非 Nothing 操作数返回类型不匹配。该约束是当前运行时的明确边界，不代表已经实现 Class Module 实例化、对象变量存储、ByRef 或宿主对象生命周期管理。


## Date Variant 字符串与数值强制转换（扩展子集）

`Convert(Date, StringKind)` / `CStr(Date)` 现在输出稳定的 `YYYY-MM-DD HH:mm:ss` 文本；该格式是当前 invariant runtime 的确定性表示，不是本地化 VBA `CStr(Date)` 的最终行为。Date 转换为 Double、Single、Currency、Decimal 及整数数值类型时，先通过 `DateToOADate` 转换为 OLE Automation serial，再沿用现有数值转换、银行家舍入和溢出规则。因此可表达 `CDbl(Date)` 一类常见转换，但仍缺少宿主 Locale Provider 和 Microsoft VBA 差分测试。


\n\n## Format section parsing（初始词法子集）\n\n数值 `Format` 的 section 扫描已不再直接按分号切割：只在引号外拆分 `;`，跳过反斜杠转义字符，并识别双引号转义。数值占位符 `0` / `#` 的定位会忽略引号和转义字面量；前后缀字面量会移除引号并还原转义字符。日期格式的引号字面量也支持双引号转义。当前仍未实现完整格式语法、错误格式诊断、条件/颜色 section、科学计数法和区域化分隔符。\n