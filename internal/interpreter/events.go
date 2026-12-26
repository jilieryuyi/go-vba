package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// EventHandler receives a defensive copy of an event's argument list.
type EventHandler func(arguments []runtime.Variant) error

// SubscribeEvent attaches a host-side event handler to a GoVBA class instance.
// The returned function removes the subscription and is safe to call repeatedly.
func (c *EvaluationContext) SubscribeEvent(source runtime.Variant, eventName string, handler EventHandler) (func(), error) {
	if c == nil || handler == nil {
		return nil, fmt.Errorf("%w: event handler is nil", ErrUnsupportedArgument)
	}
	releaseRegistration, err := c.beginExternalOperation()
	if err != nil {
		return nil, err
	}
	defer releaseRegistration()
	object, err := source.Object()
	if err != nil {
		return nil, err
	}
	eventSource, ok := object.(runtime.EventSource)
	if !ok {
		return nil, fmt.Errorf("%w: object does not expose event subscriptions", ErrUnsupportedMember)
	}
	// GoVBA class events are raised synchronously from VBA procedure
	// execution. Their panic conversion belongs to invokeEventHandler in
	// RaiseEvent; wrapping them in the host callback boundary would mask the
	// more specific "event handler panic" contract. Truly external event
	// sources still require the outer host panic guard.
	localClassSource := false
	if _, ok := object.(*classInstance); ok {
		localClassSource = true
	}
	callback := func(arguments []runtime.Variant) error {
		// External event sources may invoke a retained callback after Context
		// teardown has started. Each callback must acquire its own operation
		// lease; Close then either rejects the callback or observes it as
		// in-flight and defers teardown until it returns.
			releaseCallback, admissionErr := c.beginExternalOperation()
			if admissionErr != nil {
				return admissionErr
			}
			defer releaseCallback()
			copied := make([]runtime.Variant, len(arguments))
			for i := range arguments {
				// Event arguments cross an ownership boundary. Variant.Clone is
				// intentionally a borrowed/value copy and drops object leases;
				// use the receiving Environment's owner token so Automation
				// references remain valid throughout the synchronous callback.
				cloned, cloneErr := cloneEnvironmentOwnedObjectReferences(c.Variables, arguments[i])
				if cloneErr != nil {
					var pending *runtime.PendingObjectReferenceCleanup
					if errors.As(cloneErr, &pending) && pending != nil {
						c.retainPendingCloneCleanup(pending)
					}
					cleanupErr := closeExternalEventArguments(c, copied[:i])
					return errors.Join(fmt.Errorf("clone external event argument %d: %w", i+1, cloneErr), cleanupErr)
				}
				copied[i] = cloned
			}
		return invokeExternalEventHandler(c, copied, handler)
	}
	var unsubscribe func()
	if localClassSource {
		unsubscribe, err = eventSource.SubscribeEvent(eventName, callback)
	} else {
		unsubscribe, err = eventSource.SubscribeEvent(eventName, func(arguments []runtime.Variant) error {
			return invokeHostEventCallback(func() error { return callback(arguments) })
		})
	}
	if err != nil {
		if unsubscribe != nil {
			cleanupErr := invokeContextCleanup(unsubscribe, func(remove func()) error {
				remove()
				return nil
			})
			if cleanupErr != nil {
				// A source may return both an error and a live unsubscribe
				// obligation. If immediate rollback fails, transfer ownership
				// to the Context so Close can retry it instead of leaking it.
				_, retainErr := c.retainEventSubscription(unsubscribe)
				err = errors.Join(err, fmt.Errorf("cleanup subscription returned with error: %w", cleanupErr), retainErr)
			}
		}
		return nil, err
	}
	if unsubscribe == nil {
		return nil, errors.New("event source returned a nil unsubscribe function")
	}
	managedUnsubscribe, retainErr := c.retainEventSubscription(unsubscribe)
	if retainErr != nil {
		cleanupErr := invokeContextCleanup(unsubscribe, func(remove func()) error {
			remove()
			return nil
		})
		return nil, errors.Join(retainErr, cleanupErr)
	}
	return managedUnsubscribe, nil
}

func (o *classInstance) SubscribeEvent(eventName string, handler func([]runtime.Variant) error) (func(), error) {
	if err := o.ensureAlive(); err != nil {
		return nil, err
	}
	if handler == nil {
		return nil, fmt.Errorf("%w: event handler is nil", ErrUnsupportedArgument)
	}
	event := o.class.events[normalizeIdentifier(eventName)]
	if event == nil {
		return nil, fmt.Errorf("%w: event %s.%s", ErrUnknownProcedure, o.class.module.Name, eventName)
	}
	if event.Access == ast.PrivateAccess && !o.isInternalCaller() {
		return nil, fmt.Errorf("%w: event %s.%s", ErrMemberNotAccessible, o.class.module.Name, event.Name)
	}
	key := normalizeIdentifier(event.Name)
	o.eventMu.Lock()
	// Recheck after acquiring the event lock. Disposal may have started
	// between the optimistic liveness check above and listener registration.
	if err := o.ensureAlive(); err != nil {
		o.eventMu.Unlock()
		return nil, err
	}
	if o.eventClosed || o.listeners == nil {
		o.eventMu.Unlock()
		return nil, ErrObjectDisposed
	}
	o.nextListener++
	id := o.nextListener
	if o.listeners[key] == nil {
		o.listeners[key] = make(map[uint64]EventHandler)
	}
	o.listeners[key][id] = EventHandler(handler)
	o.eventMu.Unlock()
	var unsubscribeMu sync.Mutex
	removed := false
	return func() {
		unsubscribeMu.Lock()
		defer unsubscribeMu.Unlock()
		if removed {
			return
		}
		removed = true
		o.eventMu.Lock()
		delete(o.listeners[key], id)
		if len(o.listeners[key]) == 0 {
			delete(o.listeners, key)
		}
		o.eventMu.Unlock()
	}, nil
}

