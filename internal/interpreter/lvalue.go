package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type lvalueResolutionCache struct {
	cells   map[ast.Expression]*variable
	values  map[*variable]runtime.Variant
	proxies map[any]*variable
	active  bool
}

func newLValueResolutionCache() *lvalueResolutionCache {
	return &lvalueResolutionCache{
		cells:  make(map[ast.Expression]*variable),
		values:  make(map[*variable]runtime.Variant),
		proxies: make(map[any]*variable),
		active:  true,
	}
}

func currentLValueValue(cell *variable, cache *lvalueResolutionCache) (runtime.Variant, error) {
	if cell == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	if cache != nil && cache.active {
		if value, ok := cache.values[cell]; ok {
			return value, nil
		}
	}
	value, err := cell.currentValue()
	if err == nil && cache != nil && cache.active {
		cache.values[cell] = value
	}
	return value, err
}

// close releases independently-owned snapshots retained during one l-value
// traversal. The final value returned by resolveLValueAndValue may be detached
// from the cache and transferred to its caller; every other cached snapshot is
// temporary traversal state and must be retired before the traversal ends.
func (cache *lvalueResolutionCache) close(context *EvaluationContext, transfer *variable) error {
	if cache == nil {
		return nil
	}
	cache.active = false
	var result error
	for cell, value := range cache.values {
		delete(cache.values, cell)
		if cell == transfer || !runtime.HasOwnedObjectReferences(value) {
			continue
		}
		var err error
		if context != nil {
			err = context.closeTransactionSnapshot(value, "l-value resolution")
		} else {
			err = closeOwnedObjectReferencesSafely(value)
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("release l-value snapshot %s: %w", cell.name, err))
		}
	}
	return result
}

// resolveLValue converts a supported VBA assignable expression into a stable
// storage cell. The cell may proxy a property or an array element, so ByRef
// writes flow back to the original target instead of a copied temporary.
func (c *EvaluationContext) resolveLValue(expression ast.Expression) (*variable, error) {
	cache := newLValueResolutionCache()
	cell, resolveErr := c.resolveLValueCached(expression, cache)
	return cell, errors.Join(resolveErr, cache.close(c, nil))
}

func (c *EvaluationContext) resolveLValueAndValue(expression ast.Expression) (*variable, runtime.Variant, error) {
	cache := newLValueResolutionCache()
	cell, resolveErr := c.resolveLValueCached(expression, cache)
	if resolveErr != nil {
		return nil, runtime.Variant{}, errors.Join(resolveErr, cache.close(c, nil))
	}
	value, valueErr := currentLValueValue(cell, cache)
	if valueErr != nil {
		return cell, runtime.Variant{}, errors.Join(valueErr, cache.close(c, nil))
	}
	// currentLValueValue caches the final cell's snapshot. Transfer that exact
	// owner to the caller and close only intermediate receiver/parent snapshots.
	cleanupErr := cache.close(c, cell)
	if cleanupErr != nil {
		// The caller will discard a value returned alongside an error. Retire
		// the transferred result as well, preserving any failed Release on the
		// context's retry queue.
		cleanupErr = errors.Join(cleanupErr, c.closeTransactionSnapshot(value, "l-value result after traversal cleanup failure"))
		return cell, runtime.Variant{}, cleanupErr
	}
	return cell, value, nil
}

// resolveLValueCached memoizes AST locations and proxy snapshots during one
// root traversal. Each independent ByRef source occurrence gets a fresh cache.
func (c *EvaluationContext) resolveLValueCached(expression ast.Expression, cache *lvalueResolutionCache) (cell *variable, resultErr error) {
	if expression == nil {
		return nil, ErrInvalidAssignment
	}
	if cached := cache.cells[expression]; cached != nil {
		return cached, nil
	}
	defer func() {
		if resultErr == nil && cell != nil {
			cache.cells[expression] = cell
		}
	}()
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		if node == nil {
			return nil, ErrInvalidAssignment
		}
		cell, err := c.findVisibleVariable(node.Name)
		if err != nil {
			return nil, err
		}
		return cell, nil
	case *ast.MemberExpression:
		if node == nil {
			return nil, ErrInvalidAssignment
		}
		if node.Receiver == nil {
			if len(c.withStack) == 0 {
				return nil, ErrInvalidAssignment
			}
			receiver := c.withStack[len(c.withStack)-1]
			if receiver.Kind() == runtime.UserDefinedKind {
				if len(c.withCellStack) == 0 || c.withCellStack[len(c.withCellStack)-1] == nil {
					return nil, fmt.Errorf("%w: With UDT receiver is not an assignable storage location", ErrUnsupportedMember)
				}
				return c.udtFieldCellCached(c.withCellStack[len(c.withCellStack)-1], node.Name, cache)
			}
			object, err := receiver.Object()
			if err != nil {
				return nil, err
			}
			if instance, ok := object.(*classInstance); ok && instance.findProcedure(node.Name, ast.PropertyGetProcedure) != nil {
				if cell, handled, cellErr := classIndexedPropertyCell(c, instance, node.Name, nil); handled {
					return cell, cellErr
				}
				return nil, fmt.Errorf("%w: Property Get %s is a value expression, not caller storage", ErrInvalidAssignment, node.Name)
			}
			if cell, handled, cellErr := c.registeredExternalPropertyCell(object, node.Name, nil, cache); handled {
				return cell, cellErr
			}
			return hostMemberCell(c, object, node.Name, cache)
		}
		if moduleIdentifier, ok := node.Receiver.(*ast.IdentifierExpression); ok {
			if module := c.modules[normalizeIdentifier(moduleIdentifier.Name)]; module != nil {
				return c.moduleMemberCell(module, node.Name)
			}
		}
		// A Host Property Get can return a UDT value. Resolve its concrete
		// receiver cell before evaluating it as an Object; otherwise a chain
		// such as root.Child.Record.Items can incorrectly fail at Object().
		var receiver runtime.Variant
		var err error
		receiverResolved := false
		if receiverCell, cellErr := c.resolveLValueCached(node.Receiver, cache); cellErr == nil {
			receiverValue, valueErr := currentLValueValue(receiverCell, cache)
			if valueErr != nil {
				return nil, valueErr
			}
			if receiverValue.Kind() == runtime.UserDefinedKind {
				return c.udtFieldCellCached(receiverCell, node.Name, cache)
			}
			// Reuse the already-read receiver. Re-evaluating a Host Property Get
			// here can duplicate observable getter calls for one source occurrence.
			receiver, receiverResolved = receiverValue, true
		}
		if !receiverResolved {
			if parent, parentErr := c.resolveUDTFieldParentCached(node.Receiver, cache); parentErr == nil {
				return c.udtFieldCellCached(parent, node.Name, cache)
			} else if !errors.Is(parentErr, ErrNotUDTFieldTarget) {
				return nil, parentErr
			}
			receiver, err = c.Evaluate(node.Receiver)
			if err != nil {
				return nil, err
			}
		}
		object, err := receiver.Object()
		if err != nil {
			return nil, fmt.Errorf("%w: %s receiver is not an object", ErrUnsupportedMember, node.Name)
		}
		if cell, handled, cellErr := c.registeredExternalPropertyCell(object, node.Name, nil, cache); handled {
			return cell, cellErr
		}
		if instance, ok := object.(*classInstance); ok {
			if instance.findProcedure(node.Name, ast.PropertyGetProcedure) != nil {
				// A Property Get with a matching Let/Set accessor is a writable
				// VBA property location when passed ByRef. Resolve it through the
				// same live proxy used for indexed properties so reassignment of
				// the callee parameter writes back through the setter. A getter
				// without an assignment accessor remains an r-value.
				if cell, handled, cellErr := classIndexedPropertyCell(c, instance, node.Name, nil); handled {
					return cell, cellErr
				}
				return nil, fmt.Errorf("%w: Property Get %s is a value expression, not caller storage", ErrInvalidAssignment, node.Name)
			}
			return instance.memberCell(node.Name), nil
		}
		return hostMemberCell(c, object, node.Name, cache)
	case *ast.CallExpression:
		if node == nil {
			return nil, ErrInvalidAssignment
		}
		if member, ok := node.Callee.(*ast.MemberExpression); ok {
			if member == nil {
				return nil, ErrInvalidAssignment
			}
			if member.Receiver == nil {
				if len(c.withStack) == 0 {
					return nil, ErrInvalidAssignment
				}
				receiver := c.withStack[len(c.withStack)-1]
				if receiver.Kind() == runtime.UserDefinedKind {
					if len(c.withCellStack) == 0 || c.withCellStack[len(c.withCellStack)-1] == nil {
						return nil, fmt.Errorf("%w: With UDT receiver is not an assignable storage location", ErrUnsupportedMember)
					}
					field, fieldErr := c.udtFieldCellCached(c.withCellStack[len(c.withCellStack)-1], member.Name, cache)
					if fieldErr != nil {
						return nil, fieldErr
					}
					return c.arrayElementCellFromBaseCached(member.Name, field, node.Arguments, cache)
				}
				object, objectErr := receiver.Object()
				if objectErr != nil {
					return nil, objectErr
				}
				if instance, ok := object.(*classInstance); ok {
					if cell, handled, cellErr := classArrayFieldElementCell(c, instance, member.Name, node.Arguments); handled {
						return cell, cellErr
					}
					// A zero-index Property Get is a value expression even when a
					// same-named Property Set exists. Only a getter with declared
					// index parameters can form an indexed-property l-value.
					if getter := instance.findProcedure(member.Name, ast.PropertyGetProcedure); getter != nil && len(getter.Parameters) == 0 {
						return nil, fmt.Errorf("%w: Property Get %s is a value expression, not caller storage", ErrInvalidAssignment, member.Name)
					}
					if handled, validationErr := validateClassIndexedPropertyTarget(instance, member.Name, len(node.Arguments)); handled && validationErr != nil {
						return nil, validationErr
					}
					var indexed []runtime.NamedArgument
					if hasNamedIndexedArgument(node.Arguments) {
						indexed, objectErr = c.evaluateNamedIndexedArguments(node.Arguments)
					} else {
						var values []runtime.Variant
						values, objectErr = c.evaluateIndexedArguments(node.Arguments)
						indexed = make([]runtime.NamedArgument, len(values))
						for i, value := range values { indexed[i] = runtime.NamedArgument{Value: value} }
					}
					if objectErr != nil { return nil, objectErr }
					if cell, handled, cellErr := classIndexedPropertyCell(c, instance, member.Name, indexed); handled {
						return cell, cellErr
					}
					return nil, fmt.Errorf("%w: class member %s is not an indexed Property Get", ErrInvalidAssignment, member.Name)
				}
				if cell, handled, cellErr := c.registeredExternalPropertyCell(object, member.Name, node.Arguments, cache); handled {
					return cell, cellErr
				}
				if hasNamedIndexedArgument(node.Arguments) {
					arguments, namedErr := c.evaluateNamedIndexedArguments(node.Arguments)
					if namedErr != nil { return nil, namedErr }
					return namedIndexedMemberCell(c, object, member.Name, arguments)
				}
				indices, indexErr := c.evaluateIndexedArguments(node.Arguments)
				if indexErr != nil {
					return nil, indexErr
				}
				return indexedMemberCell(c, object, member.Name, indices)
			}
			if moduleIdentifier, isModule := member.Receiver.(*ast.IdentifierExpression); isModule {
				if module := c.modules[normalizeIdentifier(moduleIdentifier.Name)]; module != nil {
					base, err := c.moduleMemberCell(module, member.Name)
					if err != nil {
						return nil, err
					}
					return c.arrayElementCellFromBaseCached(member.Name, base, node.Arguments, cache)
				}
			}
			// Resolve a receiver l-value before recursively classifying its
			// parent chain. A Host Property Get may return a UDT value that owns
			// an array field; it is not an Object and must not reach Object().
			var receiver runtime.Variant
			var err error
			receiverResolved := false
			if receiverCell, cellErr := c.resolveLValueCached(member.Receiver, cache); cellErr == nil {
				receiverValue, valueErr := currentLValueValue(receiverCell, cache)
				if valueErr != nil {
					return nil, valueErr
				}
				if receiverValue.Kind() == runtime.UserDefinedKind {
					field, fieldErr := c.udtFieldCellCached(receiverCell, member.Name, cache)
					if fieldErr != nil {
						return nil, fieldErr
					}
					return c.arrayElementCellFromBaseCached(member.Name, field, node.Arguments, cache)
				}
				// Preserve this receiver read instead of invoking a Host getter
				// again while falling through to indexed Object dispatch.
				receiver, receiverResolved = receiverValue, true
			}
			if !receiverResolved {
				if parent, parentErr := c.resolveUDTFieldParentCached(member.Receiver, cache); parentErr == nil {
					field, err := c.udtFieldCellCached(parent, member.Name, cache)
					if err != nil {
						return nil, err
					}
					return c.arrayElementCellFromBaseCached(member.Name, field, node.Arguments, cache)
				} else if !errors.Is(parentErr, ErrNotUDTFieldTarget) {
					return nil, parentErr
				}
				receiver, err = c.Evaluate(member.Receiver)
				if err != nil {
					return nil, err
				}
			}
			object, err := receiver.Object()
			if err != nil {
				return nil, fmt.Errorf("%w: %s receiver is not an object", ErrUnsupportedMember, member.Name)
			}
			if instance, ok := object.(*classInstance); ok {
				if cell, handled, cellErr := classArrayFieldElementCell(c, instance, member.Name, node.Arguments); handled {
					return cell, cellErr
				}
				// A zero-index Property Get is a value expression even when a
				// same-named Property Set exists. Only a getter with declared
				// index parameters can form an indexed-property l-value.
				if getter := instance.findProcedure(member.Name, ast.PropertyGetProcedure); getter != nil && len(getter.Parameters) == 0 {
					return nil, fmt.Errorf("%w: Property Get %s is a value expression, not caller storage", ErrInvalidAssignment, member.Name)
				}
				if handled, validationErr := validateClassIndexedPropertyTarget(instance, member.Name, len(node.Arguments)); handled && validationErr != nil {
					return nil, validationErr
				}
				var indexed []runtime.NamedArgument
				if hasNamedIndexedArgument(node.Arguments) {
					indexed, err = c.evaluateNamedIndexedArguments(node.Arguments)
				} else {
					var values []runtime.Variant
					values, err = c.evaluateIndexedArguments(node.Arguments)
					indexed = make([]runtime.NamedArgument, len(values))
					for i, value := range values { indexed[i] = runtime.NamedArgument{Value: value} }
				}
				if err != nil { return nil, err }
				if cell, handled, cellErr := classIndexedPropertyCell(c, instance, member.Name, indexed); handled {
					return cell, cellErr
				}
				return nil, fmt.Errorf("%w: class member %s is not an indexed Property Get", ErrInvalidAssignment, member.Name)
			}
			if cell, handled, cellErr := c.registeredExternalPropertyCell(object, member.Name, node.Arguments, cache); handled {
				return cell, cellErr
			}
			if hasNamedIndexedArgument(node.Arguments) {
				arguments, namedErr := c.evaluateNamedIndexedArguments(node.Arguments)
				if namedErr != nil { return nil, namedErr }
				return namedIndexedMemberCell(c, object, member.Name, arguments)
			}
			indices, err := c.evaluateIndexedArguments(node.Arguments)
			if err != nil {
				return nil, err
			}
			return indexedMemberCell(c, object, member.Name, indices)
		}
		if identifier, ok := node.Callee.(*ast.IdentifierExpression); ok {
			if base, lookupErr := c.findVisibleVariable(identifier.Name); lookupErr == nil {
				value, valueErr := currentLValueValue(base, cache)
				if valueErr != nil {
					return nil, valueErr
				}
				if value.Kind() == runtime.ObjectKind {
					object, objectErr := value.Object()
					if objectErr != nil {
						return nil, objectErr
					}
					// Language Class instances own their default Property Get/Let/Set
					// dispatch. Do not let a same-named registered TypeLib member
					// intercept the class instance before its native l-value adapter.
					if _, isClass := object.(*classInstance); !isClass {
						if cell, handled, cellErr := c.registeredExternalDefaultPropertyCell(object, node.Arguments); handled {
							return cell, cellErr
						}
					}
					return defaultMemberCell(c, object, node.Arguments)
				}
			} else if !errors.Is(lookupErr, ErrUnknownVariable) {
				return nil, lookupErr
			}
			return c.arrayElementCell(identifier.Name, node.Arguments)
		}
		return nil, fmt.Errorf("%w: unsupported ByRef call target %T", ErrInvalidAssignment, node.Callee)
	case *ast.IndexExpression:
		if node == nil || node.Target == nil || len(node.Indices) == 0 {
			return nil, ErrInvalidAssignment
		}
		// Reuse the CallExpression indexed-member path so explicit IndexExpression
		// nodes support UDT array fields and module members as well as named arrays.
		arguments := make([]*ast.Argument, len(node.Indices))
		for i, index := range node.Indices {
			if index == nil {
				return nil, fmt.Errorf("%w: array subscript %d is nil", ErrInvalidAssignment, i+1)
			}
			arguments[i] = &ast.Argument{Value: index}
		}
		return c.resolveLValueCached(&ast.CallExpression{Callee: node.Target, Arguments: arguments}, cache)
	default:
		return nil, fmt.Errorf("%w: expression %T is not assignable", ErrInvalidAssignment, expression)
	}
}



