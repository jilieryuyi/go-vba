package project

import (
	"bufio"
	"fmt"
	"io"
	"path"
	"strings"
)

// VBPFileKind identifies a source/design file declaration in a VB project file.
type VBPFileKind string

const (
	VBPStandardModule VBPFileKind = "Module"
	VBPClassModule    VBPFileKind = "Class"
	VBPForm           VBPFileKind = "Form"
	VBPUserControl    VBPFileKind = "UserControl"
	VBPPropertyPage   VBPFileKind = "PropertyPage"
	VBPDesigner       VBPFileKind = "Designer"
	VBPDocument       VBPFileKind = "Document"
)

// VBPFile is one ordered file declaration from a .vbp manifest.
type VBPFile struct {
	Kind VBPFileKind
	Name string
	Path string
	Raw  string
}

// VBPEntry retains a key/value pair exactly enough to preserve ordering and
// unknown project settings for future compatibility work.
type VBPEntry struct {
	Key   string
	Value string
	Line  int
}

// VBPReference is a parsed view of one reference declaration. Raw is always
// retained; Parsed is false when the declaration does not match the known form.
type VBPReference struct {
	Raw         string
	Prefix      string
	GUID        string
	Version     string
	LCID        string
	Path        string
	Description string
	Parsed      bool
}

// VBPManifest is a loss-minimizing representation of a Visual Basic project
// file. Unknown settings and reference strings are retained, not discarded.
type VBPManifest struct {
	Entries           []VBPEntry
	Files             []VBPFile
	References        []string
	ParsedReferences  []VBPReference
	Properties        map[string][]string
}

// Values returns all values for a property, preserving source order.
func (m *VBPManifest) Values(key string) []string {
	if m == nil {
		return nil
	}
	return append([]string(nil), m.Properties[strings.ToLower(strings.TrimSpace(key))]...)
}

// First returns the first declared value for a property.
func (m *VBPManifest) First(key string) string {
	values := m.Values(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// ParseVBP parses a .vbp text stream. It does not access the filesystem,
// resolve references, or decode legacy code pages.
func ParseVBP(reader io.Reader) (*VBPManifest, error) {
	if reader == nil {
		return nil, fmt.Errorf("project vbp: reader is nil")
	}
	manifest := &VBPManifest{Properties: make(map[string][]string)}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if line == "" {
			continue
		}
		separator := strings.IndexByte(line, '=')
		if separator <= 0 {
			return nil, fmt.Errorf("project vbp: line %d: expected key=value", lineNumber)
		}
		key := strings.TrimSpace(line[:separator])
		value := strings.TrimSpace(line[separator+1:])
		if key == "" {
			return nil, fmt.Errorf("project vbp: line %d: empty property name", lineNumber)
		}
		entry := VBPEntry{Key: key, Value: value, Line: lineNumber}
		manifest.Entries = append(manifest.Entries, entry)
		normalizedKey := strings.ToLower(key)
		manifest.Properties[normalizedKey] = append(manifest.Properties[normalizedKey], value)

		switch normalizedKey {
		case "module", "class", "form", "usercontrol", "propertypage", "designer", "document":
			file, err := parseVBPFileEntry(vbpFileKind(normalizedKey), value)
			if err != nil {
				return nil, fmt.Errorf("project vbp: line %d: %w", lineNumber, err)
			}
			manifest.Files = append(manifest.Files, file)
		case "reference":
			manifest.References = append(manifest.References, value)
			manifest.ParsedReferences = append(manifest.ParsedReferences, parseVBPReference(value))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("project vbp: read manifest: %w", err)
	}
	return manifest, nil
}

func vbpFileKind(key string) VBPFileKind {
	switch key {
	case "module":
		return VBPStandardModule
	case "class":
		return VBPClassModule
	case "form":
		return VBPForm
	case "usercontrol":
		return VBPUserControl
	case "propertypage":
		return VBPPropertyPage
	case "designer":
		return VBPDesigner
	case "document":
		return VBPDocument
	default:
		return VBPFileKind(key)
	}
}

func parseVBPFileEntry(kind VBPFileKind, value string) (VBPFile, error) {
	parts := strings.SplitN(value, ";", 2)
	if len(parts) != 2 {
		return VBPFile{}, fmt.Errorf("%s declaration must contain name;path", kind)
	}
	name := strings.TrimSpace(parts[0])
	filePath := strings.TrimSpace(parts[1])
	if name == "" || filePath == "" {
		return VBPFile{}, fmt.Errorf("%s declaration has an empty name or path", kind)
	}
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	cleaned := path.Clean(filePath)
	windowsDrivePath := len(cleaned) >= 2 &&
		((cleaned[0] >= 'A' && cleaned[0] <= 'Z') || (cleaned[0] >= 'a' && cleaned[0] <= 'z')) &&
		cleaned[1] == ':'
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") ||
		strings.HasPrefix(cleaned, "/") || windowsDrivePath {
		return VBPFile{}, fmt.Errorf("%s declaration has unsafe relative path %q", kind, filePath)
	}
	return VBPFile{Kind: kind, Name: name, Path: cleaned, Raw: value}, nil
}

func parseVBPReference(value string) VBPReference {
	reference := VBPReference{Raw: value}
	parts := strings.SplitN(value, "#", 5)
	if len(parts) != 5 {
		return reference
	}
	first := parts[0]
	open := strings.IndexByte(first, '{')
	close := strings.IndexByte(first, '}')
	if open < 0 || close <= open+1 {
		return reference
	}
	guid := first[open : close+1]
	if len(guid) != 38 || guid[0] != '{' || guid[len(guid)-1] != '}' {
		return reference
	}
	guidBody := guid[1 : len(guid)-1]
	if len(guidBody) != 36 || guidBody[8] != '-' || guidBody[13] != '-' ||
		guidBody[18] != '-' || guidBody[23] != '-' {
		return reference
	}
	hexDigits := strings.ReplaceAll(guidBody, "-", "")
	if len(hexDigits) != 32 {
		return reference
	}
	for _, digit := range hexDigits {
		if !((digit >= '0' && digit <= '9') || (digit >= 'a' && digit <= 'f') || (digit >= 'A' && digit <= 'F')) {
			return reference
		}
	}
	reference.Prefix = first[:open]
	reference.GUID = strings.ToUpper(guid)
	reference.Version = strings.TrimSpace(parts[1])
	reference.LCID = strings.TrimSpace(parts[2])
	reference.Path = strings.TrimSpace(parts[3])
	reference.Description = strings.TrimSpace(parts[4])
	reference.Parsed = true
	return reference
}