func normalizeExternalEventType(name string) string {
	switch normalizeIdentifier(name) {
	case "bstr", "string":
		return "string"
	case "long", "longint", "int32", "i4", "integer4":
		return "long"
	case "short", "int16", "i2", "integer":
		return "integer"
	case "byte", "ui1":
		return "byte"
	case "single", "float", "r4":
		return "single"
	case "double", "r8":
		return "double"
	case "boolean", "bool", "variant_bool":
		return "boolean"
	case "date":
		return "date"
	case "currency", "cy":
		return "currency"
	case "decimal", "dec":
		return "decimal"
	case "variant":
		return "variant"
	default:
		return normalizeIdentifier(name)
	}
}

// validateExternalWithEventsHandler checks a VBA event procedure against
// the event signature exported by the declared CoClass source interfaces.
// Local GoVBA classes keep their existing runtime subscription behavior.
func (o *classInstance) validateExternalWithEventsHandler(fieldName, eventName string, handler *ast.ProcedureDeclaration) error {
	if o == nil || o.class == nil || o.context == nil || handler == nil {
		return nil
	}
	declaredType := o.class.withEventsTypes[normalizeIdentifier(fieldName)]
	if declaredType == "" {
		return nil
	}
	sourceInterfaces := o.context.ExternalSourceInterfaces(declaredType)
	if len(sourceInterfaces) == 0 {
		return nil
	}
	var eventMember *typelib.Member
	var sourceName string
	for _, interfaceName := range sourceInterfaces {
		definition, ok := o.context.ExternalTypeDefinition(interfaceName)
		if !ok {
			return fmt.Errorf("WithEvents %s: source interface %s has no registered definition", fieldName, interfaceName)
		}
		for i := range definition.Members {
			member := &definition.Members[i]
			if normalizeIdentifier(member.Name) == normalizeIdentifier(eventName) &&
				(member.Kind == typelib.MemberMethod || member.Kind == typelib.MemberProperty) {
				if eventMember != nil {
					return fmt.Errorf("WithEvents %s.%s is ambiguous across source interfaces %s and %s", fieldName, eventName, sourceName, interfaceName)
				}
				eventMember = member
				sourceName = interfaceName
			}
		}
	}
	if eventMember == nil {
		return fmt.Errorf("WithEvents %s.%s is not declared by its source interfaces", fieldName, eventName)
	}
	parameters := make([]typelib.Parameter, 0, len(eventMember.Parameters))
	for _, parameter := range eventMember.Parameters {
		if !parameter.IsRetval && !parameter.IsLCID {
			parameters = append(parameters, parameter)
		}
	}
	minimumArguments := 0
	for i, parameter := range parameters {
		if !parameter.Optional {
			minimumArguments = i + 1
		}
	}
	if len(handler.Parameters) < minimumArguments || len(handler.Parameters) > len(parameters) {
		return fmt.Errorf("WithEvents handler %s.%s has %d parameters; %s.%s requires %d to %d",
			fieldName, eventName, len(handler.Parameters), sourceName, eventMember.Name, minimumArguments, len(parameters))
	}
	for i, actual := range handler.Parameters {
		if actual == nil {
			return fmt.Errorf("WithEvents handler %s.%s has nil parameter at position %d", fieldName, eventName, i+1)
		}
		expected := parameters[i]
		if actual.Type != nil && normalizeExternalEventType(actual.Type.Name) != "variant" &&
			expected.Type != "" && normalizeExternalEventType(actual.Type.Name) != normalizeExternalEventType(expected.Type) {
			return fmt.Errorf("WithEvents handler %s.%s parameter %d (%s) has type %s; source interface %s declares %s",
				fieldName, eventName, i+1, actual.Name, actual.Type.Name, sourceName, expected.Type)
		}
		// COM [out]/[in,out] parameters require writable storage. A source
		// parameter explicitly marked ByReference also requires a VBA ByRef
		// declaration. [in] parameters without ByReference metadata may still
		// be received by a VBA ByRef handler through a temporary cell.
		requiresByRef := expected.ByReference ||
			expected.Direction == typelib.DirectionOut ||
			expected.Direction == typelib.DirectionInOut
		if requiresByRef && actual.Passing != ast.ByRef {
			return fmt.Errorf("WithEvents handler %s.%s parameter %d (%s) must be ByRef; source interface %s declares a writable Automation parameter",
				fieldName, eventName, i+1, actual.Name, sourceName)
		}
	}
	return nil
}

func (o *classInstance) rollbackWithEventsSubscriptions(key string, subscriptions []func()) error {
	if o == nil || len(subscriptions) == 0 {
		return nil
	}
	var result error
	failed := make([]func(), 0, len(subscriptions))
	for _, unsubscribe := range subscriptions {
		if unsubscribe == nil {
			continue
		}
		if err := invokeContextCleanup(unsubscribe, func(remove func()) error {
			remove()
			return nil
		}); err != nil {
			failed = append(failed, unsubscribe)
			result = errors.Join(result, fmt.Errorf("rollback WithEvents field %s: %w", key, err))
		}
	}
	if len(failed) > 0 {
		// Serialize ownership transfer with detachWithEvents' snapshot. If
		// disposal already took its snapshot, immediately hand the newly
		// retained obligations to a fresh detach pass instead of leaving them
		// stranded after the final disposal attempt.
		o.withEventsMu.Lock()
		o.eventMu.Lock()
		if o.withEventsUnsubs == nil {
			o.withEventsUnsubs = make(map[string][]func())
		}
		o.withEventsUnsubs[key] = append(o.withEventsUnsubs[key], failed...)
		disposalStarted := o.eventClosed
		o.eventMu.Unlock()
		o.withEventsMu.Unlock()
		if disposalStarted {
			result = errors.Join(result, o.detachWithEvents())
		}
	}
	return result
}

