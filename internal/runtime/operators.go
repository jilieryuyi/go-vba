package runtime

import (
    "math"
    "math/big"
)

const ErrNumberDivisionByZero = 11

func propagateBinary(left, right Variant) (Variant, bool, error) {
    if left.kind == NullKind || right.kind == NullKind { return Null(), true, nil }
    if left.kind == ErrorKind { return left.Clone(), true, nil }
    if right.kind == ErrorKind { return right.Clone(), true, nil }
    if left.kind == NothingKind || right.kind == NothingKind { return Variant{}, true, conversionError(ErrNumberObjectNotSet, "Object variable or With block variable not set", ErrObjectNotSet) }
    return Variant{}, false, nil
}

func numericOperation(left, right Variant, op byte) (Variant, error) {
    a, err := numericRat(left); if err != nil { return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err) }
    b, err := numericRat(right); if err != nil { return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err) }
    if op == '/' || op == '%' || op == 'd' {
        if b.Sign() == 0 { return Variant{}, conversionError(ErrNumberDivisionByZero, "Division by zero", ErrOverflow) }
    }
    if op == '+' { return numericResult(left, right, new(big.Rat).Add(a,b)) , nil }
    if op == '-' { return numericResult(left, right, new(big.Rat).Sub(a,b)) , nil }
    if op == '*' { return numericResult(left, right, new(big.Rat).Mul(a,b)) , nil }
    if op == '/' {
        result := new(big.Rat).Quo(a,b)
        f,_ := result.Float64(); if math.IsInf(f,0) { return Variant{}, conversionError(ErrNumberOverflow,"Overflow",ErrOverflow) }; return Double(f),nil
    }
    if op == 'd' || op == '%' {
        q := new(big.Int).Quo(a.Num(),a.Denom()); divisor := new(big.Int).Quo(b.Num(),b.Denom())
        if divisor.Sign()==0 { return Variant{}, conversionError(ErrNumberDivisionByZero,"Division by zero",ErrOverflow) }
        rem := new(big.Int).Rem(q,divisor)
        if op=='d' { if !q.IsInt64() || !divisor.IsInt64() { return Variant{},conversionError(ErrNumberOverflow,"Overflow",ErrOverflow) }; return LongLong(new(big.Int).Quo(q,divisor).Int64()),nil }
        return LongLong(rem.Int64()),nil
    }
    if op == '^' { af,_:=a.Float64(); bf,_:=b.Float64(); result:=math.Pow(af,bf); if math.IsNaN(result) || math.IsInf(result,0) { return Variant{},conversionError(ErrNumberOverflow,"Overflow",ErrOverflow) }; return Double(result),nil }
    return Variant{}, ErrTypeMismatch
}

func numericResult(left,right Variant, result *big.Rat) Variant {
    if left.kind==DecimalKind || right.kind==DecimalKind { value,err:=Decimal(result); if err==nil { return value }; f,_:=result.Float64(); return Double(f) }
    if left.kind==CurrencyKind && right.kind==CurrencyKind { scaled:=new(big.Rat).Mul(result,big.NewRat(10000,1)); n,err:=roundRatToInt64(scaled); if err==nil { return Currency(n) } }
    f,_:=result.Float64(); return Double(f)
}

func Add(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'+') }
func Sub(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'-') }
func Mul(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'*') }
func Div(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'/') }
func IDiv(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'d') }
func Mod(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'%') }
func Power(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; return numericOperation(left,right,'^') }
func Concat(left,right Variant)(Variant,error){ if v,ok,err:=propagateBinary(left,right); ok{return v,err}; a,err:=CStr(left); if err!=nil{return Variant{},err}; b,err:=CStr(right); if err!=nil{return Variant{},err}; as,_:=a.Text(); bs,_:=b.Text(); return String(as+bs),nil }