func defaultMemberCell(context *EvaluationContext, object runtime.Object, arguments []*ast.Argument) (*variable, error) {
	if context == nil {
		return nil, ErrEvaluationContextClosed
	}
	if hasNamedIndexedArgument(arguments) {
		return namedDefaultMemberCell(context, object, arguments)
	}
	invoker, canRead := object.(runtime.DefaultMemberInvoker)
	letWriter, canLet := object.(runtime.DefaultMemberLetWriter)
	letOutcomeWriter, canLetWithOutcome := object.(runtime.DefaultMemberLetWriterWithOutcome)
	setWriter, canSet := object.(runtime.DefaultMemberSetWriter)
	setOutcomeWriter, canSetWithOutcome := object.(runtime.DefaultMemberSetWriterWithOutcome)
	if !canRead || (!canLet && !canLetWithOutcome && !canSet && !canSetWithOutcome) {
		return nil, fmt.Errorf("%w: object default member does not expose matching Get and assignment capabilities", ErrUnsupportedMember)
	}
	evaluated, indices, err := context.evaluateDefaultMemberArguments(arguments)
	if err != nil {
		return nil, err
	}
	copied, err := context.retainLValueVariantSnapshots(indices)
	if err != nil {
		return nil, err
	}
	identityArguments := make([]semantic.ExternalArgument, len(copied))
	for i, value := range copied {
		identityArguments[i] = semantic.ExternalArgument{Value: value}
	}
	cell := context.attachProxyRevision(&variable{
		name: "(default member)",
		referenceIdentity: externalPropertyReferenceIdentity(object, nil, "(default member)", identityArguments),
		readValue: func() (runtime.Variant, error) {
			if referenceInvoker, ok := object.(runtime.DefaultMemberInvokerWithArgumentReferences); ok {
				args := make([]runtime.NamedArgument, len(evaluated))
				for i, argument := range evaluated { args[i] = runtime.NamedArgument{Value: copied[i], Reference: argument.Reference} }
				return referenceInvoker.InvokeDefaultWithArgumentReferences(args)
			}
			return invoker.InvokeDefault(copied)
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			callValues := append(append([]runtime.Variant(nil), copied...), value)
			return context.invokeHostMemberSetter(callValues, func(owned []runtime.Variant) error {
				indices := owned[:len(owned)-1]
				assigned := owned[len(owned)-1]
				if kind == ast.SetAssignment {
					if canSetWithOutcome {
						committed, err := setOutcomeWriter.SetDefaultWithArgumentsWithOutcome(indices, assigned)
						if committed && err != nil {
							return markAssignmentCommitted(err)
						}
						if !committed && err == nil {
							return fmt.Errorf("%w: default-member Host Set reported no commit without an error", ErrInvalidAssignment)
						}
						return err
					}
					if !canSet {
						return fmt.Errorf("%w: object default member does not support Set", ErrUnsupportedMember)
					}
					return setWriter.SetDefaultWithArguments(indices, assigned)
				}
				if canLetWithOutcome {
					committed, err := letOutcomeWriter.LetDefaultWithArgumentsWithOutcome(indices, assigned)
					if committed && err != nil {
						return markAssignmentCommitted(err)
					}
					if !committed && err == nil {
						return fmt.Errorf("%w: default-member Host Let reported no commit without an error", ErrInvalidAssignment)
					}
					return err
				}
				if !canLet {
					return fmt.Errorf("%w: object default member does not support Let", ErrUnsupportedMember)
				}
				return letWriter.LetDefaultWithArguments(indices, assigned)
			})
		},
	})
	return bindHostMemberLocationRevision(object, "(default member)", namedValuesFromVariants(copied), cell), nil
}



type defaultMemberCellArgumentReference struct { cell *variable }

func (r *defaultMemberCellArgumentReference) Read() (runtime.Variant, error) {
	if r == nil || r.cell == nil { return runtime.Variant{}, ErrInvalidAssignment }
	return r.cell.currentValue()
}

func (r *defaultMemberCellArgumentReference) Write(value runtime.Variant) error {
	if r == nil || r.cell == nil { return ErrInvalidAssignment }
	kind := ast.LetAssignment
	if value.Kind() == runtime.ObjectKind || value.Kind() == runtime.NothingKind { kind = ast.SetAssignment }
	return r.cell.assignValue(value, kind)
}

func (r *defaultMemberCellArgumentReference) ArgumentReferenceIdentity() string {
	if r == nil || r.cell == nil { return "" }
	return fmt.Sprintf("default-member-cell:%T:%#v", r.cell.storageIdentity(), r.cell.storageIdentity())
}

