package runtime

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode"
)

var (
	ErrDictionaryKeyExists   = errors.New("Scripting.Dictionary key already exists")
	ErrDictionaryKeyMissing  = errors.New("Scripting.Dictionary key not found")
	ErrDictionaryCompareMode = errors.New("Scripting.Dictionary CompareMode cannot be changed after adding data")
	ErrDictionaryCompareModeUnsupported = errors.New("unsupported Scripting.Dictionary CompareMode")
)

// Dictionary implements the host-independent core of Scripting.Dictionary.
// Keys retain insertion order for Keys(), Items(), and For Each.
type Dictionary struct {
	mu          sync.RWMutex
	keys        []Variant
	values      map[string]Variant
	compareMode int32
}

const (
	DictionaryCompareBinary int32 = 0
	DictionaryCompareText   int32 = 1
	// Database comparison depends on Microsoft Access and a database collation.
	DictionaryCompareDatabase int32 = 2
)

func NewDictionary() *Dictionary {
	return &Dictionary{values: make(map[string]Variant)}
}

func (d *Dictionary) Count() int {
	if d == nil {
		return 0
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.keys)
}

// unicodeFoldKey creates a canonical key for Unicode simple case folding.
// It matches the equivalence classes used by strings.EqualFold, unlike
// strings.ToLower (for example, Kelvin sign and ASCII k fold together).
func unicodeFoldKey(value string) string {
	var folded strings.Builder
	folded.Grow(len(value))
	for _, r := range value {
		minimum := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < minimum {
				minimum = next
			}
		}
		folded.WriteRune(minimum)
	}
	return folded.String()
}

func (d *Dictionary) key(value Variant) (string, error) {
	if value.Kind() == ArrayKind || value.Kind() == ObjectKind || value.Kind() == NothingKind {
		return "", fmt.Errorf("invalid Dictionary key type")
	}
	text, err := CStr(value)
	if err != nil {
		return "", err
	}
	key, err := text.Text()
	if err != nil {
		return "", err
	}
	if d.compareMode == DictionaryCompareText {
		key = unicodeFoldKey(key)
	}
	return key, nil
}

