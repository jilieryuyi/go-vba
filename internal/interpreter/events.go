package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// EventHandler receives a defensive copy of an event's argument list.
type EventHandler func(arguments []runtime.Variant) error

// SubscribeEvent attaches a host-side event handler to a GoVBA class instance.
// The returned function removes the subscription and is safe to call repeatedly.
func (c *EvaluationContext) SubscribeEvent(source runtime.Variant, eventName string, handler EventHandler) (func(), error) {
	if c == nil || handler == nil {
		return nil, fmt.Errorf("%w: event handler is nil", ErrUnsupportedArgument)
	}
	object, err := source.Object()
	if err != nil {
		return nil, err
	}
	instance, ok := object.(*classInstance)
	if !ok {
		return nil, fmt.Errorf("%w: event source is not a GoVBA class instance", ErrUnsupportedMember)
	}
	if err := instance.ensureAlive(); err != nil {
		return nil, err
	}
	event := instance.class.events[normalizeIdentifier(eventName)]
	if event == nil {
		return nil, fmt.Errorf("%w: event %s.%s", ErrUnknownProcedure, instance.class.module.Name, eventName)
	}
	if event.Access == ast.PrivateAccess && !instance.isInternalCaller() {
		return nil, fmt.Errorf("%w: event %s.%s", ErrMemberNotAccessible, instance.class.module.Name, event.Name)
	}
	key := normalizeIdentifier(eventName)
	instance.nextListener++
	id := instance.nextListener
	if instance.listeners[key] == nil {
		instance.listeners[key] = make(map[uint64]EventHandler)
	}
	instance.listeners[key][id] = handler
	removed := false
	return func() {
		if removed {
			return
		}
		removed = true
		delete(instance.listeners[key], id)
		if len(instance.listeners[key]) == 0 {
			delete(instance.listeners, key)
		}
	}, nil
}

func (c *EvaluationContext) executeRaiseEvent(statement *ast.RaiseEventStatement) error {
	if statement == nil || c.currentObject.Kind() != runtime.ObjectKind {
		return fmt.Errorf("%w: RaiseEvent requires a class instance procedure", ErrUnsupportedStatement)
	}
	object, err := c.currentObject.Object()
	if err != nil {
		return err
	}
	instance, ok := object.(*classInstance)
	if !ok {
		return fmt.Errorf("%w: RaiseEvent source is not a GoVBA class instance", ErrUnsupportedStatement)
	}
	if err := instance.ensureAlive(); err != nil {
		return err
	}
	event := instance.class.events[normalizeIdentifier(statement.Name)]
	if event == nil {
		return fmt.Errorf("%w: event %s.%s", ErrUnknownProcedure, instance.class.module.Name, statement.Name)
	}
	if event.Access == ast.PrivateAccess && !instance.isInternalCaller() {
		return fmt.Errorf("%w: event %s.%s", ErrMemberNotAccessible, instance.class.module.Name, event.Name)
	}
	required := 0
	for _, parameter := range event.Parameters {
		if parameter == nil {
			return fmt.Errorf("%w: nil parameter in event %s", ErrUnsupportedArgument, event.Name)
		}
		if !parameter.Optional {
			required++
		}
	}
	if len(statement.Arguments) < required || len(statement.Arguments) > len(event.Parameters) {
		return fmt.Errorf("%w: event %s expects %d to %d arguments, got %d", ErrUnsupportedArgument, event.Name, required, len(event.Parameters), len(statement.Arguments))
	}
	arguments := make([]runtime.Variant, len(event.Parameters))
	for i, parameter := range event.Parameters {
		if i >= len(statement.Arguments) {
			if !parameter.Optional {
				return fmt.Errorf("%w: missing event argument %s", ErrUnsupportedArgument, parameter.Name)
			}
			if parameter.Default == nil {
				arguments[i] = runtime.Missing()
				continue
			}
			value, evalErr := c.Evaluate(parameter.Default)
			if evalErr != nil {
				return evalErr
			}
			arguments[i] = value
			continue
		}
		if statement.Arguments[i] == nil || statement.Arguments[i].Value == nil || statement.Arguments[i].Name != "" {
			return fmt.Errorf("%w: event arguments must be positional", ErrUnsupportedArgument)
		}
		value, evalErr := c.Evaluate(statement.Arguments[i].Value)
		if evalErr != nil {
			return evalErr
		}
		if parameter.Type != nil {
			_, kind, typed, typeErr := c.variableDefault(parameter.Type)
			if typeErr != nil {
				return typeErr
			}
			if typed {
				value, evalErr = runtime.Convert(value, kind)
				if evalErr != nil {
					return evalErr
				}
			}
		}
		arguments[i] = value
	}
	listeners := instance.listeners[normalizeIdentifier(event.Name)]
	listenerLimit := instance.nextListener
	for id := uint64(1); id <= listenerLimit; id++ {
		handler := listeners[id]
		if handler == nil {
			continue
		}
		copied := make([]runtime.Variant, len(arguments))
		for i := range arguments {
			copied[i] = arguments[i].Clone()
		}
		if err := handler(copied); err != nil {
			return fmt.Errorf("event %s handler: %w", event.Name, err)
		}
	}
	return nil
}