// evaluateDefaultMemberArguments evaluates each index exactly once and keeps a
// direct caller reference for simple identifier arguments. Complex expressions
// remain value-only until a signature-aware resolver can prove their storage
// identity without re-evaluating their receiver or indices.
func (c *EvaluationContext) evaluateDefaultMemberArguments(arguments []*ast.Argument) ([]runtime.NamedArgument, []runtime.Variant, error) {
	bound := make([]runtime.NamedArgument, len(arguments))
	values := make([]runtime.Variant, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil { return nil, nil, fmt.Errorf("%w: default-member argument %d is invalid", ErrUnsupportedArgument, i+1) }
		var value runtime.Variant
		var reference runtime.ArgumentReference
		var err error
		switch node := argument.Value.(type) {
		case *ast.IdentifierExpression:
			if node == nil { return nil, nil, fmt.Errorf("%w: default-member argument %d is invalid", ErrUnsupportedArgument, i+1) }
			if cell, lookupErr := c.findVisibleVariable(node.Name); lookupErr == nil {
				value, err = cell.currentValue()
				if err != nil { return nil, nil, err }
				if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
			} else if !errors.Is(lookupErr, ErrUnknownVariable) {
				return nil, nil, lookupErr
			} else {
				value, err = c.Evaluate(argument.Value)
				if err != nil { return nil, nil, err }
			}
		case *ast.MemberExpression, *ast.IndexExpression:
			// Member and explicit index expressions are stable assignable
			// locations. Resolve them once so a default-member ByRef argument
			// can write through the original property/array storage instead
			// of receiving a detached value snapshot.
			cell, resolveErr := c.resolveLValue(argument.Value)
			if resolveErr != nil { return nil, nil, resolveErr }
			value, err = cell.currentValue()
			if err != nil { return nil, nil, err }
			if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
		case *ast.CallExpression:
			// VBA array element syntax is represented by CallExpression in
			// the parser (items(0)). It is an l-value only when the callee is
			// a visible array variable; ordinary function calls stay values.
			if node != nil {
				if member, ok := node.Callee.(*ast.MemberExpression); ok && member != nil {
					// A nested member receiver is itself a stable expression tree.
					// Resolve the complete indexed call as one l-value so each
					// intermediate getter is evaluated exactly once and the
					// resulting Property/array cell is retained for ByRef.
					if _, nested := member.Receiver.(*ast.MemberExpression); nested {
						cell, resolveErr := c.resolveLValue(argument.Value)
						if resolveErr != nil { return nil, nil, resolveErr }
						value, err = cell.currentValue()
						if err != nil { return nil, nil, err }
						if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
						break
					}
					// An array element can itself be the receiver of a member
					// expression (for example records(0).Items(1)). When the
					// receiver is a visible array variable, resolve the complete
					// expression as one l-value so UDT fields and array elements
					// remain attached to the original storage path.
					if receiverCall, isCall := member.Receiver.(*ast.CallExpression); isCall && receiverCall != nil {
						if receiverName, isArray := receiverCall.Callee.(*ast.IdentifierExpression); isArray && receiverName != nil {
							if receiverCell, lookupErr := c.findVisibleVariable(receiverName.Name); lookupErr == nil {
								receiverValue, readErr := receiverCell.currentValue()
								if readErr != nil { return nil, nil, readErr }
								if receiverValue.Kind() == runtime.ArrayKind {
									cell, resolveErr := c.resolveLValue(argument.Value)
									if resolveErr != nil { return nil, nil, resolveErr }
									value, err = cell.currentValue()
									if err != nil { return nil, nil, err }
									if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
									break
								}
							} else if !errors.Is(lookupErr, ErrUnknownVariable) {
								return nil, nil, lookupErr
							}
						}
					}
					// Keep this preflight side-effect free for simple receivers:
					// inspect the visible variable before resolving the call.
					if receiverName, simple := member.Receiver.(*ast.IdentifierExpression); simple && receiverName != nil {
						if receiverCell, lookupErr := c.findVisibleVariable(receiverName.Name); lookupErr == nil {
							receiverValue, readErr := receiverCell.currentValue()
							if readErr != nil { return nil, nil, readErr }
							if receiverValue.Kind() == runtime.ObjectKind {
								object, objectErr := receiverValue.Object()
								if objectErr != nil { return nil, nil, objectErr }
								if instance, isClass := object.(*classInstance); isClass && instance.findProcedure(member.Name, ast.PropertyGetProcedure) != nil && (instance.findProcedure(member.Name, ast.PropertyLetProcedure) != nil || instance.findProcedure(member.Name, ast.PropertySetProcedure) != nil) {
									cell, resolveErr := c.resolveLValue(argument.Value)
									if resolveErr != nil { return nil, nil, resolveErr }
									value, err = cell.currentValue()
									if err != nil { return nil, nil, err }
									if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
									break
								}
								// Registered external indexed properties are also
								// assignable locations. Resolve against the already
								// evaluated receiver so the receiver is not evaluated
								// again, and let the property-cell constructor evaluate
								// each index expression exactly once.
								if _, isClass := object.(*classInstance); !isClass {
									if cell, handled, cellErr := c.registeredExternalPropertyCell(object, member.Name, node.Arguments); handled {
										if cellErr != nil { return nil, nil, cellErr }
										value, err = cell.currentValue()
										if err != nil { return nil, nil, err }
										if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
										break
									}
								}
							}
						} else if !errors.Is(lookupErr, ErrUnknownVariable) {
							return nil, nil, lookupErr
						}
					}
				}
				if identifier, ok := node.Callee.(*ast.IdentifierExpression); ok && identifier != nil {
					if base, lookupErr := c.findVisibleVariable(identifier.Name); lookupErr == nil {
						current, readErr := base.currentValue()
						if readErr != nil { return nil, nil, readErr }
						if current.Kind() == runtime.ArrayKind {
							cell, resolveErr := c.resolveLValue(argument.Value)
							if resolveErr != nil { return nil, nil, resolveErr }
							value, err = cell.currentValue()
							if err != nil { return nil, nil, err }
							if !cell.constant { reference = &defaultMemberCellArgumentReference{cell: cell} }
							break
						}
					} else if !errors.Is(lookupErr, ErrUnknownVariable) {
						return nil, nil, lookupErr
					}
				}
			}
			value, err = c.Evaluate(argument.Value)
			if err != nil { return nil, nil, err }
		default:
			value, err = c.Evaluate(argument.Value)
			if err != nil { return nil, nil, err }
		}
		values[i] = value
		bound[i] = runtime.NamedArgument{Name: argument.Name, Value: value, Reference: reference}
	}
	return bound, values, nil
}

func namedDefaultMemberCell(context *EvaluationContext, object runtime.Object, arguments []*ast.Argument) (*variable, error) {
	// Class instances expose a richer named default-member contract than the
	// generic Host interfaces: their ByRef index arguments must be bound against
	// the declared Property Get/Let/Set signatures, not flattened into values.
	if instance, ok := object.(*classInstance); ok {
		return classNamedDefaultMemberCell(context, instance, arguments)
	}
	invoker, canRead := object.(runtime.NamedDefaultMemberInvoker)
	letWriter, canLet := object.(runtime.NamedDefaultMemberLetWriter)
	letOutcomeWriter, canLetOutcome := object.(runtime.NamedDefaultMemberLetWriterWithOutcome)
	setWriter, canSet := object.(runtime.NamedDefaultMemberSetWriter)
	setOutcomeWriter, canSetOutcome := object.(runtime.NamedDefaultMemberSetWriterWithOutcome)
	if !canRead || (!canLet && !canLetOutcome && !canSet && !canSetOutcome) {
		return nil, fmt.Errorf("%w: object default member does not expose named Get and matching assignment capability", ErrUnsupportedMember)
	}
	if context == nil {
		return nil, ErrEvaluationContextClosed
	}
	evaluated, _, err := context.evaluateDefaultMemberArguments(arguments)
	if err != nil {
		return nil, err
	}
	for i := range evaluated { if evaluated[i].Name == "" && arguments[i] != nil { evaluated[i].Name = arguments[i].Name } }
	values := make([]runtime.Variant, len(evaluated))
	identityArguments := make([]semantic.ExternalArgument, len(evaluated))
	for i, argument := range evaluated {
		values[i] = argument.Value
		identityArguments[i] = semantic.ExternalArgument{Name: argument.Name, Value: argument.Value}
	}
	owned, err := context.retainLValueVariantSnapshots(values)
	if err != nil {
		return nil, err
	}
	copied := make([]runtime.NamedArgument, len(evaluated))
	for i, argument := range evaluated {
		copied[i] = runtime.NamedArgument{Name: argument.Name, Value: owned[i], Reference: argument.Reference}
	}
	cell := context.attachProxyRevision(&variable{
		name: "(named default member)",
		referenceIdentity: externalPropertyReferenceIdentity(object, nil, "(default member)", identityArguments),
		readValue: func() (runtime.Variant, error) {
			if referenceInvoker, ok := object.(runtime.DefaultMemberInvokerWithArgumentReferences); ok {
				return referenceInvoker.InvokeDefaultWithArgumentReferences(copied)
			}
			return invoker.InvokeDefaultWithNamedArguments(copied)
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			callValues := make([]runtime.Variant, len(copied)+1)
			for i := range copied { callValues[i] = copied[i].Value }
			callValues[len(copied)] = value
			return context.invokeHostMemberSetter(callValues, func(ownedValues []runtime.Variant) error {
				args := make([]runtime.NamedArgument, len(copied))
				for i, argument := range copied { args[i] = runtime.NamedArgument{Name: argument.Name, Value: ownedValues[i], Reference: argument.Reference} }
				assigned := ownedValues[len(ownedValues)-1]
				if kind == ast.SetAssignment {
					if canSetOutcome {
						committed, writeErr := setOutcomeWriter.SetDefaultWithNamedArgumentsWithOutcome(args, assigned)
						if committed && writeErr != nil { return markAssignmentCommitted(writeErr) }
						if !committed && writeErr == nil { return fmt.Errorf("%w: named default-member Host Set reported no commit without an error", ErrInvalidAssignment) }
						return writeErr
					}
					if !canSet { return fmt.Errorf("%w: named default member does not support Set", ErrUnsupportedMember) }
					return setWriter.SetDefaultWithNamedArguments(args, assigned)
				}
				if canLetOutcome {
					committed, writeErr := letOutcomeWriter.LetDefaultWithNamedArgumentsWithOutcome(args, assigned)
					if committed && writeErr != nil { return markAssignmentCommitted(writeErr) }
					if !committed && writeErr == nil { return fmt.Errorf("%w: named default-member Host Let reported no commit without an error", ErrInvalidAssignment) }
					return writeErr
				}
				if !canLet { return fmt.Errorf("%w: named default member does not support Let", ErrUnsupportedMember) }
				return letWriter.LetDefaultWithNamedArguments(args, assigned)
			})
		},
	})
	return bindHostMemberLocationRevision(object, "(default member)", copied, cell), nil
}

func classNamedDefaultMemberCell(context *EvaluationContext, instance *classInstance, arguments []*ast.Argument) (*variable, error) {
	if context == nil || instance == nil {
		return nil, ErrEvaluationContextClosed
	}
	defaultName, err := instance.DefaultMemberName()
	if err != nil {
		return nil, err
	}
	evaluated, values, err := context.evaluateDefaultMemberArguments(arguments)
	if err != nil {
		return nil, err
	}
	owned, err := context.retainLValueVariantSnapshots(values)
	if err != nil {
		return nil, err
	}
	copied := make([]HostCallArgument, len(evaluated))
	identityArguments := make([]semantic.ExternalArgument, len(evaluated))
	for i, argument := range evaluated {
		copied[i] = HostCallArgument{Name: argument.Name, Value: owned[i], Reference: argument.Reference}
		identityArguments[i] = semantic.ExternalArgument{Name: argument.Name, Value: owned[i]}
	}
	cell := context.attachProxyRevision(&variable{
		name: "(class named default member)",
		referenceIdentity: externalPropertyReferenceIdentity(instance, nil, "(default member)", identityArguments),
		readValue: func() (runtime.Variant, error) {
			value, _, invokeErr := instance.InvokeDefaultMemberWithNamedArguments(copied)
			return value, invokeErr
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			procedureKind := ast.PropertyLetProcedure
			if kind == ast.SetAssignment {
				procedureKind = ast.PropertySetProcedure
			}
			procedure := instance.findProcedure(defaultName, procedureKind)
			if procedure == nil || len(procedure.Parameters) == 0 {
				return fmt.Errorf("%w: default Property %s has no matching assignment accessor", ErrUnsupportedMember, defaultName)
			}
			valueParameter := procedure.Parameters[len(procedure.Parameters)-1]
			if valueParameter == nil {
				return fmt.Errorf("%w: default Property %s has an invalid value parameter", ErrUnsupportedArgument, defaultName)
			}
			callArguments := cloneHostCallArguments(copied)
			callArguments = append(callArguments, HostCallArgument{Name: valueParameter.Name, Value: value})
			_, assignErr := instance.AssignDefaultPropertyWithNamedArguments(callArguments, kind)
			return assignErr
		},
	})
	return cell, nil
}

func hasNamedIndexedArgument(arguments []*ast.Argument) bool {
	for _, argument := range arguments { if argument != nil && argument.Name != "" { return true } }
	return false
}

func (c *EvaluationContext) evaluateNamedIndexedArguments(arguments []*ast.Argument) ([]runtime.NamedArgument, error) {
	values := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil { return nil, fmt.Errorf("%w: indexed argument %d is invalid", ErrUnsupportedArgument, i+1) }
		value, err := c.Evaluate(argument.Value)
		if err != nil { return nil, err }
		values[i] = runtime.NamedArgument{Name: argument.Name, Value: value}
	}
	return values, nil
}

func (c *EvaluationContext) evaluateIndexedArguments(arguments []*ast.Argument) ([]runtime.Variant, error) {
	values := make([]runtime.Variant, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil || argument.Name != "" {
			return nil, fmt.Errorf("%w: indexed argument %d must be positional", ErrUnsupportedArgument, i+1)
		}
		value, err := c.Evaluate(argument.Value)
		if err != nil {
			return nil, err
		}
		values[i] = value
	}
	return values, nil
}

func (c *EvaluationContext) arrayElementCell(name string, arguments []*ast.Argument) (*variable, error) {
	base, err := c.findVisibleVariable(name)
	if err != nil {
		return nil, err
	}
	return c.arrayElementCellFromBase(name, base, arguments)
}

func (c *EvaluationContext) arrayElementCellFromBase(name string, base *variable, arguments []*ast.Argument) (*variable, error) {
	return c.arrayElementCellFromBaseCached(name, base, arguments, nil)
}