// beginWithEventsBinding reserves one field's binding transaction without
// holding withEventsMu across adapter calls. Re-entrant or concurrent writes to
// the same field fail fast instead of waiting on adapter code that may itself
// be waiting for the caller to return.
func (o *classInstance) beginWithEventsBinding(key string) (func(), error) {
	if o == nil {
		return nil, ErrObjectDisposed
	}
	o.withEventsMu.Lock()
	o.referenceMu.Lock()
	internalTerminationCall := o.terminating && o.isInternalCaller()
	contextClosing := o.context != nil && o.context.closingState.Load() && o.context.teardownDepth.Load() == 0
	unavailable := o.disposed || o.disposing || contextClosing && !internalTerminationCall
	o.referenceMu.Unlock()
	if unavailable {
		o.withEventsMu.Unlock()
		return nil, ErrObjectDisposed
	}
	if o.withEventsBinding == nil {
		o.withEventsBinding = make(map[string]bool)
	}
	if o.withEventsBinding[key] {
		o.withEventsMu.Unlock()
		return nil, fmt.Errorf("WithEvents field %s binding is already in progress", key)
	}
	o.withEventsBinding[key] = true
	// Keep the instance alive during adapter Subscribe calls as well as the
	// final assignment commit. Otherwise Context.Close could dispose the
	// instance while binding is still preparing subscriptions, before the
	// narrower commit pin is acquired.
	o.withEventsCommits++
	o.withEventsMu.Unlock()

	var once sync.Once
	release := func() {
		once.Do(func() {
			o.withEventsMu.Lock()
			delete(o.withEventsBinding, key)
			if o.withEventsCommits > 0 {
				o.withEventsCommits--
			}
			o.withEventsMu.Unlock()
		})
	}
	return release, nil
}

// beginWithEventsCommit pins the instance's field storage against disposal
// while assignValue runs. It deliberately does not retain withEventsMu: the
// assignment can release an old object and synchronously execute Host/VBA
// lifecycle callbacks. Disposal observes the pin and returns a retryable
// in-progress error instead of deadlocking on a re-entrant callback.
func (o *classInstance) beginWithEventsCommit() error {
	if o == nil {
		return ErrObjectDisposed
	}
	o.withEventsMu.Lock()
	defer o.withEventsMu.Unlock()
	o.referenceMu.Lock()
	internalTerminationCall := o.terminating && o.isInternalCaller()
	contextClosing := o.context != nil && o.context.closingState.Load() && o.context.teardownDepth.Load() == 0
	unavailable := o.disposed || o.disposing || contextClosing && !internalTerminationCall
	o.referenceMu.Unlock()
	if unavailable {
		return ErrObjectDisposed
	}
	o.eventMu.RLock()
	closed := o.eventClosed
	o.eventMu.RUnlock()
	if closed {
		return ErrObjectDisposed
	}
	o.withEventsCommits++
	return nil
}

func (o *classInstance) endWithEventsCommit() {
	if o == nil {
		return
	}
	o.withEventsMu.Lock()
	if o.withEventsCommits > 0 {
		o.withEventsCommits--
	}
	o.withEventsMu.Unlock()
}

// canonicalWithEventsStorage returns the storage cell that owns a WithEvents
// field's value. The cell published in the instance Environment is a proxy
// whose writeValue re-enters bindWithEvents, so callers that pass the field
// cell back must be resolved to the underlying storage before a reservation is
// taken.
func canonicalWithEventsStorage(cell *variable) *variable {
	if cell == nil {
		return nil
	}
	return cell.withEventsTarget
}