func (d *Dictionary) Add(key, value Variant) error {
	if d == nil {
		return ErrDictionaryKeyMissing
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	normalized, err := d.key(key)
	if err != nil {
		return err
	}
	if _, exists := d.values[normalized]; exists {
		return fmt.Errorf("%w: %s", ErrDictionaryKeyExists, normalized)
	}
	d.keys = append(d.keys, key.Clone())
	d.values[normalized] = value.Clone()
	return nil
}

func (d *Dictionary) Exists(key Variant) (bool, error) {
	if d == nil {
		return false, ErrDictionaryKeyMissing
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	normalized, err := d.key(key)
	if err != nil {
		return false, err
	}
	_, exists := d.values[normalized]
	return exists, nil
}

func (d *Dictionary) Item(key Variant) (Variant, error) {
	if d == nil {
		return Variant{}, ErrDictionaryKeyMissing
	}
	// Scripting.Dictionary.Item is a read/write default property: requesting a
	// missing key creates that entry with an Empty value.
	d.mu.Lock()
	defer d.mu.Unlock()
	normalized, err := d.key(key)
	if err != nil {
		return Variant{}, err
	}
	value, exists := d.values[normalized]
	if !exists {
		value = Empty()
		d.keys = append(d.keys, key.Clone())
		d.values[normalized] = value
	}
	return value.Clone(), nil
}

func (d *Dictionary) SetItem(key, value Variant) error {
	if d == nil {
		return ErrDictionaryKeyMissing
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	normalized, err := d.key(key)
	if err != nil {
		return err
	}
	if _, exists := d.values[normalized]; !exists {
		d.keys = append(d.keys, key.Clone())
	}
	d.values[normalized] = value.Clone()
	return nil
}

// SetKey renames an existing key without changing its associated item or
// insertion position. Key lookup and collision checks use the active CompareMode.
func (d *Dictionary) SetKey(oldKey, newKey Variant) error {
	if d == nil {
		return ErrDictionaryKeyMissing
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	oldNormalized, err := d.key(oldKey)
	if err != nil {
		return err
	}
	newNormalized, err := d.key(newKey)
	if err != nil {
		return err
	}
	value, exists := d.values[oldNormalized]
	if !exists {
		return fmt.Errorf("%w: %s", ErrDictionaryKeyMissing, oldNormalized)
	}
	if oldNormalized != newNormalized {
		if _, collision := d.values[newNormalized]; collision {
			return fmt.Errorf("%w: %s", ErrDictionaryKeyExists, newNormalized)
		}
	}

	position := -1
	for i, existing := range d.keys {
		normalized, keyErr := d.key(existing)
		if keyErr == nil && normalized == oldNormalized {
			position = i
			break
		}
	}
	if position < 0 {
		return fmt.Errorf("%w: %s", ErrDictionaryKeyMissing, oldNormalized)
	}

	delete(d.values, oldNormalized)
	d.values[newNormalized] = value
	d.keys[position] = newKey.Clone()
	return nil
}

func (d *Dictionary) Remove(key Variant) error {
	if d == nil {
		return ErrDictionaryKeyMissing
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	normalized, err := d.key(key)
	if err != nil {
		return err
	}
	if _, exists := d.values[normalized]; !exists {
		return fmt.Errorf("%w: %s", ErrDictionaryKeyMissing, normalized)
	}
	delete(d.values, normalized)
	for i, existing := range d.keys {
		existingKey, keyErr := d.key(existing)
		if keyErr == nil && existingKey == normalized {
			d.keys = append(d.keys[:i], d.keys[i+1:]...)
			break
		}
	}
	return nil
}

func (d *Dictionary) RemoveAll() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.keys = nil
	d.values = make(map[string]Variant)
}

func (d *Dictionary) Keys() Variant {
	if d == nil {
		return Array(nil)
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	values := make([]Variant, len(d.keys))
	for i := range d.keys {
		values[i] = d.keys[i].Clone()
	}
	return Array(values)
}

func (d *Dictionary) Items() Variant {
	if d == nil {
		return Array(nil)
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	values := make([]Variant, 0, len(d.keys))
	for _, key := range d.keys {
		normalized, err := d.key(key)
		if err != nil {
			continue
		}
		values = append(values, d.values[normalized].Clone())
	}
	return Array(values)
}

func (d *Dictionary) CompareMode() int32 {
	if d == nil {
		return 0
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.compareMode
}

func (d *Dictionary) SetCompareMode(mode int32) error {
	if d == nil {
		return ErrDictionaryCompareMode
	}
	if mode != DictionaryCompareBinary && mode != DictionaryCompareText {
		// vbUseCompareOption (-1), vbDatabaseCompare (2), and LCID values
		// greater than 2 need host/module locale services that the portable
		// runtime does not currently provide.
		return fmt.Errorf("%w: %d", ErrDictionaryCompareModeUnsupported, mode)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.keys) != 0 {
		return ErrDictionaryCompareMode
	}
	d.compareMode = mode
	return nil
}

func (d *Dictionary) ReadMember(name string) (Variant, error) {
	switch strings.ToLower(name) {
	case "count":
		return Long(int32(d.Count())), nil
	case "comparemode":
		return Long(d.CompareMode()), nil
	default:
		return Variant{}, fmt.Errorf("unsupported Dictionary member: %s", name)
	}
}

// LetMember implements writable scalar Dictionary properties.
func (d *Dictionary) LetMember(name string, value Variant) error {
	if !strings.EqualFold(name, "CompareMode") {
		return fmt.Errorf("unsupported Dictionary assignment: %s", name)
	}
	mode, err := CLng(value)
	if err != nil {
		return err
	}
	n, err := mode.Int64()
	if err != nil {
		return err
	}
	return d.SetCompareMode(int32(n))
}

// SetMember rejects object-reference assignment to scalar Dictionary properties.
func (d *Dictionary) SetMember(name string, value Variant) error {
	return fmt.Errorf("Dictionary.%s does not accept Set assignment", name)
}

func (d *Dictionary) InvokeMember(name string, args []Variant) (Variant, error) {
	switch strings.ToLower(name) {
	case "add":
		if len(args) != 2 {
			return Variant{}, fmt.Errorf("Dictionary.Add expects 2 arguments")
		}
		return Empty(), d.Add(args[0], args[1])
	case "exists":
		if len(args) != 1 {
			return Variant{}, fmt.Errorf("Dictionary.Exists expects 1 argument")
		}
		exists, err := d.Exists(args[0])
		return Boolean(exists), err
	case "item":
		if len(args) != 1 {
			return Variant{}, fmt.Errorf("Dictionary.Item expects 1 argument")
		}
		return d.Item(args[0])
	case "remove":
		if len(args) != 1 {
			return Variant{}, fmt.Errorf("Dictionary.Remove expects 1 argument")
		}
		return Empty(), d.Remove(args[0])
	case "removeall":
		if len(args) != 0 {
			return Variant{}, fmt.Errorf("Dictionary.RemoveAll expects no arguments")
		}
		d.RemoveAll()
		return Empty(), nil
	case "keys":
		if len(args) != 0 {
			return Variant{}, fmt.Errorf("Dictionary.Keys expects no arguments")
		}
		return d.Keys(), nil
	case "items":
		if len(args) != 0 {
			return Variant{}, fmt.Errorf("Dictionary.Items expects no arguments")
		}
		return d.Items(), nil
	default:
		return Variant{}, fmt.Errorf("unsupported Dictionary member: %s", name)
	}
}

func (d *Dictionary) InvokeDefault(args []Variant) (Variant, error) {
	if len(args) != 1 {
		return Variant{}, fmt.Errorf("Dictionary default Item expects 1 argument")
	}
	return d.Item(args[0])
}

func (d *Dictionary) LetDefaultWithArguments(args []Variant, value Variant) error {
	if len(args) != 1 {
		return fmt.Errorf("Dictionary default Item expects 1 argument")
	}
	return d.SetItem(args[0], value)
}

func (d *Dictionary) SetDefaultWithArguments(args []Variant, value Variant) error {
	if value.Kind() != ObjectKind && value.Kind() != NothingKind {
		return ErrKindMismatch
	}
	return d.LetDefaultWithArguments(args, value)
}

func (d *Dictionary) SetMemberWithArguments(name string, args []Variant, value Variant) error {
	if !strings.EqualFold(name, "Item") {
		return fmt.Errorf("unsupported Dictionary assignment: %s", name)
	}
	return d.SetDefaultWithArguments(args, value)
}

// LetMemberWithArguments implements indexed scalar property assignment.
func (d *Dictionary) LetMemberWithArguments(name string, args []Variant, value Variant) error {
	if strings.EqualFold(name, "Key") {
		if len(args) != 1 {
			return fmt.Errorf("Dictionary.Key expects 1 key argument")
		}
		return d.SetKey(args[0], value)
	}
	if !strings.EqualFold(name, "Item") {
		return fmt.Errorf("unsupported Dictionary assignment: %s", name)
	}
	return d.LetDefaultWithArguments(args, value)
}

func (d *Dictionary) VBAForEach() (Enumerator, error) {
	if d == nil {
		return nil, ErrDictionaryKeyMissing
	}
	d.mu.RLock()
	keys := make([]Variant, len(d.keys))
	for i := range d.keys {
		keys[i] = d.keys[i].Clone()
	}
	d.mu.RUnlock()
	return &dictionaryEnumerator{keys: keys}, nil
}

type dictionaryEnumerator struct {
	keys  []Variant
	index int
}

func (e *dictionaryEnumerator) Next() (Variant, bool, error) {
	if e == nil || e.index >= len(e.keys) {
		return Empty(), false, nil
	}
	value := e.keys[e.index].Clone()
	e.index++
	return value, true, nil
}