func (c *EvaluationContext) arrayElementCellFromBaseCached(name string, base *variable, arguments []*ast.Argument, cache *lvalueResolutionCache) (*variable, error) {
	if base == nil {
		return nil, ErrInvalidAssignment
	}
	indices, err := c.evaluateArrayArguments(arguments)
	if err != nil {
		return nil, err
	}
	copied := append([]int64(nil), indices...)
	var declaredKind runtime.Kind
	hasDeclaredKind := false
	var elementDefault runtime.Variant
	if base.arrayDeclared {
		elementDefault = base.arrayElementDefault.Clone()
	} else if array, arrayErr := currentLValueValue(base, cache); arrayErr == nil {
		elementDefault, _ = array.ArrayElementDefault()
	}
	if elementDefault.Kind() != runtime.EmptyKind && elementDefault.Kind() != runtime.MissingKind && elementDefault.Kind() != runtime.NothingKind {
		declaredKind, hasDeclaredKind = elementDefault.Kind(), true
	}
	declaredUDTType := ""
	declaredUDTIdentity := ""
	allowIdentitylessUDT := false
	declaredEnumType := ""
	declaredEnumIdentity := ""
	fixedElementLength := base.arrayElementFixedStringLength
	if elementDefault.Kind() == runtime.UserDefinedKind {
		declaredUDTType, _ = elementDefault.UserDefinedTypeName()
		actualIdentity, _ := elementDefault.UserDefinedTypeIdentity()
		declaredUDTIdentity = c.userTypeIdentity(declaredUDTType)
		allowIdentitylessUDT = actualIdentity == "" && c.acceptsIdentitylessHostUDT(declaredUDTType, declaredUDTIdentity)
	}
	if elementDefault.Kind() == runtime.LongKind {
		declaredEnumType, declaredEnumIdentity, _ = elementDefault.EnumType()
	}
	return c.attachProxyRevision(&variable{
		name: name, referenceIdentity: variableStoragePath{parent: base.storageIdentity(), segment: fmt.Sprintf("array:%v", copied)}, declaredKind: declaredKind, hasDeclaredKind: hasDeclaredKind,
		declaredObjectType: base.arrayElementObjectType, declaredObjectIdentity: base.arrayElementObjectIdentity,
		declaredUDTType: declaredUDTType, declaredUDTIdentity: declaredUDTIdentity, allowIdentitylessUDT: allowIdentitylessUDT,
		declaredEnumType: declaredEnumType, declaredEnumIdentity: declaredEnumIdentity,
		fixedStringLength: fixedElementLength,
		refreshByRefValue: true,
		readValue: func() (runtime.Variant, error) {
			array, err := currentLValueValue(base, cache)
			if err != nil {
				return runtime.Variant{}, err
			}
			element, readErr := array.ArrayAt(copied)
			// ArrayAt creates an independently-owned element snapshot.
			// A traversal cache retains its parent value for sibling reads;
			// outside a cache, only proxy getters transfer an owned parent
			// graph that this callback must release after extracting the element.
			if cache != nil && cache.active {
				return element, readErr
			}
			// Ordinary Environment cells return borrowed snapshots from
			// currentValue; only proxy getters transfer a temporary owned graph
			// that this callback must retire after extracting the element.
			if base.readValue == nil || !runtime.HasOwnedObjectReferences(array) {
				return element, readErr
			}
			parentCloseErr := c.closeTransactionSnapshot(array, "array element read")
			if readErr != nil {
				return runtime.Variant{}, errors.Join(readErr, parentCloseErr)
			}
			if parentCloseErr != nil {
				return runtime.Variant{}, errors.Join(closeOwnedObjectReferencesSafely(element), parentCloseErr)
			}
			return element, nil
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) (resultErr error) {
			array, err := currentLValueValue(base, cache)
			if err != nil {
				return err
			}
			// currentValue yields a borrowed graph, but SetArrayAt AddRefs the
			// element it publishes. Retain the enclosing array so the staged
			// element reference held by the discarded snapshot is released even
			// when a later validation step rejects the assignment.
			array, err = cloneEnvironmentOwnedObjectReferences(base.ownerEnvironment, array)
			if err != nil {
				return err
			}
			writeCommitted := false
			defer func() {
				// The array is an independently owned snapshot. If a Host
				// Release callback fails while closing it, transfer the exact
				// snapshot to the EvaluationContext cleanup queue before this
				// closure drops its last reference to the Variant.
				if cleanupErr := c.closeTransactionSnapshot(array, "array element assignment"); cleanupErr != nil {
					if writeCommitted {
						cleanupErr = markAssignmentCommitted(cleanupErr)
					}
					resultErr = errors.Join(resultErr, cleanupErr)
				}
			}()
			if err := validateArrayAssignment(kind, value); err != nil {
				return err
			}
			// A typed UDT array element must preserve the complete declaration
			// graph, not merely the outer UDT name and Project identity. This
			// boundary is also used by ByRef proxy cells and UDT array fields.
			if declaredUDTType != "" {
				if err := validateUDTValueIdentityGraph(c, value, declaredUDTType, declaredUDTIdentity); err != nil {
					return fmt.Errorf("assign UDT array element %s: %w", name, err)
				}
			}
			if err := array.SetArrayAt(copied, value); err != nil {
				return err
			}
			if err := base.assignValue(array, ast.LetAssignment); err != nil {
				writeCommitted = isAssignmentCommittedError(err)
				return err
			}
			writeCommitted = true
			return nil
		},
	}), nil
}


func namedValuesFromVariants(values []runtime.Variant) []runtime.NamedArgument {
	arguments := make([]runtime.NamedArgument, len(values))
	for i, value := range values { arguments[i] = runtime.NamedArgument{Value: value} }
	return arguments
}

// bindHostMemberLocationRevision connects a proxy to the Host's authoritative
// version for its exact member/index location. Argument snapshots are detached
// from caller-owned values before they are captured by the callback.

// externalRevisionArguments converts already-bound Type Library indices into
// stable runtime arguments for Host location revision queries.
func externalRevisionArguments(arguments []semantic.ExternalArgument) []runtime.NamedArgument {
	result := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		value := runtime.Missing()
		if supplied, ok := argument.Value.(runtime.Variant); ok {
			value = supplied.Clone()
		}
		result[i] = runtime.NamedArgument{Name: argument.Name, Value: value}
	}
	return result
}

func bindHostMemberLocationRevision(object runtime.Object, memberName string, arguments []runtime.NamedArgument, cell *variable) *variable {
	if cell == nil { return nil }
	copied := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		copied[i] = runtime.NamedArgument{Name: argument.Name, Value: argument.Value.Clone()}
	}
	if provider, ok := object.(runtime.HostMemberLocationRevisionProvider); ok {
		cell.externalDispatchRevision = func() (uint64, error) {
			return provider.HostMemberLocationRevision(memberName, copied)
		}
		return cell
	}
	// The legacy contract is safe only for scalar properties with no indices.
	if len(copied) == 0 {
		if provider, ok := object.(runtime.HostMemberRevisionProvider); ok {
			cell.externalDispatchRevision = func() (uint64, error) {
				return provider.HostMemberRevision(memberName)
			}
		}
	}
	return cell
}

func hostMemberCell(context *EvaluationContext, object runtime.Object, name string, caches ...*lvalueResolutionCache) (*variable, error) {
	reader, canRead := object.(runtime.MemberReader)
	letWriter, canLet := object.(runtime.MemberLetWriter)
	letOutcomeWriter, canLetWithOutcome := object.(runtime.MemberLetWriterWithOutcome)
	setWriter, canSet := object.(runtime.MemberSetWriter)
	setOutcomeWriter, canSetWithOutcome := object.(runtime.MemberSetWriterWithOutcome)
	if !canRead || (!canLet && !canLetWithOutcome && !canSet && !canSetWithOutcome) {
		return nil, fmt.Errorf("%w: member %s cannot be used ByRef", ErrUnsupportedMember, name)
	}
	identity := externalPropertyReferenceIdentity(object, nil, name, nil)
	var traversalCache *lvalueResolutionCache
	if len(caches) > 0 {
		traversalCache = caches[0]
	}
	if traversalCache != nil && traversalCache.active && isComparableStorageIdentity(identity) {
		if cached := traversalCache.proxies[identity]; cached != nil {
			return cached, nil
		}
	}
	sharedRevision := context.sharedProxyRevision(identity)
	snapshotOwner := context.Variables
	snapshot := &externalPropertyReadSnapshot{}
	snapshotGroup := context.registerProxyReadSnapshot(identity, snapshot)
	cell := &variable{
		name: name,
		referenceIdentity: identity,
		readValue: func() (runtime.Variant, error) {
			revision := uint64(0)
			if sharedRevision != nil {
				revision = sharedRevision.Load()
			}
			if cached, ok, _ := snapshot.load(revision); ok {
				return context.cloneProxyReadSnapshotValue(cached)
			}
			value, err := reader.ReadMember(name)
			if err == nil {
				retained, retainErr := context.retainProxyReadSnapshotValue(snapshotOwner, value)
				if retainErr != nil {
					return runtime.Variant{}, errors.Join(retainErr, context.closeTemporaryVariants([]runtime.Variant{value}))
				}
				_, _, generation := snapshot.load(revision)
				snapshot.store(retained, revision, generation, sharedRevision)
			}
			return value, err
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) (resultErr error) {
			defer func() {
				if resultErr == nil || errors.Is(resultErr, errAssignmentCommitted) {
					revision := uint64(0)
					if sharedRevision != nil {
						revision = sharedRevision.Load()
					}
					if snapshotGroup != nil {
						if publishErr := snapshotGroup.publish(value, revision, sharedRevision); publishErr != nil {
							if resultErr == nil {
								resultErr = markAssignmentCommitted(publishErr)
							} else {
								resultErr = errors.Join(resultErr, publishErr)
							}
						}
					} else {
						retained, retainErr := context.retainProxyReadSnapshotValue(snapshotOwner, value)
						if retainErr != nil {
							if resultErr == nil {
								resultErr = markAssignmentCommitted(retainErr)
							} else {
								resultErr = errors.Join(resultErr, retainErr)
							}
						} else {
							_, _, generation := snapshot.load(revision)
							snapshot.store(retained, revision, generation, sharedRevision)
						}
					}
				} else if snapshotGroup != nil {
					revision := uint64(0)
					if sharedRevision != nil {
						revision = sharedRevision.Load()
					}
					snapshotGroup.rebase(revision, sharedRevision)
				}
			}()
			if kind == ast.SetAssignment {
				if canSetWithOutcome {
					return context.invokeHostMemberSetter([]runtime.Variant{value}, func(arguments []runtime.Variant) error {
						committed, err := setOutcomeWriter.SetMemberWithOutcome(name, arguments[0])
						if committed && err != nil { return markAssignmentCommitted(err) }
						if !committed && err == nil { return fmt.Errorf("%w: Host Set %s reported no commit without an error", ErrInvalidAssignment, name) }
						return err
					})
				}
				if !canSet {
					return fmt.Errorf("%w: host member %s does not support Set", ErrUnsupportedMember, name)
				}
				return context.invokeHostMemberSetter([]runtime.Variant{value}, func(arguments []runtime.Variant) error {
					return setWriter.SetMember(name, arguments[0])
				})
			}
			if canLetWithOutcome {
				return context.invokeHostMemberSetter([]runtime.Variant{value}, func(arguments []runtime.Variant) error {
					committed, err := letOutcomeWriter.LetMemberWithOutcome(name, arguments[0])
					if committed && err != nil {
						return markAssignmentCommitted(err)
					}
					if !committed && err == nil {
						return fmt.Errorf("%w: Host Let %s reported no commit without an error", ErrInvalidAssignment, name)
					}
					return err
				})
			}
			if !canLet {
				return fmt.Errorf("%w: host member %s does not support Let", ErrUnsupportedMember, name)
			}
			return context.invokeHostMemberSetter([]runtime.Variant{value}, func(arguments []runtime.Variant) error {
				return letWriter.LetMember(name, arguments[0])
			})
		},
	}
	cell = bindHostMemberLocationRevision(object, name, nil, cell)
	if provider, ok := object.(runtime.HostMemberLocationSnapshotProvider); ok {
		cell.readDispatchSnapshot = func() (runtime.Variant, uint64, error) {
			value, revision, err := provider.HostMemberLocationSnapshot(name, nil)
			if err != nil { return runtime.Variant{}, 0, err }
			return value.Clone(), revision, nil
		}
	}
	cell = context.attachProxyRevision(cell)
	if traversalCache != nil && traversalCache.active && isComparableStorageIdentity(identity) {
		if traversalCache.proxies == nil {
			traversalCache.proxies = make(map[any]*variable)
		}
		traversalCache.proxies[identity] = cell
	}
	return cell, nil
}

