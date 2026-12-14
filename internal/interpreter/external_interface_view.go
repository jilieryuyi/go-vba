package interpreter

import (
	"fmt"
	"strings"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

// ExternalInterfaceTypeIdentityProvider optionally reports the canonical
// TypeIdentity of a particular interface implemented by a host object. This
// differs from the object's coclass/concrete identity and is used when a
// projected interface view is dispatched through its declaring Type Library.
type ExternalInterfaceTypeIdentityProvider interface {
	VBAInterfaceTypeIdentity(interfaceName string) string
}

// ExternalInterfaceIdentityMembershipProvider answers membership queries by
// canonical identity. It is required when one host implements same-named
// interfaces from multiple Type Libraries, where a name-only query is ambiguous.
type ExternalInterfaceIdentityMembershipProvider interface {
	ImplementsVBAInterfaceIdentity(identityKey string) bool
}

// externalInterfaceView is a typed reference to an interface implemented by
// an opaque host object. It changes the VBA-visible static type while keeping
// dispatch and object identity attached to the original host instance.
type externalInterfaceView struct {
	instance      runtime.Object
	interfaceName string
	identityKey   string
}

// externalInterfaceNoopLease preserves the historical borrowed-host behavior
// for adapters that do not expose an ownership protocol. Hosts that do expose
// ObjectReferenceOwner are retained through the projected view.
type externalInterfaceNoopLease struct{}

func (externalInterfaceNoopLease) Close() error { return nil }

// unwrapExternalInterfaceViews peels every typed interface projection off a
// Host object so identity and storage resolution see the underlying receiver.
// Bindings that hold an interface projection are split across separate cells
// otherwise, and interface queries would refuse an already-projected value.
// A malformed projection chain that points back at itself is reported as a
// disposed object instead of looping forever.
func unwrapExternalInterfaceViews(object runtime.Object) (runtime.Object, error) {
	var seen map[runtime.Object]bool
	for {
		switch view := object.(type) {
		case *externalInterfaceView:
			if view == nil || view.instance == nil {
				return nil, ErrObjectDisposed
			}
			if seen[view] {
				return nil, ErrObjectDisposed
			}
			if seen == nil {
				seen = make(map[runtime.Object]bool, 2)
			}
			seen[view] = true
			object = view.instance
		case *classInterfaceView:
			if view == nil || view.instance == nil {
				return nil, ErrObjectDisposed
			}
			if seen[view] {
				return nil, ErrObjectDisposed
			}
			if seen == nil {
				seen = make(map[runtime.Object]bool, 2)
			}
			seen[view] = true
			object = view.instance
		default:
			return object, nil
		}
	}
}

// RetainObjectReference forwards ownership to the underlying Host object when
// it supports the runtime lease contract. A projected interface is not a new
// Host object and must never manufacture an independent ownership identity.

// RetainObjectReferenceFor forwards the receiving owner identity when the
// underlying Host adapter supports it. Legacy Host ownership contracts remain
// compatible through the existing retain path.
func (v *externalInterfaceView) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if v == nil || v.instance == nil {
		return nil, ErrObjectDisposed
	}
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	if tokenOwner, ok := v.instance.(runtime.ObjectReferenceOwnerWithToken); ok {
		return tokenOwner.RetainObjectReferenceFor(owner)
	}
	return v.RetainObjectReference()
}

func (v *externalInterfaceView) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	if v == nil || v.instance == nil {
		return nil, ErrObjectDisposed
	}
	if owner, ok := v.instance.(runtime.ObjectReferenceOwner); ok {
		lease, err := owner.RetainObjectReference()
		if err != nil {
			return lease, err
		}
		if lease == nil {
			return nil, fmt.Errorf("retain external interface reference: Host returned a nil lease without an error")
		}
		return lease, nil
	}
	// Preserve the runtime's legacy Automation clone contract. Because this
	// view itself implements ObjectReferenceOwner, the generic clone path will
	// no longer see the wrapped object's CloneAutomationObjectReference method.
	if cloner, ok := v.instance.(interface {
		CloneAutomationObjectReference() (runtime.Object, error)
	}); ok {
		clone, err := cloner.CloneAutomationObjectReference()
		if err != nil {
			if clone != nil {
				return &externalInterfaceCloneLease{object: clone}, err
			}
			return nil, err
		}
		if clone == nil {
			return nil, fmt.Errorf("retain external interface reference: Host returned a nil Automation clone")
		}
		return &externalInterfaceCloneLease{object: clone}, nil
	}
	return externalInterfaceNoopLease{}, nil
}

