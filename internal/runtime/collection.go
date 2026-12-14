package runtime

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

var (
	ErrCollectionIndex        = errors.New("VBA Collection index out of range")
	ErrCollectionKey          = errors.New("VBA Collection key not found")
	ErrCollectionDuplicateKey = errors.New("VBA Collection key already exists")
	ErrCollectionPosition     = errors.New("VBA Collection cannot specify both Before and After")
)

// Collection is the language runtime's host-independent implementation of the
// VBA Collection object. Indices are one-based, as in VBA.
type Collection struct {
	mu    sync.RWMutex
	items []collectionItem
}

type collectionItem struct {
	value Variant
	key   string
}

// NewCollection creates an empty VBA Collection.
func NewCollection() *Collection { return &Collection{} }

// Count returns the number of stored items.
func (c *Collection) Count() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.items)
}

// Add appends value, or inserts it before/after the supplied one-based index or key.
func (c *Collection) Add(value Variant, key string, before, after Variant) error {
	if c == nil {
		return ErrCollectionIndex
	}
	if before.Kind() != MissingKind && before.Kind() != EmptyKind &&
		after.Kind() != MissingKind && after.Kind() != EmptyKind {
		return ErrCollectionPosition
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if key != "" && c.findKey(key) >= 0 {
		return fmt.Errorf("%w: %s", ErrCollectionDuplicateKey, key)
	}
	position := len(c.items)
	if before.Kind() != MissingKind && before.Kind() != EmptyKind {
		var err error
		position, err = c.findPosition(before)
		if err != nil {
			return err
		}
	} else if after.Kind() != MissingKind && after.Kind() != EmptyKind {
		var err error
		position, err = c.findPosition(after)
		if err != nil {
			return err
		}
		position++
	}
	if position < 0 || position > len(c.items) {
		return ErrCollectionIndex
	}
	entry := collectionItem{value: value.Clone(), key: key}
	c.items = append(c.items, collectionItem{})
	copy(c.items[position+1:], c.items[position:])
	c.items[position] = entry
	return nil
}

// Item retrieves an item by its one-based index or string key.
func (c *Collection) Item(index Variant) (Variant, error) {
	if c == nil {
		return Variant{}, ErrCollectionIndex
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	position, err := c.findPosition(index)
	if err != nil {
		return Variant{}, err
	}
	return c.items[position].value.Clone(), nil
}

// Remove deletes an item by its one-based index or string key.
func (c *Collection) Remove(index Variant) error {
	if c == nil {
		return ErrCollectionIndex
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	position, err := c.findPosition(index)
	if err != nil {
		return err
	}
	c.items = append(c.items[:position], c.items[position+1:]...)
	// Clear the vacated backing-array slot: otherwise the removed Variant
	// (and any object graph it references) remains reachable until growth or
	// collection of the entire backing array. The slot sits one past the new
	// length, so extend the slice before clearing it.
	c.items = c.items[:len(c.items)+1]
	c.items[len(c.items)-1] = collectionItem{}
	c.items = c.items[:len(c.items)-1]
	return nil
}

func (c *Collection) findKey(key string) int {
	for i := range c.items {
		if strings.EqualFold(c.items[i].key, key) {
			return i
		}
	}
	return -1
}

func (c *Collection) findPosition(index Variant) (int, error) {
	if index.Kind() == StringKind {
		key, _ := index.Text()
		position := c.findKey(key)
		if position < 0 {
			return 0, fmt.Errorf("%w: %s", ErrCollectionKey, key)
		}
		return position, nil
	}
	n, err := CLng(index)
	if err != nil {
		return 0, err
	}
	value, err := n.Int64()
	if err != nil {
		return 0, err
	}
	if value < 1 || value > int64(len(c.items)) {
		return 0, ErrCollectionIndex
	}
	return int(value - 1), nil
}

// ReadMember exposes the VBA Count property.
func (c *Collection) ReadMember(name string) (Variant, error) {
	if strings.EqualFold(name, "Count") {
		return Long(int32(c.Count())), nil
	}
	return Variant{}, fmt.Errorf("unsupported Collection member: %s", name)
}

// InvokeMember implements Add, Item, and Remove.
func (c *Collection) InvokeMember(name string, args []Variant) (Variant, error) {
	switch strings.ToLower(name) {
	case "add":
		if len(args) < 1 || len(args) > 4 {
			return Variant{}, fmt.Errorf("Collection.Add expects 1 to 4 arguments")
		}
		key, before, after := "", Missing(), Missing()
		if len(args) > 1 && args[1].Kind() != MissingKind && args[1].Kind() != EmptyKind {
			v, err := CStr(args[1])
			if err != nil {
				return Variant{}, err
			}
			key, err = v.Text()
			if err != nil {
				return Variant{}, err
			}
		}
		if len(args) > 2 {
			before = args[2]
		}
		if len(args) > 3 {
			after = args[3]
		}
		return Empty(), c.Add(args[0], key, before, after)
	case "item":
		if len(args) != 1 {
			return Variant{}, fmt.Errorf("Collection.Item expects 1 argument")
		}
		return c.Item(args[0])
	case "remove":
		if len(args) != 1 {
			return Variant{}, fmt.Errorf("Collection.Remove expects 1 argument")
		}
		return Empty(), c.Remove(args[0])
	default:
		return Variant{}, fmt.Errorf("unsupported Collection member: %s", name)
	}
}

// InvokeDefault exposes Item as the Collection's default member.
func (c *Collection) InvokeDefault(arguments []Variant) (Variant, error) {
	if len(arguments) != 1 {
		return Variant{}, fmt.Errorf("Collection default member expects 1 argument")
	}
	return c.Item(arguments[0])
}

// LetDefaultWithArguments assigns an existing Collection item through Item.
func (c *Collection) LetDefaultWithArguments(arguments []Variant, value Variant) error {
	return c.LetMemberWithArguments("Item", arguments, value)
}

// SetDefaultWithArguments assigns an object reference through Item.
func (c *Collection) SetDefaultWithArguments(arguments []Variant, value Variant) error {
	return c.SetMemberWithArguments("Item", arguments, value)
}

// LetMemberWithArguments supports assignment through the default Item property.
func (c *Collection) LetMemberWithArguments(name string, args []Variant, value Variant) error {
	if c == nil {
		return ErrCollectionIndex
	}
	if !strings.EqualFold(name, "item") || len(args) != 1 {
		return fmt.Errorf("unsupported Collection assignment: %s", name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	position, err := c.findPosition(args[0])
	if err != nil {
		return err
	}
	c.items[position].value = value.Clone()
	return nil
}

// SetMemberWithArguments is provided for object-reference Item assignment.
func (c *Collection) SetMemberWithArguments(name string, args []Variant, value Variant) error {
	if c == nil {
		return ErrCollectionIndex
	}
	if value.Kind() != ObjectKind && value.Kind() != NothingKind {
		return ErrKindMismatch
	}
	return c.LetMemberWithArguments(name, args, value)
}

// VBAForEach returns a snapshot enumerator so collection mutation does not
// invalidate an active enumeration.
func (c *Collection) VBAForEach() (Enumerator, error) {
	if c == nil {
		return nil, ErrCollectionIndex
	}
	c.mu.RLock()
	values := make([]Variant, len(c.items))
	for i := range c.items {
		values[i] = c.items[i].value.Clone()
	}
	c.mu.RUnlock()
	return &collectionEnumerator{values: values}, nil
}

type collectionEnumerator struct {
	values []Variant
	index  int
}

func (e *collectionEnumerator) Next() (Variant, bool, error) {
	if e == nil || e.index >= len(e.values) {
		return Empty(), false, nil
	}
	value := e.values[e.index].Clone()
	e.index++
	return value, true, nil
}