// classIndexedPropertyCell creates a live LValue for a class Property Get
// with matching Let/Set accessors. Ordinary methods are deliberately excluded:
// only declarations of the Property Get kind make a CallExpression an indexed
// property target.

// defaultExpressionEquivalent compares Optional default-expression syntax while
// deliberately ignoring source spans and parser line metadata. Defaults are
// never evaluated during accessor-family validation.
func defaultExpressionEquivalent(left, right ast.Expression) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	switch l := left.(type) {
	case *ast.IdentifierExpression:
		r, ok := right.(*ast.IdentifierExpression)
		return ok && normalizeIdentifier(l.Name) == normalizeIdentifier(r.Name)
	case *ast.LiteralExpression:
		r, ok := right.(*ast.LiteralExpression)
		return ok && l.Token.Kind == r.Token.Kind && l.Token.Lexeme == r.Token.Lexeme
	case *ast.UnaryExpression:
		r, ok := right.(*ast.UnaryExpression)
		return ok && l.Operator.Kind == r.Operator.Kind && l.Operator.Lexeme == r.Operator.Lexeme && defaultExpressionEquivalent(l.Operand, r.Operand)
	case *ast.BinaryExpression:
		r, ok := right.(*ast.BinaryExpression)
		return ok && l.Operator.Kind == r.Operator.Kind && l.Operator.Lexeme == r.Operator.Lexeme && defaultExpressionEquivalent(l.Left, r.Left) && defaultExpressionEquivalent(l.Right, r.Right)
	case *ast.CallExpression:
		r, ok := right.(*ast.CallExpression)
		if !ok || !defaultExpressionEquivalent(l.Callee, r.Callee) || len(l.Arguments) != len(r.Arguments) { return false }
		for i := range l.Arguments {
			la, ra := l.Arguments[i], r.Arguments[i]
			if la == nil || ra == nil {
				if la != ra { return false }
				continue
			}
			if normalizeIdentifier(la.Name) != normalizeIdentifier(ra.Name) || !defaultExpressionEquivalent(la.Value, ra.Value) { return false }
		}
		return true
	case *ast.MemberExpression:
		r, ok := right.(*ast.MemberExpression)
		return ok && normalizeIdentifier(l.Name) == normalizeIdentifier(r.Name) && defaultExpressionEquivalent(l.Receiver, r.Receiver)
	case *ast.IndexExpression:
		r, ok := right.(*ast.IndexExpression)
		if !ok || !defaultExpressionEquivalent(l.Target, r.Target) || len(l.Indices) != len(r.Indices) { return false }
		for i := range l.Indices { if !defaultExpressionEquivalent(l.Indices[i], r.Indices[i]) { return false } }
		return true
	case *ast.NewExpression:
		r, ok := right.(*ast.NewExpression)
		return ok && normalizeIdentifier(l.TypeName) == normalizeIdentifier(r.TypeName) && l.ProjectIdentity == r.ProjectIdentity
	case *ast.ParenthesizedExpression:
		r, ok := right.(*ast.ParenthesizedExpression)
		return ok && defaultExpressionEquivalent(l.Inner, r.Inner)
	case *ast.MissingExpression:
		_, ok := right.(*ast.MissingExpression)
		return ok
	case *ast.CaseTestExpression:
		r, ok := right.(*ast.CaseTestExpression)
		return ok && l.Kind == r.Kind && l.Operator.Kind == r.Operator.Kind && l.Operator.Lexeme == r.Operator.Lexeme && defaultExpressionEquivalent(l.Value, r.Value) && defaultExpressionEquivalent(l.Upper, r.Upper)
	default:
		return false
	}
}

// indexedPropertyTypeEquivalent compares the complete declared VBA type
// shape. Comparing only TypeReference.Name loses qualified project identity,
// Object/Variant distinctions, and fixed-length String constraints.
func indexedPropertyTypeEquivalent(left, right *ast.TypeReference) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	if normalizeIdentifier(left.Name) != normalizeIdentifier(right.Name) ||
		normalizeIdentifier(left.ModuleName) != normalizeIdentifier(right.ModuleName) ||
		left.IsObject != right.IsObject ||
		left.IsVariant != right.IsVariant ||
		!defaultExpressionEquivalent(left.FixedLength, right.FixedLength) ||
		len(left.ProjectAliases) != len(right.ProjectAliases) {
		return false
	}
	for i := range left.ProjectAliases {
		if normalizeIdentifier(left.ProjectAliases[i]) != normalizeIdentifier(right.ProjectAliases[i]) {
			return false
		}
	}
	return true
}

func indexedPropertyArrayBoundsEquivalent(left, right []*ast.ArrayBound) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		lower, upper := left[i], right[i]
		if lower == nil || upper == nil {
			if lower != upper {
				return false
			}
			continue
		}
		if !defaultExpressionEquivalent(lower.Lower, upper.Lower) ||
			!defaultExpressionEquivalent(lower.Upper, upper.Upper) {
			return false
		}
	}
	return true
}

func validateIndexedPropertyAccessorSignatures(name string, getter, letter, setter *ast.ProcedureDeclaration) error {
	if getter == nil {
		return nil
	}
	for _, accessor := range []*ast.ProcedureDeclaration{letter, setter} {
		if accessor == nil {
			continue
		}
		if len(accessor.Parameters) == 0 {
			return fmt.Errorf("%w: Property %s accessor %s must declare a value parameter", ErrUnsupportedArgument, name, accessor.Name)
		}
		// A getter that declares no index parameters exposes one plain value
		// slot, so there is no shared index signature to compare against. The
		// setter may still declare its own (trailing Optional) index parameters.
		if len(getter.Parameters) > 0 && len(accessor.Parameters) != len(getter.Parameters)+1 {
			return fmt.Errorf("%w: Property %s accessor %s must declare the same index parameters as its Get plus one value parameter", ErrUnsupportedArgument, name, accessor.Name)
		}
		valueParameter := accessor.Parameters[len(accessor.Parameters)-1]
		if valueParameter == nil {
			return fmt.Errorf("%w: Property %s accessor %s has a nil value parameter", ErrUnsupportedArgument, name, accessor.Name)
		}
		if !samePropertyValueType(getter.ReturnType, valueParameter.Type) {
			return fmt.Errorf("%w: Property %s value parameter type in %s does not match its Get return type", ErrUnsupportedArgument, name, accessor.Name)
		}
		if len(getter.Parameters) == 0 {
			continue
		}
		for i, getParameter := range getter.Parameters {
			setParameter := accessor.Parameters[i]
			if getParameter == nil || setParameter == nil {
				return fmt.Errorf("%w: Property %s has a nil index parameter declaration", ErrUnsupportedArgument, name)
			}
			if normalizeIdentifier(getParameter.Name) != normalizeIdentifier(setParameter.Name) ||
				!indexedPropertyTypeEquivalent(getParameter.Type, setParameter.Type) ||
				getParameter.Passing != setParameter.Passing ||
				getParameter.Optional != setParameter.Optional ||
				getParameter.ParamArray != setParameter.ParamArray ||
				getParameter.IsArray != setParameter.IsArray ||
				!indexedPropertyArrayBoundsEquivalent(getParameter.Dimensions, setParameter.Dimensions) ||
				!defaultExpressionEquivalent(getParameter.Default, setParameter.Default) {
				return fmt.Errorf("%w: Property %s index parameter %d differs between Get and %s", ErrUnsupportedArgument, name, i+1, accessor.Name)
			}
		}
	}
	return nil
}

// validateClassIndexedPropertyTarget performs the declaration-only part of
// indexed-property validation before any caller-supplied index expression is
// evaluated. This keeps malformed accessor families from triggering argument
// side effects during LValue resolution.
func validateClassIndexedPropertyTarget(instance *classInstance, name string, argumentCount int) (bool, error) {
	if instance == nil || instance.class == nil {
		return false, ErrInvalidAssignment
	}
	getter := instance.findProcedure(name, ast.PropertyGetProcedure)
	if getter == nil {
		return false, nil
	}
	letter := instance.findProcedure(name, ast.PropertyLetProcedure)
	setter := instance.findProcedure(name, ast.PropertySetProcedure)
	if letter == nil && setter == nil {
		return false, nil
	}
	if err := validateIndexedPropertyAccessorSignatures(name, getter, letter, setter); err != nil {
		return true, err
	}
	if len(getter.Parameters) > 0 && argumentCount > len(getter.Parameters) {
		return true, fmt.Errorf("%w: too many indexes for Property Get %s", ErrUnsupportedArgument, name)
	}
	if letter != nil && argumentCount+1 > len(letter.Parameters) {
		return true, fmt.Errorf("%w: too many indexes for Property Let %s", ErrUnsupportedArgument, name)
	}
	if setter != nil && argumentCount+1 > len(setter.Parameters) {
		return true, fmt.Errorf("%w: too many indexes for Property Set %s", ErrUnsupportedArgument, name)
	}
	return true, nil
}

// classArrayFieldElementCell resolves an indexed class member as an array
// field before treating it as an indexed Property Get. Class fields have
// instance-owned storage and can therefore expose stable ByRef element cells.
func classArrayFieldElementCell(context *EvaluationContext, instance *classInstance, name string, arguments []*ast.Argument) (*variable, bool, error) {
	if context == nil || instance == nil || instance.class == nil {
		return nil, false, ErrInvalidAssignment
	}
	// Do not probe an arbitrary member through memberCell before confirming
	// that it is a declared field. memberCell's read callback dispatches
	// ReadMember, which invokes a same-named Property Get without indexes.
	// For an indexed Property Get this probe raises "Argument not optional"
	// before the indexed-property l-value path below can capture its indexes.
	if _, isField := instance.class.fieldAccess[normalizeIdentifier(name)]; !isField {
		return nil, false, nil
	}
	base := instance.memberCell(name)
	if base == nil {
		return nil, false, nil
	}
	value, err := base.currentValue()
	if err != nil {
		return nil, true, err
	}
	if value.Kind() != runtime.ArrayKind {
		return nil, false, nil
	}
	cell, err := context.arrayElementCellFromBase(name, base, arguments)
	return cell, true, err
}