// externalInterfaceCloneLease owns the compatibility clone created for a Host
// object that uses the older Automation clone protocol rather than leases.
type externalInterfaceCloneLease struct {
	mu      sync.Mutex
	object  runtime.Object
	closing bool
	closed  bool
}

func (l *externalInterfaceCloneLease) Close() (result error) {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	if l.closing {
		l.mu.Unlock()
		return runtime.ErrObjectReferenceReleaseInProgress
	}
	l.closing = true
	object := l.object
	l.mu.Unlock()

	// Host cleanup is an external callback. Never hold the lease mutex while
	// invoking it: a Host Close callback may re-enter this same lease. Track
	// completion separately from recover so panic(nil) also restores retryability
	// when GODEBUG=panicnil=1.
	completed := false
	defer func() {
		if !completed {
			recovered := recover()
			l.mu.Lock()
			l.closing = false
			l.mu.Unlock()
			panic(recovered)
		}
	}()
	closer, ok := object.(interface{ Close() error })
	if !ok {
		result = fmt.Errorf("release external interface Automation clone: %T does not implement Close", object)
	} else {
		result = closer.Close()
	}

	l.mu.Lock()
	l.closing = false
	if result == nil {
		l.closed = true
	}
	l.mu.Unlock()
	completed = true
	return result
}

func (v *externalInterfaceView) VBATypeName() string {
	if v == nil {
		return ""
	}
	return v.interfaceName
}

func (v *externalInterfaceView) ImplementsVBAType(name string) bool {
	if v == nil || v.instance == nil {
		return false
	}
	if strings.EqualFold(name, v.interfaceName) {
		return true
	}
	provider, ok := v.instance.(runtime.ObjectInterfaceProvider)
	return ok && provider.ImplementsVBAType(name)
}

// VBATypeIdentity forwards concrete host type identity when the host exposes
// it. The interface wrapper must not erase identity metadata used by typed
// object assignments across interface views.
func (v *externalInterfaceView) VBATypeIdentity() string {
	if v == nil || v.instance == nil {
		return ""
	}
	if identity := strings.TrimSpace(v.identityKey); identity != "" {
		return identity
	}
	if provider, ok := v.instance.(ExternalInterfaceTypeIdentityProvider); ok {
		if identity := strings.TrimSpace(provider.VBAInterfaceTypeIdentity(v.interfaceName)); identity != "" {
			return identity
		}
	}
	provider, ok := v.instance.(ExternalTypeIdentityProvider)
	if !ok {
		return ""
	}
	return provider.VBATypeIdentity()
}

// VBAInterfaceTypeIdentity forwards per-interface identity queries through
// the projected view so inherited-member lookup can validate the declaring
// base interface without confusing it with the current derived interface.
func (v *externalInterfaceView) VBAInterfaceTypeIdentity(interfaceName string) string {
	if v == nil || v.instance == nil {
		return ""
	}
	if strings.EqualFold(strings.TrimSpace(interfaceName), v.interfaceName) && strings.TrimSpace(v.identityKey) != "" {
		return v.identityKey
	}
	provider, ok := v.instance.(ExternalInterfaceTypeIdentityProvider)
	if !ok {
		return ""
	}
	return provider.VBAInterfaceTypeIdentity(interfaceName)
}

func (v *externalInterfaceView) VBAObjectIdentity() runtime.Object {
	if v == nil || v.instance == nil {
		return nil
	}
	if provider, ok := v.instance.(runtime.ObjectIdentityProvider); ok {
		return provider.VBAObjectIdentity()
	}
	return v.instance
}

func (v *externalInterfaceView) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if v == nil || v.instance == nil {
		return runtime.Variant{}, ErrObjectDisposed
	}
	invoker, ok := v.instance.(runtime.DispatchMemberInvoker)
	if !ok {
		return runtime.Variant{}, fmt.Errorf("%w: host object %T does not expose DispatchMemberInvoker", ErrUnsupportedMember, v.instance)
	}
	return invoker.InvokeDispatch(request)
}

