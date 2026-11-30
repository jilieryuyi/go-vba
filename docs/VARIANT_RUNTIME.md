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