func classIndexedPropertyCell(context *EvaluationContext, instance *classInstance, name string, arguments []runtime.NamedArgument) (*variable, bool, error) {
	if context == nil || instance == nil || instance.class == nil {
		return nil, false, ErrInvalidAssignment
	}
	getter := instance.findProcedure(name, ast.PropertyGetProcedure)
	if getter == nil {
		return nil, false, nil
	}
	letter := instance.findProcedure(name, ast.PropertyLetProcedure)
	setter := instance.findProcedure(name, ast.PropertySetProcedure)
	if letter == nil && setter == nil {
		// A read-only Property Get remains a value expression. It is not
		// writable caller storage and therefore must not be exposed ByRef.
		return nil, false, nil
	}
	// VBA indexed Property Get and its Let/Set accessors describe one
	// logical property. Their index parameter declarations must agree; the
	// setter alone has one trailing value parameter. Do not create a writable
	// cell for an accessor family whose signatures cannot address the same slot.
	if err := validateIndexedPropertyAccessorSignatures(name, getter, letter, setter); err != nil {
		return nil, true, err
	}
	indexCount := len(arguments)
	if len(getter.Parameters) > 0 && indexCount > len(getter.Parameters) {
		return nil, true, fmt.Errorf("%w: too many indexes for Property Get %s", ErrUnsupportedArgument, name)
	}
	if letter != nil && indexCount+1 > len(letter.Parameters) {
		return nil, true, fmt.Errorf("%w: too many indexes for Property Let %s", ErrUnsupportedArgument, name)
	}
	if setter != nil && indexCount+1 > len(setter.Parameters) {
		return nil, true, fmt.Errorf("%w: too many indexes for Property Set %s", ErrUnsupportedArgument, name)
	}
	// A class indexed property l-value persists across the callee activation
	// that borrows it, so its object-valued index snapshots need an owner for
	// the same reason Host indexed members do. Retain them on the resolving
	// Environment instead of taking an unowned shallow clone.
	values := make([]runtime.Variant, len(arguments))
	for i, argument := range arguments {
		values[i] = argument.Value
	}
	owned, err := context.retainLValueVariantSnapshots(values)
	if err != nil {
		return nil, true, err
	}
	copied := make([]runtime.NamedArgument, len(arguments))
	identityArguments := make([]semantic.ExternalArgument, len(arguments))
	for i, argument := range arguments {
		copied[i] = runtime.NamedArgument{Name: argument.Name, Value: owned[i], Reference: argument.Reference}
		identityArguments[i] = semantic.ExternalArgument{Name: argument.Name, Value: owned[i]}
	}
	// Host named-argument binding rejects a positional argument after a named
	// one, so the implicit value slot must be addressed by its own parameter
	// name whenever any index was supplied by name.
	valueName := ""
	if len(arguments) > 0 {
		for _, argument := range arguments {
			if argument.Name != "" {
				if accessor := instance.findProcedure(name, ast.PropertyLetProcedure); accessor != nil && len(accessor.Parameters) > 0 {
					valueName = accessor.Parameters[len(accessor.Parameters)-1].Name
				} else if accessor := instance.findProcedure(name, ast.PropertySetProcedure); accessor != nil && len(accessor.Parameters) > 0 {
					valueName = accessor.Parameters[len(accessor.Parameters)-1].Name
				}
				break
			}
		}
	}
	cell := &variable{
		name: name,
		propertyGetLocation: true,
		// The getter's return declaration is the storage contract exposed by
		// this property location. Preserve it on the ByRef proxy so interface-
		// typed parameters validate and retain their declared identity just as
		// they do for ordinary class fields.
		declaredObjectType:     context.declaredObjectType(getter.ReturnType),
		declaredObjectIdentity: context.declaredObjectIdentity(getter.ReturnType),
		referenceIdentity: externalPropertyReferenceIdentity(instance, nil, name, identityArguments),
		readValue: func() (runtime.Variant, error) {
			value, _, err := instance.ReadMemberWithNamedArguments(name, copied)
			return value, err
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			supplied := make([]HostCallArgument, len(copied)+1)
			for i, argument := range copied {
				supplied[i] = HostCallArgument{Name: argument.Name, Value: argument.Value.Clone()}
			}
			supplied[len(copied)] = HostCallArgument{Name: valueName, Value: value.Clone()}
			_, err := instance.AssignPropertyWithNamedArguments(name, supplied, kind)
			return err
		},
	}
	return context.attachProxyRevision(cell), true, nil
}

func indexedMemberCell(context *EvaluationContext, object runtime.Object, name string, indices []runtime.Variant) (*variable, error) {
	invoker, canRead := object.(runtime.MemberInvoker)
	letWriter, canLet := object.(runtime.IndexedMemberLetWriter)
	letOutcomeWriter, canLetWithOutcome := object.(runtime.IndexedMemberLetWriterWithOutcome)
	setWriter, canSet := object.(runtime.IndexedMemberSetWriter)
	setOutcomeWriter, canSetWithOutcome := object.(runtime.IndexedMemberSetWriterWithOutcome)
	if !canRead || (!canLet && !canLetWithOutcome && !canSet && !canSetWithOutcome) {
		return nil, fmt.Errorf("%w: indexed member %s cannot be used ByRef", ErrUnsupportedMember, name)
	}
	if context == nil {
		return nil, ErrEvaluationContextClosed
	}
	copied, err := context.retainLValueVariantSnapshots(indices)
	if err != nil {
		return nil, err
	}
	identityArguments := make([]semantic.ExternalArgument, len(copied))
	for i, argument := range copied {
		identityArguments[i] = semantic.ExternalArgument{Value: argument}
	}
	cell := context.attachProxyRevision(&variable{
		name: name,
		referenceIdentity: externalPropertyReferenceIdentity(object, nil, name, identityArguments),
		readValue: func() (runtime.Variant, error) {
			return invoker.InvokeMember(name, copied)
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			arguments := append(append([]runtime.Variant(nil), copied...), value)
			if kind == ast.SetAssignment {
				if canSetWithOutcome {
					return context.invokeHostMemberSetter(arguments, func(owned []runtime.Variant) error {
						committed, err := setOutcomeWriter.SetMemberWithArgumentsWithOutcome(name, owned[:len(owned)-1], owned[len(owned)-1])
						if committed && err != nil { return markAssignmentCommitted(err) }
						if !committed && err == nil { return fmt.Errorf("%w: indexed Host Set %s reported no commit without an error", ErrInvalidAssignment, name) }
						return err
					})
				}
				if !canSet {
					return fmt.Errorf("%w: indexed member %s does not support Set", ErrUnsupportedMember, name)
				}
				return context.invokeHostMemberSetter(arguments, func(owned []runtime.Variant) error {
					return setWriter.SetMemberWithArguments(name, owned[:len(owned)-1], owned[len(owned)-1])
				})
			}
			if canLetWithOutcome {
				return context.invokeHostMemberSetter(arguments, func(owned []runtime.Variant) error {
					committed, err := letOutcomeWriter.LetMemberWithArgumentsWithOutcome(name, owned[:len(owned)-1], owned[len(owned)-1])
					if committed && err != nil {
						return markAssignmentCommitted(err)
					}
					if !committed && err == nil {
						return fmt.Errorf("%w: indexed Host Let %s reported no commit without an error", ErrInvalidAssignment, name)
					}
					return err
				})
			}
			if !canLet {
				return fmt.Errorf("%w: indexed member %s does not support Let", ErrUnsupportedMember, name)
			}
			return context.invokeHostMemberSetter(arguments, func(owned []runtime.Variant) error {
				return letWriter.LetMemberWithArguments(name, owned[:len(owned)-1], owned[len(owned)-1])
			})
		},
	})
	return bindHostMemberLocationRevision(object, "(default member)", namedValuesFromVariants(copied), cell), nil
}

func namedIndexedMemberCell(context *EvaluationContext, object runtime.Object, name string, arguments []runtime.NamedArgument) (*variable, error) {
	reader, canRead := object.(runtime.NamedMemberReader)
	letWriter, canLet := object.(runtime.NamedIndexedMemberLetWriter)
	writer, canWrite := object.(runtime.NamedIndexedMemberSetWriter)
	outcomeWriter, canWriteOutcome := object.(runtime.NamedIndexedMemberSetWriterWithOutcome)
	if !canRead || (!canLet && !canWrite && !canWriteOutcome) {
		return nil, fmt.Errorf("%w: named indexed member %s requires named Get and matching assignment capability", ErrUnsupportedMember, name)
	}
	if context == nil {
		return nil, ErrEvaluationContextClosed
	}
	values := make([]runtime.Variant, len(arguments))
	identityArguments := make([]semantic.ExternalArgument, len(arguments))
	for i, argument := range arguments {
		values[i] = argument.Value
		identityArguments[i] = semantic.ExternalArgument{Name: argument.Name, Value: argument.Value}
	}
	owned, err := context.retainLValueVariantSnapshots(values)
	if err != nil {
		return nil, err
	}
	copied := make([]runtime.NamedArgument, len(arguments))
	for i, argument := range arguments {
		copied[i] = runtime.NamedArgument{Name: argument.Name, Value: owned[i]}
	}
	cell := context.attachProxyRevision(&variable{
		name: name,
		referenceIdentity: externalPropertyReferenceIdentity(object, nil, name, identityArguments),
		readValue: func() (runtime.Variant, error) {
			value, _, err := reader.ReadMemberWithNamedArguments(name, copied)
			return value, err
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) error {
			callValues := make([]runtime.Variant, len(copied)+1)
			for i := range copied {
				callValues[i] = copied[i].Value
			}
			callValues[len(copied)] = value
			return context.invokeHostMemberSetter(callValues, func(ownedValues []runtime.Variant) error {
				args := make([]runtime.NamedArgument, len(copied))
				for i, argument := range copied {
					args[i] = runtime.NamedArgument{Name: argument.Name, Value: ownedValues[i]}
				}
				assigned := ownedValues[len(ownedValues)-1]
				if kind == ast.SetAssignment {
					if canWriteOutcome {
						committed, err := outcomeWriter.SetMemberWithNamedArgumentsWithOutcome(name, args, assigned)
						if committed && err != nil {
							return markAssignmentCommitted(err)
						}
						if !committed && err == nil {
							return fmt.Errorf("%w: named indexed Host Set %s reported no commit without an error", ErrInvalidAssignment, name)
						}
						return err
					}
					if !canWrite {
						return fmt.Errorf("%w: named indexed member %s does not support Set", ErrUnsupportedMember, name)
					}
					return writer.SetMemberWithNamedArguments(name, args, assigned)
				}
				if !canLet {
					return fmt.Errorf("%w: named indexed member %s does not support Let", ErrUnsupportedMember, name)
				}
				return letWriter.LetMemberWithNamedArguments(name, args, assigned)
			})
		},
	})
	return bindHostMemberLocationRevision(object, name, copied, cell), nil
}

var ErrNotUDTFieldTarget = errors.New("expression is not a UDT field storage target")

// resolveUDTFieldParent returns the mutable storage cell that owns a UDT
// value. Nested member expressions recurse so updates are written back through
// every containing UDT rather than mutating a detached Variant clone.
func (c *EvaluationContext) resolveUDTFieldParent(expression ast.Expression) (*variable, error) {
	cache := newLValueResolutionCache()
	parent, resolveErr := c.resolveUDTFieldParentCached(expression, cache)
	return parent, errors.Join(resolveErr, cache.close(c, nil))
}

// resolveUDTFieldParentCached shares the current l-value traversal cache with
// nested member/index classification. A Host member expression must be read at
// most once while one ByRef source expression is being resolved.
func (c *EvaluationContext) resolveUDTFieldParentCached(expression ast.Expression, cache *lvalueResolutionCache) (*variable, error) {
	switch node := expression.(type) {
	case *ast.IdentifierExpression:
		cell, err := c.findVisibleVariable(node.Name)
		if err != nil {
			return nil, err
		}
		value, err := currentLValueValue(cell, cache)
		if err != nil {
			return nil, err
		}
		if value.Kind() != runtime.UserDefinedKind {
			return nil, ErrNotUDTFieldTarget
		}
		return cell, nil
	case *ast.MemberExpression:
		if node.Receiver == nil {
			if len(c.withCellStack) == 0 {
				return nil, ErrNotUDTFieldTarget
			}
			parent := c.withCellStack[len(c.withCellStack)-1]
			if parent == nil {
				return nil, ErrNotUDTFieldTarget
			}
			value, valueErr := currentLValueValue(parent, cache)
			if valueErr != nil {
				return nil, valueErr
			}
			if value.Kind() != runtime.UserDefinedKind {
				return nil, ErrNotUDTFieldTarget
			}
			return c.udtFieldCellCached(parent, node.Name, cache)
		}
		parent, err := c.resolveUDTFieldParentCached(node.Receiver, cache)
		if err == nil {
			return c.udtFieldCellCached(parent, node.Name, cache)
		}
		if !errors.Is(err, ErrNotUDTFieldTarget) {
			return nil, err
		}
		// A Host member can itself return a UDT (root.Child.Record). Resolve
		// that complete member expression as a location before deciding whether
		// it is a UDT field parent. Recursing only into node.Receiver misses this
		// boundary when the Host object precedes the UDT in the chain.
		cell, cellErr := c.resolveLValueCached(node, cache)
		if cellErr != nil {
			// A non-assignable Host property can still be a valid intermediate
			// Object receiver (for example, application.Document.Item(1)).
			// Let the enclosing indexed-member resolver evaluate that value;
			// only genuine read/evaluation failures should abort this fallback.
			if errors.Is(cellErr, ErrUnsupportedMember) || errors.Is(cellErr, ErrInvalidAssignment) {
				return nil, ErrNotUDTFieldTarget
			}
			return nil, cellErr
		}
		value, valueErr := currentLValueValue(cell, cache)
		if valueErr != nil {
			return nil, valueErr
		}
		if value.Kind() != runtime.UserDefinedKind {
			return nil, ErrNotUDTFieldTarget
		}
		return cell, nil
	case *ast.CallExpression, *ast.IndexExpression:
		// Array elements can themselves be UDT values. Resolve the indexed
		// expression to its storage cell before deciding whether a following
		// member access is a UDT field (rather than a host-object member).
		cell, err := c.resolveLValueCached(expression, cache)
		if err != nil {
			return nil, err
		}
		value, err := currentLValueValue(cell, cache)
		if err != nil {
			return nil, err
		}
		if value.Kind() != runtime.UserDefinedKind {
			return nil, ErrNotUDTFieldTarget
		}
		return cell, nil
	default:
		return nil, ErrNotUDTFieldTarget
	}
}

