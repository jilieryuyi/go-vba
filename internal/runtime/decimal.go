package runtime

import (
	"math/big"
)

var maxDecimalCoefficient = func() *big.Int {
	value, _ := new(big.Int).SetString("79228162514264337593543950335", 10)
	return value
}()

var decimalPowers10 = func() []*big.Int {
	values := make([]*big.Int, 29)
	values[0] = big.NewInt(1)
	for i := 1; i < len(values); i++ {
		values[i] = new(big.Int).Mul(values[i-1], big.NewInt(10))
	}
	return values
}()

// normalizeDecimal rounds a rational value to the greatest supported scale
// (up to 28) whose signed 96-bit coefficient remains representable.
func normalizeDecimal(value *big.Rat) (*big.Rat, error) {
	if value == nil {
		return nil, ErrNilDecimal
	}
	for scale := 28; scale >= 0; scale-- {
		scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt(decimalPowers10[scale]))
		coefficient, err := roundRatToBigIntEven(scaled)
		if err != nil {
			return nil, err
		}
		if new(big.Int).Abs(new(big.Int).Set(coefficient)).Cmp(maxDecimalCoefficient) <= 0 {
			return new(big.Rat).SetFrac(coefficient, decimalPowers10[scale]), nil
		}
	}
	return nil, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
}

func roundRatToBigIntEven(value *big.Rat) (*big.Int, error) {
	if value == nil {
		return nil, ErrTypeMismatch
	}
	numerator := new(big.Int).Abs(new(big.Int).Set(value.Num()))
	denominator := new(big.Int).Set(value.Denom())
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(numerator, denominator, remainder)
	comparison := new(big.Int).Lsh(remainder, 1).Cmp(denominator)
	if comparison > 0 || (comparison == 0 && quotient.Bit(0) == 1) {
		quotient.Add(quotient, big.NewInt(1))
	}
	if value.Sign() < 0 {
		quotient.Neg(quotient)
	}
	return quotient, nil
}