func (o *classInstance) bindWithEvents(fieldName string, storage *variable, value runtime.Variant, kind ast.AssignmentKind) error {
	if kind != ast.SetAssignment {
		return fmt.Errorf("%w: WithEvents field %s requires Set assignment", ErrInvalidAssignment, fieldName)
	}
	key := normalizeIdentifier(fieldName)
	// The field cell exposed to callers is a proxy whose writeValue re-enters
	// bindWithEvents. Resolve it back to the canonical storage cell so the
	// assignment below cannot re-enter this same field reservation.
	if canonical := canonicalWithEventsStorage(storage); canonical != nil {
		storage = canonical
	}
	unlock, reserveErr := o.beginWithEventsBinding(key)
	if reserveErr != nil {
		return reserveErr
	}
	rollbackAndReturn := func(cause error, subscriptions []func()) error {
		// Keep the per-field reservation until every partially-created
		// subscription has either been removed or transferred to retry
		// ownership. This prevents a new candidate generation from making
		// callbacks from the failed candidate appear current.
		rollbackErr := o.rollbackWithEventsSubscriptions(key, subscriptions)
		unlock()
		return errors.Join(cause, rollbackErr)
	}
	// Adapter Subscribe calls below run without withEventsMu held. The
	// per-field reservation prevents overlapping writes to this field while
	// still allowing unrelated WithEvents fields to bind independently.
	if err := o.ensureAlive(); err != nil {
		unlock()
		return err
	}
	o.eventMu.RLock()
	if o.eventClosed {
		o.eventMu.RUnlock()
		unlock()
		return ErrObjectDisposed
	}
	nextGeneration := o.withEventsGeneration[key] + 1
	o.eventMu.RUnlock()
	var nextUnsubs []func()
	if value.Kind() == runtime.ObjectKind {
		object, err := value.Object()
		if err != nil {
			unlock()
			return err
		}
		automationSource, hasAutomationEvents := object.(runtime.AutomationEventSource)
		source, hasLegacyEvents := object.(runtime.EventSource)
		if !hasAutomationEvents && !hasLegacyEvents {
			unlock()
			return fmt.Errorf("%w: WithEvents source %s does not expose events", ErrUnsupportedMember, fieldName)
		}
		prefix := key + "_"
		for _, declaration := range o.class.module.Declarations {
			procedure, ok := declaration.(*ast.ProcedureDeclaration)
			if !ok || procedure == nil || procedure.Kind != ast.SubProcedure {
				continue
			}
			procedureName := normalizeIdentifier(procedure.Name)
			if !strings.HasPrefix(procedureName, prefix) || len(procedureName) == len(prefix) {
				continue
			}
			// Use the normalized identifier for slicing as well as prefix matching.
			// Case folding can change UTF-8 byte length (for example, the Kelvin
			// sign K folds to k), so slicing the original name by len(fieldName)
			// can select the wrong event suffix or even split a rune.
			eventName := procedureName[len(prefix):]
			handler := procedure
			if err := o.validateExternalWithEventsHandler(fieldName, eventName, handler); err != nil {
				return rollbackAndReturn(err, nextUnsubs)
			}
			generation := nextGeneration
			var unsubscribe func()
			if hasAutomationEvents {
				unsubscribe, err = automationSource.SubscribeAutomationEvent(eventName, func(arguments []runtime.AutomationEventArgument) error {
					var callbackCleanupErr error
					callbackErr := invokeHostEventCallback(func() error {
						if !o.beginWithEventsCallback(key, generation) {
							return nil
						}
						defer o.endWithEventsCallback()
						if err := o.ensureAlive(); err != nil {
							return err
						}
						// A VBA event procedure may omit trailing Optional parameters
						// from the source interface. Do not forward those extra host
						// arguments to a shorter handler: the procedure binder correctly
						// rejects excess positional arguments.
						argumentCount := len(arguments)
						if argumentCount > len(handler.Parameters) {
							for i := len(handler.Parameters); i < argumentCount; i++ {
								if !arguments[i].Optional {
									return fmt.Errorf("WithEvents %s.%s received undeclared non-Optional Automation argument %d (%s)",
										fieldName, eventName, i+1, arguments[i].Name)
								}
							}
							argumentCount = len(handler.Parameters)
						}
						supplied := make([]HostCallArgument, argumentCount)
						stagedReferences, stagingErr := automationEventStagedReferences(fieldName, eventName, handler.Parameters, arguments[:argumentCount])
						if stagingErr != nil {
							return stagingErr
						}
						var defaultValues []runtime.Variant
						defer func() {
							if o.context != nil {
								callbackCleanupErr = errors.Join(callbackCleanupErr, o.context.closeTemporaryVariants(defaultValues))
							}
						}()
						for i := 0; i < argumentCount; i++ {
							argument := arguments[i]
							value := argument.Value.Clone()
							if argument.Missing {
								// Host event adapters signal an omitted Optional argument with
								// Missing. Evaluate the handler's VBA default in the declaring
								// class scope, not the source interface's default value.
								defaultArgument, defaultErr := bindOptionalClassProcedureArgument(o.context, o, handler.Parameters[i])
								if defaultErr != nil {
									return defaultErr
								}
								value = defaultArgument.value.Clone()
								defaultValues = append(defaultValues, defaultArgument.value)
							}
							if !argument.Missing && handler.Parameters[i] != nil &&
								handler.Parameters[i].Passing == ast.ByRef && argument.ByReference && argument.Direction == "inout" && handler.Parameters[i].Type != nil {
								_, expectedKind, _, typeErr := o.context.variableDefault(handler.Parameters[i].Type)
								if typeErr != nil {
									return fmt.Errorf("WithEvents %s.%s parameter %s type: %w", fieldName, eventName, handler.Parameters[i].Name, typeErr)
								}
								// Variant and object declarations have no scalar storage
								// kind to enforce. Concrete scalar/UDT ByRef parameters
								// require matching storage rather than coercion.
								if expectedKind != runtime.EmptyKind && expectedKind != runtime.NothingKind && value.Kind() != expectedKind {
									return fmt.Errorf("%w: WithEvents %s.%s ByRef parameter %s requires %v storage, got %v", ErrUnsupportedArgument, fieldName, eventName, handler.Parameters[i].Name, expectedKind, value.Kind())
								}
							}
							supplied[i] = HostCallArgument{Value: value, Reference: stagedReferences[i]}
						}
						_, updated, invokeErr := o.invokeNamedProcedure(handler, supplied)
						if invokeErr != nil {
							return invokeErr
						}
						return writeBackAutomationEventArguments(fieldName, eventName, handler.Parameters, arguments, updated)
					})
					callbackErr = errors.Join(callbackErr, callbackCleanupErr)
					if callbackErr != nil && o.context != nil {
						o.context.recordRuntimeError(callbackErr)
					}
					return callbackErr
				})
			} else {
				unsubscribe, err = source.SubscribeEvent(eventName, func(arguments []runtime.Variant) error {
					callbackErr := invokeHostEventCallback(func() error {
						if !o.beginWithEventsCallback(key, generation) {
							return nil
						}
						defer o.endWithEventsCallback()
						if err := o.ensureAlive(); err != nil {
							return err
						}
						_, invokeErr := o.invoke(handler, arguments)
						return invokeErr
					})
					if callbackErr != nil && o.context != nil {
						o.context.recordRuntimeError(callbackErr)
					}
					return callbackErr
				})
			}
			if err == nil && unsubscribe == nil {
				err = errors.New("event source returned a nil unsubscribe function")
			}
			if err != nil {
				// Some adapters violate the failure-atomicity contract and return
				// both an error and a live unsubscribe callback. Treat that callback
				// as an owned partial subscription and roll it back with prior events.
				if unsubscribe != nil {
					nextUnsubs = append(nextUnsubs, unsubscribe)
				}
				return rollbackAndReturn(fmt.Errorf("WithEvents %s.%s: %w", fieldName, eventName, err), nextUnsubs)
			}
			nextUnsubs = append(nextUnsubs, unsubscribe)
		}
	}
	// Keep the previous source alive until its event generation has been
	// invalidated and its subscriptions have been detached. Replacing the
	// field can release its final owned reference; without this temporary
	// lease, the old source's Class_Terminate could raise an event while the
	// sink still admits callbacks from the old generation.
	var previousSourceHold runtime.Variant
	hasPreviousSourceHold := storage.value.Kind() == runtime.ObjectKind
	if hasPreviousSourceHold {
		var retainErr error
		previousSourceHold, retainErr = runtime.CloneOwnedObjectReferences(storage.value)
		if retainErr != nil {
			return rollbackAndReturn(fmt.Errorf("retain previous WithEvents source %s during replacement: %w", fieldName, retainErr), nextUnsubs)
		}
	}
	releasePreviousSourceHold := func() error {
		if !hasPreviousSourceHold {
			return nil
		}
		closeErr := func() (result error) {
			completed := false
			defer func() {
				if !completed {
					recovered := recover()
					result = fmt.Errorf("release previous WithEvents source %s panic: %v", fieldName, recovered)
				}
			}()
			result = runtime.CloseOwnedObjectReferences(previousSourceHold)
			completed = true
			return result
		}()
		if closeErr != nil {
			// Preserve a failed release on the field variable so Environment
			// cleanup can retry it instead of losing the temporary lease.
			storage.pendingObjectCleanup = append(storage.pendingObjectCleanup, previousSourceHold)
		}
		return closeErr
	}
	// Serialize the final storage write and generation publication against
	// disposal. detachWithEvents takes this same mutex before closing the event
	// gate. Thus either disposal closes the gate first (and no assignment occurs),
	// or this commit publishes completely before disposal can snapshot cleanup.
	// Adapter Subscribe/Unsubscribe callbacks are never invoked in this section.
	if err := o.beginWithEventsCommit(); err != nil {
		rollbackErr := o.rollbackWithEventsSubscriptions(key, nextUnsubs)
		unlock()
		return errors.Join(err, releasePreviousSourceHold(), rollbackErr)
	}
	// assignValue can release an owned object reference. That release may run
	// Class_Terminate and re-enter this instance, so no WithEvents mutex may be
	// held across the assignment. The commit pin makes disposal retry instead.
	assignErr := storage.assignValue(value, ast.SetAssignment)
	assignmentCommitted := errors.Is(assignErr, errAssignmentCommitted)
	if assignErr != nil && !assignmentCommitted {
		rollbackErr := o.rollbackWithEventsSubscriptions(key, nextUnsubs)
		releaseErr := releasePreviousSourceHold()
		o.endWithEventsCommit()
		unlock()
		return errors.Join(assignErr, releaseErr, rollbackErr)
	}
	// replaceOwnedValue can report a cleanup error after the new value has
	// already been installed. In that case rolling back the candidate
	// subscriptions would leave the field pointing at an unobserved source.
	// Publish its generation exactly as for a nil error, then report the
	// post-commit cleanup error to the caller.
	o.withEventsMu.Lock()
	o.eventMu.Lock()
	oldUnsubs := o.withEventsUnsubs[key]
	o.withEventsGeneration[key] = nextGeneration
	o.withEventsUnsubs[key] = nextUnsubs
	o.eventMu.Unlock()
	o.withEventsMu.Unlock()
	// The new binding and generation are now published atomically. Keep the
	// commit pin until all adapter cleanup and the previous-source lease release
	// have completed: either callback may synchronously re-enter disposal.
	// Drop the per-field reservation before invoking adapter-owned cleanup.
	unlock()
	unsubscribeErr := o.rollbackWithEventsSubscriptions(key, oldUnsubs)
	// Only now can the old source reach its final release and run
	// Class_Terminate. Its callbacks have already been rejected by generation.
	releaseErr := releasePreviousSourceHold()
	o.endWithEventsCommit()
	if unsubscribeErr != nil {
		// The new binding is already committed. Report the old-source cleanup
		// failure explicitly so callers are not misled into assuming that the
		// assignment itself was rolled back.
		unsubscribeErr = fmt.Errorf("WithEvents %s binding committed, but previous subscription cleanup failed: %w",
			fieldName, unsubscribeErr)
	}
	if assignmentCommitted {
		assignErr = fmt.Errorf("WithEvents %s binding committed, but field assignment cleanup failed: %w", fieldName, assignErr)
	}
	return errors.Join(assignErr, unsubscribeErr, releaseErr)
}