// registeredUserTypeForIdentity recovers a module-private UDT declaration
// from the exact identity carried by a runtime value. A matching type name is
// not sufficient because separate modules may declare same-named Private UDTs.
func (c *EvaluationContext) registeredUserTypeForIdentity(typeName, identity string) *ast.UserTypeDeclaration {
	if c == nil || identity == "" {
		return nil
	}
	key := normalizeIdentifier(typeName)
	var found *ast.UserTypeDeclaration
	for _, module := range c.modules {
		if module == nil || module.udtIdentities[key] != identity {
			continue
		}
		declaration := module.userTypes[key]
		if declaration == nil && module.module != nil {
			for _, item := range module.module.Declarations {
				candidate, ok := item.(*ast.UserTypeDeclaration)
				if ok && candidate != nil && normalizeIdentifier(candidate.Name) == key {
					declaration = candidate
					break
				}
			}
		}
		if declaration == nil {
			continue
		}
		if found != nil && found != declaration {
			return nil
		}
		found = declaration
	}
	return found
}

func (c *EvaluationContext) udtFieldCell(parent *variable, name string) (*variable, error) {
	return c.udtFieldCellCached(parent, name, nil)
}

func (c *EvaluationContext) udtFieldCellCached(parent *variable, name string, cache *lvalueResolutionCache) (*variable, error) {
	if parent == nil {
		return nil, ErrInvalidAssignment
	}
	current, err := currentLValueValue(parent, cache)
	if err != nil {
		return nil, err
	}
	if current.Kind() != runtime.UserDefinedKind {
		return nil, ErrNotUDTFieldTarget
	}
	if _, err := current.Field(name); err != nil {
		return nil, err
	}
	var declaredType *ast.TypeReference
	declaredArray, declaredFixed := false, false
	if typeName, typeErr := current.UserDefinedTypeName(); typeErr == nil {
		declaration := c.lookupUserType(typeName)
		if declaration == nil {
			// An array-element proxy can expose a UDT after its declaring
			// module's lexical lookup frame has been suspended. Recover the
			// receiver declaration from its exact runtime identity before
			// looking up the field's own type.
			if identity, identityErr := current.UserDefinedTypeIdentity(); identityErr == nil {
				declaration = c.registeredUserTypeForIdentity(typeName, identity)
			}
		}
		if declaration != nil {
			for _, field := range declaration.Fields {
				if field != nil && strings.EqualFold(field.Name, name) {
					declaredType = field.Type
					declaredArray = field.IsArray
					declaredFixed = field.IsArray && hasDeclaredArrayBounds(field.Dimensions)
					break
				}
			}
		}
	}
	var fieldDeclaredKind runtime.Kind
	hasFieldDeclaredKind := false
	declaredUDTType := c.declaredUDTType(declaredType)
	var declaredUDTDeclaration *ast.UserTypeDeclaration
	if declaredUDTType != "" {
		declaredUDTDeclaration = c.lookupUserType(declaredUDTType)
	} else if declaredType != nil && !declaredType.IsVariant && !declaredType.IsObject {
		// A nested UDT field can be exposed while its declaring module's
		// lexical lookup frame is suspended. The runtime field still carries
		// the declaration name and identity; use that evidence to preserve the
		// ByRef field proxy's type contract instead of treating it as an
		// unsupported intrinsic declaration.
		if fieldValue, fieldErr := current.Field(name); fieldErr == nil && fieldValue.Kind() == runtime.UserDefinedKind {
			if actualName, nameErr := fieldValue.UserDefinedTypeName(); nameErr == nil &&
				strings.EqualFold(actualName, declaredType.Name) {
				declaredUDTType = actualName
				declaredUDTDeclaration = c.lookupUserType(actualName)
			}
		}
	}
	if declaredUDTType != "" && declaredUDTDeclaration == nil {
		if fieldValue, fieldErr := current.Field(name); fieldErr == nil && fieldValue.Kind() == runtime.UserDefinedKind {
			actualName, nameErr := fieldValue.UserDefinedTypeName()
			actualIdentity, identityErr := fieldValue.UserDefinedTypeIdentity()
			if nameErr == nil && identityErr == nil && strings.EqualFold(actualName, declaredUDTType) {
				declaredUDTDeclaration = c.registeredUserTypeForIdentity(actualName, actualIdentity)
			}
		}
	}
	if declaredType != nil && !declaredArray {
		// This metadata is only used for scalar numeric coercion. Resolve
		// intrinsic declarations directly instead of constructing a default
		// value for every field: nested UDT fields already carry their own
		// declaration identity below, and must remain valid ByRef locations
		// even when the active frame cannot materialize their default value.
		_, kind, typed, defaultErr := variableDefault(declaredType)
		if defaultErr == nil && typed && isVBANumericKind(kind) {
			fieldDeclaredKind, hasFieldDeclaredKind = kind, true
		} else if enum, _ := c.lookupEnumType(declaredType.Name); enum != nil {
			fieldDeclaredKind, hasFieldDeclaredKind = runtime.LongKind, true
		}
	}
	declaredUDTIdentity := c.userTypeIdentity(declaredUDTType)
	if declaredUDTType != "" && declaredUDTIdentity == "" {
		if fieldValue, fieldErr := current.Field(name); fieldErr == nil {
			declaredUDTIdentity, _ = fieldValue.UserDefinedTypeIdentity()
		}
	}
	arrayElementUDTType, arrayElementUDTIdentity := "", ""
	fixedFieldLength, fixedField, fixedLengthErr := fixedStringLength(declaredType)
	if fixedLengthErr != nil {
		return nil, fmt.Errorf("UDT field %s: %w", name, fixedLengthErr)
	}
	allowIdentitylessUDT := false
	if declaredArray {
		// An array field's element declaration is carried by the array
		// element default. Scalar UDT metadata on the cell would make every
		// whole-array assignment fail as a scalar UDT mismatch.
		arrayElementUDTType, arrayElementUDTIdentity = declaredUDTType, declaredUDTIdentity
		declaredUDTType, declaredUDTIdentity = "", ""
	}
	if declaredUDTType != "" {
		fieldValue, fieldErr := current.Field(name)
		if fieldErr != nil {
			return nil, fieldErr
		}
		if identity, identityErr := fieldValue.UserDefinedTypeIdentity(); identityErr == nil && identity == "" {
			allowIdentitylessUDT = c.acceptsIdentitylessHostUDT(declaredUDTType, declaredUDTIdentity)
		}
	}
	var arrayElementDefault runtime.Variant
	arrayElementObjectType, arrayElementObjectIdentity := "", ""
	if declaredArray {
		fieldValue, fieldErr := current.Field(name)
		if fieldErr != nil {
			return nil, fieldErr
		}
		arrayElementDefault, err = fieldValue.ArrayElementDefault()
		if err != nil {
			return nil, fmt.Errorf("UDT array field %s element type: %w", name, err)
		}
		// Object array declarations are represented by Nothing element
		// defaults, so their VBA class/interface contract must travel beside
		// the Variant default just as it does for ordinary declared arrays.
		arrayElementObjectType = c.declaredObjectType(declaredType)
		arrayElementObjectIdentity = c.declaredObjectIdentity(declaredType)
	}
	return c.attachProxyRevision(&variable{
		name: name, referenceIdentity: variableStoragePath{parent: parent.storageIdentity(), segment: "field:" + normalizeIdentifier(name)}, declaredKind: fieldDeclaredKind, hasDeclaredKind: hasFieldDeclaredKind, declaredUDTType: declaredUDTType, declaredUDTIdentity: declaredUDTIdentity, allowIdentitylessUDT: allowIdentitylessUDT,
		arrayElementObjectType: arrayElementObjectType, arrayElementObjectIdentity: arrayElementObjectIdentity,
		fixedStringLength: func() int { if fixedField && !declaredArray { return fixedFieldLength }; return 0 }(),
		arrayElementFixedStringLength: func() int { if fixedField && declaredArray { return fixedFieldLength }; return 0 }(),
		arrayDeclared: declaredArray, arrayFixed: declaredFixed,
		arrayElementDefault: arrayElementDefault,
		refreshByRefValue: true,
		readValue: func() (runtime.Variant, error) {
			value, err := currentLValueValue(parent, cache)
			if err != nil {
				return runtime.Variant{}, err
			}
			return value.Field(name)
		},
		writeValue: func(value runtime.Variant, kind ast.AssignmentKind) (resultErr error) {
			if kind == ast.SetAssignment && !c.udtFieldAcceptsObjectAssignment(declaredType, current, name) {
				return fmt.Errorf("%w: Set cannot assign a UDT value field", ErrInvalidAssignment)
			}
			var converted runtime.Variant
			if declaredArray {
				if value.Kind() != runtime.ArrayKind {
					return fmt.Errorf("%w: UDT array field %s requires an array value", ErrInvalidAssignment, name)
				}
				if arrayElementUDTType != "" {
					if err := validateUDTArrayElementIdentities(c, value, arrayElementUDTType, arrayElementUDTIdentity); err != nil {
						return fmt.Errorf("assign UDT array field %s: %w", name, err)
					}
				}
				if objectType := c.declaredObjectType(declaredType); objectType != "" {
					projected, projectErr := projectObjectArrayElementTypes(value, objectType, c.declaredObjectIdentity(declaredType))
					if projectErr != nil {
						return fmt.Errorf("assign object array field %s: %w", name, projectErr)
					}
					converted = projected
				} else {
					converted = value.Clone()
				}
			} else if declaredType != nil && !declaredType.IsObject {
				// A field proxy can outlive the lexical module frame that
				// exposed its declaration. In that case the captured receiver
				// still carries the exact nested UDT default and its declaration
				// identity; use that identity rather than trying to resolve the
				// type name as an intrinsic declaration during writeback.
				expected, expectedErr := current.Field(name)
				expectedName, nameErr := expected.UserDefinedTypeName()
				if expectedErr == nil && nameErr == nil && strings.EqualFold(expectedName, declaredType.Name) {
					expectedIdentity, identityErr := expected.UserDefinedTypeIdentity()
					if identityErr != nil {
						return fmt.Errorf("assign UDT field %s declaration: %w", name, identityErr)
					}
					if value.Kind() != runtime.UserDefinedKind || !c.matchesUDTValueIdentity(value, expectedName, expectedIdentity) {
						actualName, _ := value.UserDefinedTypeName()
						actualIdentity, _ := value.UserDefinedTypeIdentity()
						return fmt.Errorf("assign UDT field %s: %w: expected %s (%s), got %s (%s)",
							name, ErrUDTTypeMismatch, expectedName, expectedIdentity, actualName, actualIdentity)
					}
					if err := validateUDTValueIdentityGraph(c, value, expectedName, expectedIdentity); err != nil {
						return fmt.Errorf("assign UDT field %s: %w", name, err)
					}
					converted = value.Clone()
				} else {
					converted, err = c.convertUDTFieldValueWithDeclaration(declaredType, value, declaredUDTDeclaration)
					if err != nil {
						return fmt.Errorf("assign UDT field %s: %w", name, err)
					}
				}
			} else {
				converted, err = c.convertUDTFieldValueWithDeclaration(declaredType, value, declaredUDTDeclaration)
				if err != nil {
					return fmt.Errorf("assign UDT field %s: %w", name, err)
				}
			}
			// The projected/converted value and the receiver snapshot each own
			// Automation references of their own. The cell only owns the copy
			// parent.assignValue retains, so both temporaries must be released.
			defer func() {
				resultErr = errors.Join(resultErr, c.closeTransactionSnapshot(converted, "assign UDT field "+name))
			}()
			container, err := currentLValueValue(parent, cache)
			if err != nil {
				return err
			}
			defer func() {
				resultErr = errors.Join(resultErr, c.closeTransactionSnapshot(container, "assign UDT field "+name))
			}()
			if err := container.SetField(name, converted); err != nil {
				return err
			}
			return parent.assignValue(container, ast.LetAssignment)
		},
	}), nil
}


