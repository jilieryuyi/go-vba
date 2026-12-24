package semantic

import (
	"strings"
)

// RegisterVBABuiltins installs the language-level names known to the current
// front end. It deliberately does not claim to implement these functions;
// runtime registration and host-provided type libraries remain separate.
func RegisterVBABuiltins(scope *Scope) {
	if scope == nil {
		return
	}
	for _, name := range vbaBuiltinTypes {
		_ = scope.Declare(&Symbol{Name: name, Kind: BuiltinSymbol})
	}
	for _, name := range vbaBuiltinConstants {
		_ = scope.Declare(&Symbol{Name: name, Kind: BuiltinSymbol})
	}
	for _, name := range vbaBuiltinFunctions {
		_ = scope.Declare(&Symbol{Name: name, Kind: BuiltinSymbol})
	}
}

var vbaBuiltinTypes = []string{
	"Boolean", "Byte", "Currency", "Date", "Decimal", "Double", "Integer",
	"Long", "LongLong", "LongPtr", "Object", "Single", "String", "Variant",
	"Collection", "ErrObject",
}

var vbaBuiltinConstants = []string{
	"Empty", "Null", "Nothing", "True", "False", "vbCr", "vbCrLf", "vbLf",
	"vbTab", "vbNullString", "vbBinaryCompare", "vbTextCompare", "vbObjectError",
	"vbDefaultButton4",
}

var vbaBuiltinFunctions = []string{
	"Abs", "Array", "Asc", "AscB", "AscW", "Atn", "CBool", "CByte", "CreateObject",
	"CCur", "CDate", "CDbl", "CDec", "CInt", "CLng", "CLngLng",
	"CLngPtr", "CSng", "CStr", "CVErr", "Choose", "Chr", "ChrB", "ChrW",
	"ChDir", "ChDrive",
	"Cos", "CreateObject", "CurDir", "Date", "DateAdd", "DateDiff", "DatePart",
	"DateSerial", "DateValue", "Day", "Dir", "Environ", "EOF", "Error",
	"Exp", "FileAttr", "FileCopy", "FileDateTime", "FileLen", "Filter", "Fix", "Format",
	"FreeFile", "GetAllSettings", "GetAttr", "GetObject", "Hex",
	"Hour", "IIf", "InStr", "InStrRev", "Int", "IsArray", "IsDate",
	"IsEmpty", "IsError", "IsMissing", "IsNull", "IsNumeric",
	"IsObject", "Join", "Kill", "LBound", "LCase", "Left", "Len", "LenB",
	"Loc", "LOF", "Log", "LTrim", "MacID", "Mid", "Minute", "MkDir", "Month",
	"MonthName", "MsgBox", "Now", "Oct", "Replace", "RGB", "Right", "RmDir",
	"Rnd", "Round", "RTrim", "Randomize", "Second", "Seek", "SetAttr", "Sgn", "Sin", "Space",
	"Split", "Sqr", "Str", "StrComp", "StrReverse", "String", "Switch", "Tan", "Time",
	"Timer", "TimeSerial", "TimeValue", "Trim", "TypeName", "UBound",
	"UCase", "Val", "VarType", "Weekday", "WeekdayName", "Year",
}

// IsVBABuiltin reports whether a name is in the conservative built-in catalog.
func IsVBABuiltin(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, group := range [][]string{vbaBuiltinTypes, vbaBuiltinConstants, vbaBuiltinFunctions} {
		for _, candidate := range group {
			if key == strings.ToLower(candidate) {
				return true
			}
		}
	}
	return false
}
