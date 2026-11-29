package source

// Severity classifies the impact of a diagnostic.
type Severity uint8

const (
	SeverityError Severity = iota + 1
	SeverityWarning
	SeverityInfo
)

// String returns the stable textual name of the severity.
func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	case SeverityInfo:
		return "info"
	default:
		return "unknown"
	}
}

// Diagnostic is a machine-readable front-end or semantic diagnostic.
type Diagnostic struct {
	Code     string
	Severity Severity
	Message  string
	Span     Span
	Related  []RelatedInformation
}

// RelatedInformation points to additional source context for a diagnostic.
type RelatedInformation struct {
	Message string
	Span    Span
}

// IsValid reports whether the diagnostic has the minimum information needed
// for a caller to present it to a user.
func (d Diagnostic) IsValid() bool {
	return d.Code != "" && d.Message != "" &&
		d.Severity >= SeverityError && d.Severity <= SeverityInfo &&
		d.Span.IsValid()
}
