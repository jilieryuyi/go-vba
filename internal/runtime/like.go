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
	// Keep only the previous and current value rows. This avoids recursive
	// backtracking (and its input-proportional call stack) for long BSTRs.
	previous := make([]bool, len(tokens)+1)
	current := make([]bool, len(tokens)+1)
	previous[0] = true
	for tokenIndex, token := range tokens {
		if token.kind == likeMany {
			previous[tokenIndex+1] = previous[tokenIndex]
		}
	}

	for _, unit := range value {
		current[0] = false
		for tokenIndex, token := range tokens {
			switch token.kind {
			case likeMany:
				// Either the wildcard consumes no new unit, or it consumes
				// this unit and remains active.
				current[tokenIndex+1] = current[tokenIndex] || previous[tokenIndex+1]
			default:
				current[tokenIndex+1] = previous[tokenIndex] && likeTokenMatchesUnit(token, unit, mode)
			}
		}
		previous, current = current, previous
	}
	return previous[len(tokens)]
}

func likeTokenMatchesUnit(token likeToken, unit uint16, mode CompareMode) bool {
	switch token.kind {
	case likeAny:
		return true
	case likeDigit:
		return unit >= '0' && unit <= '9'
	case likeLiteral:
		return likeUnitsEqual(unit, token.unit, mode)
	case likeClass:
		contained := false
		for _, item := range token.ranges {
			candidate, first, last := unit, item.first, item.last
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
			return !contained
		}
		return contained
	default:
		return false
	}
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