func (o *classInstance) withEventsGenerationMatches(key string, generation uint64) bool {
	if o == nil {
		return false
	}
	o.eventMu.RLock()
	defer o.eventMu.RUnlock()
	return !o.eventClosed && o.withEventsGeneration[key] == generation
}

func (o *classInstance) detachWithEvents() error {
	if o == nil {
		return nil
	}

	// A concurrent or re-entrant detach request cannot take a second snapshot
	// while the current pass is executing adapter callbacks. Record the request;
	// the active pass consumes newly published obligations when its callbacks
	// succeed. If a callback fails, retain all failed obligations for the next
	// explicit detach instead of synchronously retrying the same failing callback.
	o.withEventsMu.Lock()
	if o.withEventsDetachActive {
		o.withEventsDetachRetry = true
		o.withEventsMu.Unlock()
		return nil
	}
	o.withEventsDetachActive = true
	o.withEventsMu.Unlock()

	var result error
	detachPasses := 0
	for {
		detachPasses++
		o.withEventsMu.Lock()
		o.eventMu.Lock()
		alreadyClosed := o.eventClosed
		o.eventClosed = true
		subscriptionsByField := o.withEventsUnsubs
		o.withEventsUnsubs = make(map[string][]func())
		if !alreadyClosed {
			for key := range subscriptionsByField {
				o.withEventsGeneration[key]++
			}
		}
		o.eventMu.Unlock()
		o.withEventsMu.Unlock()

		failed := make(map[string][]func())
		// Map iteration would make adapter teardown order nondeterministic.
		// Stable field ordering keeps host-visible release behavior and
		// aggregated diagnostics reproducible across runs.
		fieldKeys := make([]string, 0, len(subscriptionsByField))
		for key := range subscriptionsByField {
			fieldKeys = append(fieldKeys, key)
		}
		sort.Strings(fieldKeys)
		for _, key := range fieldKeys {
			subscriptions := subscriptionsByField[key]
			for _, unsubscribe := range subscriptions {
				if unsubscribe == nil {
					continue
				}
				if err := invokeContextCleanup(unsubscribe, func(remove func()) error {
					remove()
					return nil
				}); err != nil {
					failed[key] = append(failed[key], unsubscribe)
					result = errors.Join(result, fmt.Errorf("unsubscribe WithEvents field %s: %w", key, err))
				}
			}
		}

		// Publish failed cleanup obligations under the same lock order used by
		// the snapshot phase. This prevents a second detach from taking a
		// snapshot between failure publication and ownership transfer.
		o.withEventsMu.Lock()
		o.eventMu.Lock()
		for key, subscriptions := range failed {
			o.withEventsUnsubs[key] = append(o.withEventsUnsubs[key], subscriptions...)
		}
		retry := o.withEventsDetachRetry
		o.withEventsDetachRetry = false
		if retry && len(o.withEventsUnsubs) == 0 {
			// A concurrent request may arrive even though this pass completed
			// all of its work. Retry only when callbacks actually published
			// another cleanup obligation; otherwise consume the redundant request.
			retry = false
		}
		if retry && result != nil {
			// Do not immediately retry a callback that failed in this pass.
			// In particular, an Unsubscribe callback may re-enter detachWithEvents
			// and request another pass before returning an error. Retrying the same
			// failed callback synchronously would repeat that request forever.
			// Keep the failed obligations queued for the next explicit detach.
			retry = false
		}
		if retry && detachPasses >= 2 {
			// Bound one explicit detach to its initial snapshot and one retry
			// pass. A cleanup callback can publish another failed obligation
			// while returning successfully; repeatedly following such reentrant
			// publications would otherwise keep this call alive indefinitely.
			// Leave any newly published obligations queued for the next explicit
			// detach and make the incomplete cleanup visible to the caller.
			result = errors.Join(result, errors.New("WithEvents cleanup remains pending after reentrant retry pass"))
			retry = false
		}
		if !retry {
			o.withEventsDetachActive = false
			// Do not retain an allocated-but-empty ownership registry after
			// every unsubscribe obligation has completed. Disposal exposes
			// this state as part of the fully-released instance invariant.
			if len(o.withEventsUnsubs) == 0 {
				o.withEventsUnsubs = nil
			}
		}
		o.eventMu.Unlock()
		o.withEventsMu.Unlock()
		if !retry {
			return result
		}
		// The next iteration retries retained failures. Keep the active flag
		// set across iterations so re-entrant requests coalesce safely.
	}
}