// QueryExternalInterfaceByIdentity returns a typed interface view selected
// by a canonical TypeIdentity. When the name is ambiguous, the host must
// expose exact identity membership rather than relying on a name-only claim.
func (c *EvaluationContext) QueryExternalInterfaceByIdentity(value runtime.Variant, identityKey string) (runtime.Variant, error) {
	if c == nil || strings.TrimSpace(identityKey) == "" {
		return runtime.Variant{}, ErrInvalidInterfaceImplementation
	}
	definition, exists := c.ExternalTypeDefinitionByIdentity(identityKey)
	if !exists || (definition.Kind != typelib.KindInterface && definition.Kind != typelib.KindDispatch) {
		return runtime.Variant{}, fmt.Errorf("%w: external interface identity %q is not registered", ErrInvalidInterfaceImplementation, identityKey)
	}
	if value.Kind() == runtime.NothingKind {
		return runtime.Nothing(), nil
	}
	if value.Kind() != runtime.ObjectKind {
		return runtime.Variant{}, fmt.Errorf("%w: interface query requires an object reference", ErrUnsupportedArgument)
	}
	object, err := value.Object()
	if err != nil {
		return runtime.Variant{}, err
	}
	object, err = unwrapExternalInterfaceViews(object)
	if err != nil {
		return runtime.Variant{}, err
	}
	provider, ok := object.(runtime.ObjectInterfaceProvider)
	if !ok || !provider.ImplementsVBAType(definition.Name) {
		return runtime.Variant{}, fmt.Errorf("%w: host object %T does not implement %s", ErrInvalidInterfaceImplementation, object, definition.Name)
	}
	duplicateName := false
	for candidateIdentity, candidate := range c.externalTypeDefinitionsByIdentity {
		if candidateIdentity != identityKey &&
			strings.EqualFold(strings.TrimSpace(candidate.Name), strings.TrimSpace(definition.Name)) &&
			(candidate.Kind == typelib.KindInterface || candidate.Kind == typelib.KindDispatch) {
			duplicateName = true
			break
		}
	}
	if identityProvider, ok := object.(ExternalInterfaceIdentityMembershipProvider); ok {
		if !identityProvider.ImplementsVBAInterfaceIdentity(identityKey) {
			return runtime.Variant{}, fmt.Errorf("%w: host object %T does not implement interface identity %q",
				ErrInvalidInterfaceImplementation, object, identityKey)
		}
	} else if identityProvider, ok := object.(ExternalInterfaceTypeIdentityProvider); ok {
		actual := strings.TrimSpace(identityProvider.VBAInterfaceTypeIdentity(definition.Name))
		if actual != "" && actual != identityKey {
			return runtime.Variant{}, fmt.Errorf("%w: host object %T reports interface identity %q for %s, want %q",
				ErrInvalidInterfaceImplementation, object, actual, definition.Name, identityKey)
		}
		if duplicateName && actual == "" {
			return runtime.Variant{}, fmt.Errorf("%w: host object %T does not disambiguate same-named interface %s",
				ErrInvalidInterfaceImplementation, object, definition.Name)
		}
	} else if duplicateName {
		return runtime.Variant{}, fmt.Errorf("%w: host object %T cannot disambiguate same-named interface %s by identity",
			ErrInvalidInterfaceImplementation, object, definition.Name)
	}
	return runtime.ObjectValue(&externalInterfaceView{
		instance: object, interfaceName: definition.Name, identityKey: identityKey,
	}), nil
}

// QueryExternalInterface returns a typed interface reference over an opaque
// host object. The host must explicitly report support for the requested
// interface; no COM-specific QueryInterface call is imposed on the runtime.
func (c *EvaluationContext) QueryExternalInterface(value runtime.Variant, interfaceName string) (runtime.Variant, error) {
	if c == nil || strings.TrimSpace(interfaceName) == "" {
		return runtime.Variant{}, ErrInvalidInterfaceImplementation
	}
	if value.Kind() == runtime.NothingKind {
		return runtime.Nothing(), nil
	}
	if value.Kind() != runtime.ObjectKind {
		return runtime.Variant{}, fmt.Errorf("%w: interface query requires an object reference", ErrUnsupportedArgument)
	}
	object, err := value.Object()
	if err != nil {
		return runtime.Variant{}, err
	}
	interfaceName = strings.TrimSpace(interfaceName)
	if interfaceName == "" {
		return runtime.Variant{}, ErrInvalidInterfaceImplementation
	}
	if view, ok := object.(*externalInterfaceView); ok && view != nil && strings.EqualFold(view.interfaceName, interfaceName) {
		return value.Clone(), nil
	}
	object, err = unwrapExternalInterfaceViews(object)
	if err != nil {
		return runtime.Variant{}, err
	}
	provider, ok := object.(runtime.ObjectInterfaceProvider)
	if !ok || !provider.ImplementsVBAType(interfaceName) {
		return runtime.Variant{}, fmt.Errorf("%w: host object %T does not implement %s", ErrInvalidInterfaceImplementation, object, interfaceName)
	}
	return runtime.ObjectValue(&externalInterfaceView{
		instance:      object,
		interfaceName: interfaceName,
	}), nil
}
