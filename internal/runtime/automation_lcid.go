package runtime

import "fmt"

// AutomationLCIDProvider supplies the locale identifier passed to the
// separate LCID parameter of IDispatch::Invoke. LCID is not an rgvarg entry.
type AutomationLCIDProvider interface {
	AutomationLCID() uint32
}

// ResolveAutomationLCID determines the LCID for a dispatch request. The bool
// result is false when the imported signature has no [lcid] parameter. When
// the signature requires LCID, a provider is mandatory; silently substituting
// zero would make locale-sensitive Automation calls nondeterministic.
func ResolveAutomationLCID(request DispatchRequest, provider AutomationLCIDProvider) (uint32, bool, error) {
	count := 0
	for _, argument := range request.Arguments {
		if argument.IsLCID {
			count++
		}
	}
	if count == 0 {
		return 0, false, nil
	}
	if count != 1 {
		return 0, false, fmt.Errorf("automation dispatch: expected at most one [lcid] parameter, got %d", count)
	}
	if provider == nil {
		return 0, false, fmt.Errorf("automation dispatch: [lcid] parameter requires an AutomationLCIDProvider")
	}
	return provider.AutomationLCID(), true, nil
}