// snapshotEventHandlers returns a stable, registration-ordered handler list.
// It releases the lock before user callbacks, allowing safe subscription changes.
func (o *classInstance) isEventClosed() bool {
	if o == nil {
		return true
	}
	o.eventMu.RLock()
	defer o.eventMu.RUnlock()
	return o.eventClosed
}

func (o *classInstance) snapshotEventHandlers(eventName string) []EventHandler {
	if o == nil {
		return nil
	}
	o.eventMu.RLock()
	defer o.eventMu.RUnlock()
	listeners := o.listeners[normalizeIdentifier(eventName)]
	ids := make([]uint64, 0, len(listeners))
	for id, handler := range listeners {
		if handler != nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	handlers := make([]EventHandler, 0, len(ids))
	for _, id := range ids {
		if handler := listeners[id]; handler != nil {
			handlers = append(handlers, handler)
		}
	}
	return handlers
}

// invokeHostEventCallback contains panics from callbacks entered by a host event source.
// Unlike RaiseEvent, these callbacks are entered from an external source and
// must never unwind through a COM/host callback boundary.
func invokeHostEventCallback(callback func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			if panicErr, ok := recovered.(error); ok && panicErr != nil {
				err = fmt.Errorf("host event callback panic: %w", panicErr)
			} else {
				err = fmt.Errorf("host event callback panic: %v", recovered)
			}
		}
	}()
	err = callback()
	completed = true
	return err
}

func invokeEventHandler(handler EventHandler, arguments []runtime.Variant) (err error) {
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			if panicErr, ok := recovered.(error); ok && panicErr != nil {
				err = fmt.Errorf("event handler panic: %w", panicErr)
			} else {
				err = fmt.Errorf("event handler panic: %v", recovered)
			}
		}
	}()
	err = handler(arguments)
	completed = true
	return err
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
	// Snapshot the invocation list before calling user code. Event handlers may
	// unsubscribe, subscribe, or release the source while an event is in flight.
	// Those mutations affect the next RaiseEvent, not this dispatch.
	handlers := instance.snapshotEventHandlers(event.Name)
	previousDispatchSource := c.eventDispatchSource
	c.eventDispatchSource = instance
	defer func() { c.eventDispatchSource = previousDispatchSource }()
	for _, handler := range handlers {
		// A callback may explicitly release the event source. Once disposal
		// begins, do not invoke additional callbacks from the stale snapshot.
		if instance.isEventClosed() {
			break
		}
		copied := make([]runtime.Variant, len(arguments))
		for i := range arguments {
			copied[i] = arguments[i].Clone()
		}
		if err := invokeEventHandler(handler, copied); err != nil {
			return fmt.Errorf("event %s handler: %w", event.Name, err)
		}
	}
	return nil
}

