package runtime

// Like evaluates the VBA Like pattern operator over canonical UTF-16 BSTR
// code units. This avoids converting isolated surrogates through Go strings.
// Locale-specific collation remains a host policy.
func Like(value, pattern Variant, mode CompareMode) (Variant, error) {
	if mode > CompareText {
		return Variant{}, ErrTypeMismatch
	}
	if propagated, ok, err := propagateBinary(value, pattern); ok {
		return propagated, err
	}
	value, err := Convert(value, StringKind)
	if err != nil {
		return Variant{}, err
	}
	pattern, err = Convert(pattern, StringKind)
	if err != nil {
		return Variant{}, err
	}
	valueUnits, err := value.TextUTF16()
	if err != nil {
		return Variant{}, err
	}
	patternUnits, err := pattern.TextUTF16()
	if err != nil {
		return Variant{}, err
	}
	tokens, err := parseLikePattern(patternUnits)
	if err != nil {
		return Variant{}, err
	}
	return Boolean(matchLikeUTF16(valueUnits, tokens, mode)), nil
}

type likeTokenKind uint8

const (
	likeLiteral likeTokenKind = iota
	likeAny
	likeMany
	likeDigit
	likeClass
)

type likeRange struct {
	first uint16
	last  uint16
}

type likeToken struct {
	kind    likeTokenKind
	unit    uint16
	ranges  []likeRange
	negated bool
}

func parseLikePattern(pattern []uint16) ([]likeToken, error) {
	tokens := make([]likeToken, 0, len(pattern))
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			if len(tokens) == 0 || tokens[len(tokens)-1].kind != likeMany {
				tokens = append(tokens, likeToken{kind: likeMany})
			}
		case '?':
			tokens = append(tokens, likeToken{kind: likeAny})
		case '#':
			tokens = append(tokens, likeToken{kind: likeDigit})
		case '[':
			token, next, err := parseLikeClass(pattern, i+1)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token)
			i = next
		default:
			tokens = append(tokens, likeToken{kind: likeLiteral, unit: pattern[i]})
		}
	}
	return tokens, nil
}

func parseLikeClass(pattern []uint16, start int) (likeToken, int, error) {
	invalid := func() (likeToken, int, error) {
		return likeToken{}, 0, conversionError(ErrNumberInvalidPatternString, "Invalid pattern string", ErrInvalidPatternString)
	}
	if start >= len(pattern) {
		return invalid()
	}
	token := likeToken{kind: likeClass}
	if pattern[start] == '!' {
		token.negated = true
		start++
	}
	if start >= len(pattern) {
		return invalid()
	}
	// VBA permits a closing bracket as a literal when it is the first
	// character in the class (for example, []] and [!]]). Consume it before
	// scanning for the class terminator.
	if pattern[start] == ']' {
		token.ranges = append(token.ranges, likeRange{first: ']', last: ']'})
		start++
	}
	for i := start; i < len(pattern) && pattern[i] != ']'; {
		first := pattern[i]
		i++
		last := first
		if i+1 < len(pattern) && pattern[i] == '-' && pattern[i+1] != ']' {
			last = pattern[i+1]
			i += 2
			if last < first {
				return invalid()
			}
		}
		token.ranges = append(token.ranges, likeRange{first: first, last: last})
	}
	if len(token.ranges) == 0 || iEnd(pattern, start) < 0 {
		return invalid()
	}
	return token, iEnd(pattern, start), nil
}

func iEnd(pattern []uint16, start int) int {
	for i := start; i < len(pattern); i++ {
		if pattern[i] == ']' {
			return i
		}
	}
	return -1
}

func matchLikeUTF16(value []uint16, tokens []likeToken, mode CompareMode) bool {
	type state struct{ value, token int }
	memo := make(map[state]bool)
	known := make(map[state]bool)
	var match func(int, int) bool
	match = func(valueIndex, tokenIndex int) bool {
		key := state{value: valueIndex, token: tokenIndex}
		if known[key] {
			return memo[key]
		}
		known[key] = true
		result := false
		if tokenIndex == len(tokens) {
			result = valueIndex == len(value)
		} else {
			token := tokens[tokenIndex]
			switch token.kind {
			case likeMany:
				result = match(valueIndex, tokenIndex+1)
				if !result && valueIndex < len(value) {
					result = match(valueIndex+1, tokenIndex)
				}
			case likeAny:
				result = valueIndex < len(value) && match(valueIndex+1, tokenIndex+1)
			case likeDigit:
				result = valueIndex < len(value) && value[valueIndex] >= '0' && value[valueIndex] <= '9' && match(valueIndex+1, tokenIndex+1)
			case likeLiteral:
				result = valueIndex < len(value) && likeUnitsEqual(value[valueIndex], token.unit, mode) && match(valueIndex+1, tokenIndex+1)
			case likeClass:
				if valueIndex < len(value) {
					contained := false
					for _, item := range token.ranges {
						candidate, first, last := value[valueIndex], item.first, item.last
						if mode == CompareText {
							candidate = foldLikeUnit(candidate)
							first = foldLikeUnit(first)
							last = foldLikeUnit(last)
							if first > last {
								first, last = last, first
							}
						}
						if candidate >= first && candidate <= last {
							contained = true
							break
						}
					}
					if token.negated {
						contained = !contained
					}
					result = contained && match(valueIndex+1, tokenIndex+1)
				}
			}
		}
		memo[key] = result
		return result
	}
	return match(0, 0)
}

func likeUnitsEqual(left, right uint16, mode CompareMode) bool {
	if mode == CompareText {
		return foldLikeUnit(left) == foldLikeUnit(right)
	}
	return left == right
}

func foldLikeUnit(unit uint16) uint16 {
	if unit >= 0xD800 && unit <= 0xDFFF {
		return unit
	}
	folded := foldUTF16ForCompare([]uint16{unit})
	if len(folded) == 1 {
		return folded[0]
	}
	return unit
}
