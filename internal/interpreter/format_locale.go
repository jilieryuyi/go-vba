package interpreter

import (
	"fmt"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// FormatLocaleProvider supplies punctuation for VBA numeric Format output.
// Regional policy belongs to the embedding host, not the language runtime.
type FormatLocaleProvider interface {
	DecimalSeparator() string
	GroupingSeparator() string
}

// FormatDateLocaleProvider is an optional extension for localized date names.
// Existing numeric-only providers remain source-compatible.
type FormatDateLocaleProvider interface {
	MonthName(month time.Month, abbreviated bool) string
	WeekdayName(day time.Weekday, abbreviated bool) string
}

// FormatDatePunctuationProvider optionally localizes date/time separators and
// meridiem designators without expanding the required numeric locale contract.
type FormatDatePunctuationProvider interface {
	DateSeparator() string
	TimeSeparator() string
	AMDesignator() string
	PMDesignator() string
}

// FormatCurrencyLocaleProvider optionally supplies the currency symbol used by
// unquoted currency placeholders in numeric Format patterns.
type FormatCurrencyLocaleProvider interface {
	CurrencySymbol() string
}

// DateStringLocaleProvider optionally formats Date values coerced to String.
// Implementations should use the host's Long Time format for the OLE Automation
// zero date (1899-12-30), and its Short Date format for all other dates.
type DateStringLocaleProvider interface {
	FormatDateString(value time.Time) string
}

type DateParseLocaleProvider interface {
	DateLayouts() []string
	TimeLayouts() []string
	DateTimeLayouts() []string
}

// InvariantFormatLocale preserves deterministic dot-decimal/comma-grouping output.
type InvariantFormatLocale struct{}

func (InvariantFormatLocale) DecimalSeparator() string { return "." }
func (InvariantFormatLocale) GroupingSeparator() string { return "," }

// SetFormatLocaleProvider configures numeric Format punctuation before execution.
func (c *EvaluationContext) SetFormatLocaleProvider(provider FormatLocaleProvider) error {
	if c == nil || provider == nil {
		return fmt.Errorf("Format locale provider must not be nil")
	}
	if c.executeDepth != 0 || c.callDepth != 0 {
		return fmt.Errorf("Format locale provider cannot change during execution")
	}
	decimal, grouping := provider.DecimalSeparator(), provider.GroupingSeparator()
	if strings.TrimSpace(decimal) == "" || strings.TrimSpace(grouping) == "" || decimal == grouping {
		return fmt.Errorf("Format locale requires distinct non-empty decimal and grouping separators")
	}
	c.formatLocale = provider
	return nil
}

func (c *EvaluationContext) builtinFormat(arguments []runtime.Variant) (runtime.Variant, error) {
	locale := c.formatLocale
	if locale == nil {
		locale = InvariantFormatLocale{}
	}
	return builtinFormatWithLocale(arguments, locale)
}

func (InvariantFormatLocale) DateLayouts() []string { return []string{"2006-01-02", "1/2/2006", "01/02/2006", "2006/1/2"} }
func (InvariantFormatLocale) TimeLayouts() []string { return []string{"15:04:05", "15:04", "3:04:05 PM", "3:04 PM"} }
func (InvariantFormatLocale) DateTimeLayouts() []string { return []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "1/2/2006 3:04:05 PM", "1/2/2006 3:04 PM"} }

// FormatDateString implements invariant Date-to-String coercion. A time-only
// OLE Automation date uses the long-time representation without a date prefix.
func (InvariantFormatLocale) FormatDateString(value time.Time) string {
	if value.Year() == 1899 && value.Month() == time.December && value.Day() == 30 {
		return value.Format("15:04:05")
	}
	return value.Format("2006-01-02 15:04:05")
}