// writeBackAutomationEventArguments applies event ByRef updates after the VBA
// handler has completed successfully. It snapshots every target before the
// first write and makes a best-effort rollback if a later target rejects a
// write, avoiding silent partial updates across multiple event arguments.
type automationEventReferenceKey struct {
	kind  uint8
	value any
}

func isNilAutomationDispatchReference(reference runtime.DispatchReference) bool {
	if reference == nil {
		return true
	}
	value := reflect.ValueOf(reference)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Ptr, reflect.Slice, reflect.UnsafePointer:
		return value.IsNil()
	default:
		return false
	}
}

func automationEventReferenceKeyFor(reference runtime.DispatchReference) (automationEventReferenceKey, bool) {
	if isNilAutomationDispatchReference(reference) {
		return automationEventReferenceKey{}, false
	}
	if identified, ok := reference.(runtime.AutomationEventReferenceIdentity); ok {
		identity := identified.AutomationEventReferenceIdentity()
		if identity != nil {
			identityValue := reflect.ValueOf(identity)
			identityKind := identityValue.Kind()
			isNilIdentity := (identityKind == reflect.Chan || identityKind == reflect.Func ||
				identityKind == reflect.Interface || identityKind == reflect.Map ||
				identityKind == reflect.Ptr || identityKind == reflect.Slice ||
				identityKind == reflect.UnsafePointer) && identityValue.IsNil()
			if !isNilIdentity && reflect.TypeOf(identity).Comparable() {
				return automationEventReferenceKey{kind: 1, value: identity}, true
			}
		}
	}
	referenceType := reflect.TypeOf(reference)
	if referenceType != nil && referenceType.Comparable() {
		return automationEventReferenceKey{kind: 2, value: reference}, true
	}
	return automationEventReferenceKey{}, false
}

type automationEventStagedReference struct {
	value    *runtime.Variant
	identity string
}

func (r *automationEventStagedReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *automationEventStagedReference) Write(value runtime.Variant) error {
	*r.value = value.Clone()
	return nil
}

func (r *automationEventStagedReference) ArgumentReferenceIdentity() string {
	return r.identity
}

// automationEventStagedReferences gives the VBA handler local references that
// preserve event-argument aliases without writing to the Automation source.
// The outer event write-back remains the sole operation that mutates host storage.
func isWritableAutomationEventReference(parameter *ast.Parameter, argument runtime.AutomationEventArgument) bool {
	return parameter != nil && parameter.Passing == ast.ByRef &&
		!argument.Missing && argument.ByReference &&
		(argument.Direction == "out" || argument.Direction == "inout") &&
		!isNilAutomationDispatchReference(argument.Reference)
}

// automationEventStagedReferences gives the VBA handler local references that
// preserve event-argument aliases without writing to the Automation source.
// Validate every eligible host reference before constructing any staged cells:
// a late preflight failure must not leave a partially prepared argument set.
func automationEventStagedReferences(fieldName, eventName string, parameters []*ast.Parameter, source []runtime.AutomationEventArgument) ([]runtime.ArgumentReference, error) {
	for i, argument := range source {
		if i >= len(parameters) || !isWritableAutomationEventReference(parameters[i], argument) {
			continue
		}
		if lifecycle, ok := argument.Reference.(runtime.DispatchReferenceLifecycle); ok {
			if err := lifecycle.ValidateDispatchReference(); err != nil {
				return nil, fmt.Errorf("WithEvents %s.%s ByRef parameter %s reference is no longer valid before handler invocation: %w",
					fieldName, eventName, parameters[i].Name, err)
			}
		}
	}

	result := make([]runtime.ArgumentReference, len(source))
	groups := make(map[automationEventReferenceKey]*runtime.Variant)
	identities := make(map[automationEventReferenceKey]string)
	for i, argument := range source {
		if i >= len(parameters) || !isWritableAutomationEventReference(parameters[i], argument) {
			continue
		}
		key, ok := automationEventReferenceKeyFor(argument.Reference)
		if !ok {
			key = automationEventReferenceKey{kind: 3, value: i}
		}
		value := groups[key]
		if value == nil {
			initial := argument.Value.Clone()
			value = &initial
			groups[key] = value
			// The identity is invocation-local. Derive it from the first
			// argument position rather than formatting adapter-owned identity
			// values, whose String/Formatter methods need not be injective.
			identities[key] = fmt.Sprintf("automation-event:%d", i)
		}
		result[i] = &automationEventStagedReference{value: value, identity: identities[key]}
	}
	return result, nil
}