// udtFieldAcceptsObjectAssignment reports whether Set may target a UDT field.
// VBA allows `Set` for object-typed fields and rejects it for value-typed
// fields. Schema-less host UDTs carry no declaration, so the current field
// payload decides.
func (c *EvaluationContext) udtFieldAcceptsObjectAssignment(declaredType *ast.TypeReference, current runtime.Variant, name string) bool {
	if declaredType != nil {
		if declaredType.IsObject || strings.EqualFold(declaredType.Name, "Object") || strings.EqualFold(declaredType.Name, "Variant") {
			return true
		}
		return c.declaredObjectType(declaredType) != ""
	}
	field, err := current.Field(name)
	if err != nil {
		return false
	}
	return field.Kind() == runtime.ObjectKind || field.Kind() == runtime.NothingKind
}

// validateUDTValueIdentityGraph checks the declaration identity of a UDT and
// every statically typed nested UDT field. Variant and Object fields are
// intentionally opaque: their runtime contents are not constrained by a UDT
// field declaration.
func validateUDTValueIdentityGraph(c *EvaluationContext, value runtime.Variant, typeName, expectedIdentity string) error {
	if value.Kind() != runtime.UserDefinedKind || !c.matchesUDTValueIdentity(value, typeName, expectedIdentity) {
		actualName, _ := value.UserDefinedTypeName()
		actualIdentity, _ := value.UserDefinedTypeIdentity()
		return fmt.Errorf("%w: requires UDT %s declaration %s, got %s declaration %s", ErrUDTTypeMismatch, typeName, expectedIdentity, actualName, actualIdentity)
	}
	declaration := c.lookupUserType(typeName)
	if declaration == nil {
		return nil
	}
	for _, field := range declaration.Fields {
		if field == nil || field.Type == nil || field.Type.IsVariant || field.Type.IsObject || strings.EqualFold(field.Type.Name, "Variant") {
			continue
		}
		nested := c.lookupUserType(field.Type.Name)
		if nested == nil {
			continue
		}
		fieldValue, err := value.Field(field.Name)
		if err != nil {
			return fmt.Errorf("UDT %s.%s: %w", typeName, field.Name, err)
		}
		nestedIdentity := c.userTypeIdentity(nested.Name)
		if field.IsArray {
			if err := validateUDTArrayElementIdentities(c, fieldValue, nested.Name, nestedIdentity); err != nil {
				return fmt.Errorf("UDT %s.%s: %w", typeName, field.Name, err)
			}
			continue
		}
		if err := validateUDTValueIdentityGraph(c, fieldValue, nested.Name, nestedIdentity); err != nil {
			return fmt.Errorf("UDT %s.%s: %w", typeName, field.Name, err)
		}
	}
	return nil
}

func validateUDTArrayElementIdentities(c *EvaluationContext, array runtime.Variant, typeName, expectedIdentity string) error {
	if array.Kind() != runtime.ArrayKind {
		return fmt.Errorf("%w: expected array of UDT %s, got %s", ErrUDTTypeMismatch, typeName, array.Kind())
	}
	// The element default carries the declared UDT identity even when a
	// dynamic array is not allocated (and therefore has no values to inspect).
	defaultValue, err := array.ArrayElementDefault()
	if err != nil {
		return err
	}
	if defaultValue.Kind() == runtime.UserDefinedKind {
		if err := validateUDTValueIdentityGraph(c, defaultValue, typeName, expectedIdentity); err != nil {
			return fmt.Errorf("array element declaration: %w", err)
		}
	}
	if !array.IsArrayAllocated() {
		return nil
	}
	elements, err := array.Elements()
	if err != nil {
		return err
	}
	for index, element := range elements {
		if err := validateUDTValueIdentityGraph(c, element, typeName, expectedIdentity); err != nil {
			return fmt.Errorf("array element %d: %w", index, err)
		}
	}
	return nil
}

// convertUDTFieldValue applies the declared field type when the receiver has
// a registered Type declaration. Host-constructed UDT values without schema
// metadata retain their permissive field behavior.
func (c *EvaluationContext) convertUDTFieldValue(reference *ast.TypeReference, value runtime.Variant) (runtime.Variant, error) {
	var nested *ast.UserTypeDeclaration
	if reference != nil {
		nested = c.lookupUserType(reference.Name)
	}
	return c.convertUDTFieldValueWithDeclaration(reference, value, nested)
}

// convertUDTFieldValueWithDeclaration accepts a declaration resolved while the
// field proxy was created. A nested writeback can outlive the lexical module
// frame that originally exposed a Private UDT, so re-resolving its type name
// during the write would incorrectly fall through to intrinsic-type handling.
func (c *EvaluationContext) convertUDTFieldValueWithDeclaration(reference *ast.TypeReference, value runtime.Variant, nested *ast.UserTypeDeclaration) (runtime.Variant, error) {
	// A field proxy can be created while its owning module's lexical frame is
	// temporarily suspended. If declaration capture was unavailable then,
	// retry in the writeback frame before treating the name as an intrinsic.
	if nested == nil && reference != nil {
		nested = c.lookupUserType(reference.Name)
	}
	if reference == nil || reference.IsVariant || strings.EqualFold(reference.Name, "Variant") {
		return value.Clone(), nil
	}
	if nested != nil {
		if value.Kind() != runtime.UserDefinedKind {
			return runtime.Variant{}, fmt.Errorf("got %s, want UDT %s", value.Kind(), nested.Name)
		}
		actual, err := value.UserDefinedTypeName()
		if err != nil {
			return runtime.Variant{}, err
		}
		if !strings.EqualFold(actual, nested.Name) {
			return runtime.Variant{}, fmt.Errorf("got UDT %s, want %s", actual, nested.Name)
		}
		expectedIdentity := c.userTypeIdentity(nested.Name)
		if err := validateUDTValueIdentityGraph(c, value, nested.Name, expectedIdentity); err != nil {
			return runtime.Variant{}, err
		}
		return value.Clone(), nil
	}
	initial, kind, typed, err := c.variableDefault(reference)
	if err != nil && value.Kind() == runtime.UserDefinedKind {
		// A nested field proxy can be finalized after the declaring module
		// frame has been suspended. Recover the declaration from the runtime
		// value's exact project identity; identity-less values are accepted
		// only through the existing unambiguous host-UDT compatibility rule.
		actualName, nameErr := value.UserDefinedTypeName()
		actualIdentity, identityErr := value.UserDefinedTypeIdentity()
		if nameErr == nil && identityErr == nil && strings.EqualFold(actualName, reference.Name) {
			key := normalizeIdentifier(reference.Name)
			var recovered *ast.UserTypeDeclaration
			recoveredIdentity := ""
			for _, module := range c.modules {
				if module == nil {
					continue
				}
				identity := module.udtIdentities[key]
				if identity == "" || (actualIdentity != "" && identity != actualIdentity) ||
					(actualIdentity == "" && !c.acceptsIdentitylessHostUDT(actualName, identity)) {
					continue
				}
				declaration := module.userTypes[key]
				if declaration == nil && module.module != nil {
					for _, item := range module.module.Declarations {
						candidate, ok := item.(*ast.UserTypeDeclaration)
						if ok && candidate != nil && normalizeIdentifier(candidate.Name) == key {
							declaration = candidate
							break
						}
					}
				}
				if declaration == nil {
					continue
				}
				if recovered != nil && recoveredIdentity != identity {
					recovered, recoveredIdentity = nil, ""
					break
				}
				recovered, recoveredIdentity = declaration, identity
			}
			if recovered != nil {
				if graphErr := validateUDTValueIdentityGraph(c, value, recovered.Name, recoveredIdentity); graphErr != nil {
					return runtime.Variant{}, graphErr
				}
				return value.Clone(), nil
			}
		}
	}
	if err != nil {
		return runtime.Variant{}, err
	}
	if initial.Kind() == runtime.UserDefinedKind {
		expectedName, nameErr := initial.UserDefinedTypeName()
		if nameErr != nil {
			return runtime.Variant{}, nameErr
		}
		expectedIdentity, identityErr := initial.UserDefinedTypeIdentity()
		if identityErr != nil {
			return runtime.Variant{}, identityErr
		}
		if value.Kind() != runtime.UserDefinedKind || !c.matchesUDTValueIdentity(value, expectedName, expectedIdentity) {
			actualName, _ := value.UserDefinedTypeName()
			actualIdentity, _ := value.UserDefinedTypeIdentity()
			return runtime.Variant{}, fmt.Errorf("%w: requires UDT %s declaration %s, got %s declaration %s",
				ErrUDTTypeMismatch, expectedName, expectedIdentity, actualName, actualIdentity)
		}
		if err := validateUDTValueIdentityGraph(c, value, expectedName, expectedIdentity); err != nil {
			return runtime.Variant{}, err
		}
		return value.Clone(), nil
	}
	if !typed {
		return runtime.Variant{}, fmt.Errorf("unsupported UDT field type %q", reference.Name)
	}
	if length, fixed, lengthErr := fixedStringLength(reference); lengthErr != nil {
		return runtime.Variant{}, lengthErr
	} else if fixed {
		converted, convertErr := runtime.Convert(value, runtime.StringKind)
		if convertErr != nil {
			return runtime.Variant{}, convertErr
		}
		textValue, textErr := converted.Text()
		if textErr != nil {
			return runtime.Variant{}, textErr
		}
		units := utf16.Encode([]rune(textValue))
		if len(units) > length {
			units = units[:length]
		} else if len(units) < length {
			units = append(units, make([]uint16, length-len(units))...)
		}
		return runtime.String(string(utf16.Decode(units))), nil
	}
	return runtime.Convert(value, kind)
}


// projectObjectArrayElementTypes validates and applies the declared
// class/interface view to every element when a complete UDT object-array field
// is replaced. Interface projection is not optional: indexed Set assignment
// performs it through variable.assignValue, so aggregate assignment must
// preserve the same static interface contract.
func projectObjectArrayElementTypes(array runtime.Variant, typeName, expectedIdentity string) (runtime.Variant, error) {
	if array.Kind() != runtime.ArrayKind {
		return runtime.Variant{}, fmt.Errorf("%w: expected array of %s, got %s", ErrObjectTypeMismatch, typeName, array.Kind())
	}
	if !array.IsArrayAllocated() {
		return array.Clone(), nil
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		return runtime.Variant{}, err
	}
	defaultValue, err := array.ArrayElementDefault()
	if err != nil {
		return runtime.Variant{}, err
	}
	projected, err := runtime.ArrayWithBounds(bounds, defaultValue)
	if err != nil {
		return runtime.Variant{}, err
	}
	elements, err := array.Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	for offset, element := range elements {
		if err := validateObjectType(element, typeName); err != nil {
			return runtime.Variant{}, fmt.Errorf("array element %d: %w", offset, err)
		}
		if err := validateObjectTypeIdentity(element, typeName, expectedIdentity); err != nil {
			return runtime.Variant{}, fmt.Errorf("array element %d: %w: %v", offset, ErrObjectTypeMismatch, err)
		}
		viewed, err := interfaceViewValue(element, typeName)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("array element %d: %w: %v", offset, ErrObjectTypeMismatch, err)
		}
		indices := make([]int64, len(bounds))
		remaining := offset
		for dimension := len(bounds) - 1; dimension >= 0; dimension-- {
			length := bounds[dimension].Upper - bounds[dimension].Lower + 1
			if length <= 0 {
				return runtime.Variant{}, fmt.Errorf("%w: invalid array bounds", ErrInvalidAssignment)
			}
			indices[dimension] = bounds[dimension].Lower + int64(remaining%int(length))
			remaining /= int(length)
		}
		if err := projected.SetArrayAt(indices, viewed); err != nil {
			return runtime.Variant{}, err
		}
	}
	return projected, nil
}