func writeBackAutomationEventArguments(fieldName, eventName string, parameters []*ast.Parameter, source []runtime.AutomationEventArgument, updated []HostCallArgument) error {
	expectedUpdated := len(source)
	if expectedUpdated > len(parameters) {
		expectedUpdated = len(parameters)
	}
	if len(updated) != expectedUpdated {
		return fmt.Errorf("WithEvents %s.%s returned %d updated argument(s), expected %d",
			fieldName, eventName, len(updated), expectedUpdated)
	}
	type pendingWrite struct {
		name      string
		reference runtime.DispatchReference
		key       automationEventReferenceKey
		hasKey    bool
		before    runtime.Variant
		after     runtime.Variant
	}
	// Validate the complete write set before reading any caller-owned
	// storage. A late expired reference must not cause earlier references
	// to be observed as a side effect of an ultimately rejected write-back.
	for i, parameter := range parameters {
		if i >= len(source) || i >= len(updated) || parameter == nil ||
			parameter.Passing != ast.ByRef || source[i].Missing || !source[i].ByReference ||
			(source[i].Direction != "out" && source[i].Direction != "inout") ||
			source[i].Reference == nil {
			continue
		}
		reference := source[i].Reference
		if isNilAutomationDispatchReference(reference) {
			return fmt.Errorf("WithEvents %s.%s ByRef parameter %s has a nil Automation reference", fieldName, eventName, parameter.Name)
		}
		if lifecycle, ok := reference.(runtime.DispatchReferenceLifecycle); ok {
			if err := lifecycle.ValidateDispatchReference(); err != nil {
				return fmt.Errorf("WithEvents %s.%s ByRef parameter %s reference is no longer valid: %w", fieldName, eventName, parameter.Name, err)
			}
		}
	}
	pending := make([]pendingWrite, 0, len(parameters))
	pendingByKey := make(map[automationEventReferenceKey]int)
	// Adapters may wrap one physical storage location in different Go
	// objects. A stable comparable identity makes those wrappers one
	// transaction; legacy comparable references retain exact-handle behavior.
	snapshots := make(map[automationEventReferenceKey]runtime.Variant)
	for i, parameter := range parameters {
		if i >= len(source) || i >= len(updated) || parameter == nil ||
			parameter.Passing != ast.ByRef || source[i].Missing || !source[i].ByReference ||
			(source[i].Direction != "out" && source[i].Direction != "inout") ||
			source[i].Reference == nil {
			continue
		}
		reference := source[i].Reference
		if isNilAutomationDispatchReference(reference) {
			return fmt.Errorf("WithEvents %s.%s ByRef parameter %s has a nil Automation reference", fieldName, eventName, parameter.Name)
		}
		key, hasKey := automationEventReferenceKeyFor(reference)
		before, hasSnapshot := runtime.Variant{}, false
		if hasKey {
			before, hasSnapshot = snapshots[key]
		}
		if !hasSnapshot {
			var err error
			before, err = reference.Read()
			if err != nil {
				return fmt.Errorf("WithEvents %s.%s ByRef parameter %s snapshot: %w", fieldName, eventName, parameter.Name, err)
			}
			before = before.Clone()
			if hasKey {
				snapshots[key] = before
			}
		}
		if hasKey {
			if pendingIndex, exists := pendingByKey[key]; exists {
				// Aliased VBA parameters share one staged value. Retain one
				// host write per physical location, using the final parameter
				// snapshot as a defensive fallback for adapters.
				pending[pendingIndex].after = updated[i].Value.Clone()
				continue
			}
		}
		pending = append(pending, pendingWrite{
			name: parameter.Name, reference: reference, key: key, hasKey: hasKey,
			before: before.Clone(), after: updated[i].Value.Clone(),
		})
		if hasKey {
			pendingByKey[key] = len(pending) - 1
		}
	}
	rollback := func(last int, cause error) error {
		rollbackErrors := make([]error, 0)
		rolledBack := make(map[automationEventReferenceKey]struct{})
		for j := last; j >= 0; j-- {
			reference := pending[j].reference
			if pending[j].hasKey {
				if _, alreadyRolledBack := rolledBack[pending[j].key]; alreadyRolledBack {
					continue
				}
				rolledBack[pending[j].key] = struct{}{}
			}
			if lifecycle, ok := reference.(runtime.DispatchReferenceLifecycle); ok {
				if rollbackErr := lifecycle.ValidateDispatchReference(); rollbackErr != nil {
					rollbackErrors = append(rollbackErrors, fmt.Errorf("parameter %s rollback reference is no longer valid: %w", pending[j].name, rollbackErr))
					continue
				}
			}
			if rollbackErr := reference.Write(pending[j].before); rollbackErr != nil {
				rollbackErrors = append(rollbackErrors, fmt.Errorf("parameter %s rollback: %w", pending[j].name, rollbackErr))
			}
		}
		if len(rollbackErrors) > 0 {
			return errors.Join(cause, fmt.Errorf("rollback incomplete: %w", errors.Join(rollbackErrors...)))
		}
		return cause
	}
	for i, write := range pending {
		if lifecycle, ok := write.reference.(runtime.DispatchReferenceLifecycle); ok {
			if err := lifecycle.ValidateDispatchReference(); err != nil {
				writeErr := fmt.Errorf("WithEvents %s.%s ByRef parameter %s write-back reference is no longer valid: %w", fieldName, eventName, write.name, err)
				return rollback(i-1, writeErr)
			}
		}
		if err := write.reference.Write(write.after); err != nil {
			writeErr := fmt.Errorf("WithEvents %s.%s ByRef parameter %s write-back: %w", fieldName, eventName, write.name, err)
			// The failing Write may have partially mutated host storage.
			return rollback(i, writeErr)
		}
	}
	return nil
}

// invokeExternalEventHandler owns the callback-scoped object references until
// the handler returns. Its defer also runs when user/Host callback code panics;
// close failures are retained for EvaluationContext.Close retry.
func invokeExternalEventHandler(c *EvaluationContext, arguments []runtime.Variant, handler EventHandler) (result error) {
	defer func() {
		result = errors.Join(result, closeExternalEventArguments(c, arguments))
	}()
	// Do not convert panics here. For GoVBA class events, RaiseEvent's
	// invokeEventHandler is the correct boundary; for external event sources,
	// invokeHostEventCallback must see the original panic so it can attach the
	// host callback boundary context. The caller selects the appropriate
	// boundary based on how the event was entered.
	return handler(arguments)
}

// closeExternalEventArguments releases in reverse acquisition order. A failed
// release keeps the exact Variant graph in the Context's ordered cleanup queue.
func closeExternalEventArguments(c *EvaluationContext, arguments []runtime.Variant) error {
	var result error
	for i := len(arguments) - 1; i >= 0; i-- {
		value := arguments[i]
		cleanupErr := func() (err error) {
			completed := false
			defer func() {
				if !completed {
					recovered := recover()
					err = fmt.Errorf("release external event argument %d panic: %v", i+1, recovered)
				}
			}()
			err = runtime.CloseOwnedObjectReferences(value)
			completed = true
			return err
		}()
		if cleanupErr != nil {
			if c != nil {
				c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(value))
			}
			result = errors.Join(result, fmt.Errorf("release external event argument %d: %w", i+1, cleanupErr))
		}
	}
	return result
}
