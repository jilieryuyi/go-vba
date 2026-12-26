package interpreter

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// VBAFileMode describes the access semantics requested by an Open statement.
type VBAFileMode uint8

const (
	VBAFileInput VBAFileMode = iota + 1
	VBAFileOutput
	VBAFileAppend
	VBAFileBinary
	VBAFileRandom
)

// VBAFileAccess controls read/write permissions independently of file mode.
type VBAFileAccess uint8

const (
	VBAFileRead VBAFileAccess = iota + 1
	VBAFileWrite
	VBAFileReadWrite
)

// VBAFileLock describes the external-access restrictions requested by Open.
type VBAFileLock uint8

const (
	VBAFileShared VBAFileLock = iota + 1
	VBAFileLockRead
	VBAFileLockWrite
	VBAFileLockReadWrite
)

// FileSystemIOLocking is an optional extension for providers that can enforce
// VBA Open lock modes. Providers define the host-specific locking mechanism.
type FileSystemIOLocking interface {
	OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error)
}

// VBAFileRangeLocking is an optional stream capability for Lock/Unlock.
// Positions are 1-based and inclusive. The pair (0, 0) represents the whole
// file; UnlockAllFileRanges removes every lock associated with this stream.
// Each operation is failure-atomic: when it returns a non-nil error, the
// provider's lock set must be unchanged. This lets the interpreter update its
// lock bookkeeping only after a successful provider operation and safely
// retry a failed operation. Providers must not return an error after partially
// applying a Lock or Unlock; implementations unable to provide this guarantee
// must adapt their underlying API before implementing this interface.
// Implementations must also release all locks when the stream is closed.
type VBAFileRangeLocking interface {
	LockFileRange(start, end int64) error
	UnlockFileRange(start, end int64) error
	UnlockAllFileRanges() error
}

type vbaFileRange struct {
	start int64
	end   int64
}

// VBAFileStream is the host-owned stream contract. Size must report the
// current logical file length. The interpreter never opens OS paths itself.
// Close must be failure-atomic: when it returns an error, the stream remains
// open and its provider-owned resources (including range locks) remain
// available for a retry. A successful Close releases all stream resources and
// locks. This guarantee is required because the interpreter retains the file
// number and lock bookkeeping after a failed Close.
type VBAFileStream interface {
	io.Reader
	io.Writer
	io.Seeker
	io.Closer
	Size() (int64, error)
}

// VBAFileStreamResizer is an optional capability used when VBA Seek extends a writable file.
// The provider owns the contents of newly allocated bytes; only the resulting size is specified.
type VBAFileStreamResizer interface {
	Truncate(size int64) error
}

// extendVBAFileForSeek applies MS-VBAL §5.4.5.3 file-size semantics.
// targetSize is expressed in bytes, including for Random mode after the
// caller converts the target record number to its byte extent.
func extendVBAFileForSeek(file *vbaOpenFile, targetSize int64) error {
	if file == nil || file.access == VBAFileRead {
		return nil
	}
	size, err := vbaStreamSize(file.stream)
	if err != nil {
		return fmt.Errorf("get file size: %w", err)
	}
	if targetSize <= size {
		return nil
	}
	resizer, ok := file.stream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("writable file stream cannot extend from %d to %d bytes", size, targetSize)
	}
	if err := resizer.Truncate(targetSize); err != nil {
		return fmt.Errorf("extend file from %d to %d bytes: %w", size, targetSize, err)
	}
	actualSize, err := vbaStreamSize(file.stream)
	if err != nil {
		return fmt.Errorf("verify extended file size: %w", err)
	}
	if actualSize != targetSize {
		return fmt.Errorf("file provider reported successful resize to %d bytes but size is %d", targetSize, actualSize)
	}
	return nil
}

// FileSystemIO is an optional capability layered on top of FileSystem.
// Existing metadata-only providers remain source-compatible. OpenFile errors
// must preserve their VBA classification through wrapping: return fs.ErrNotExist
// when the requested file itself is absent (VBA 53), and ErrPathNotFound when
// a required parent/path component is absent (VBA 76). Do not translate every
// not-exist condition to ErrPathNotFound; the distinction is operation- and
// path-component-specific. Providers may use runtime.NewHostError when a host
// has a more precise VBA error number or description.
type FileSystemIO interface {
	OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error)
}

// VBAFileSequentialBufferSizing is an optional stream capability for the Len
// clause of sequential Input, Output, and Append files. The provider owns the
// buffering policy; the interpreter only supplies the requested byte count.
// Random mode uses SetRandomRecordLength instead.
type VBAFileSequentialBufferSizing interface {
	SetSequentialBufferSize(size int) error
}

// validateVBAFileOperation enforces the MS-VBAL §5.4.5.1 operation
// matrix. Keeping this policy in one place prevents broad Read/Write checks
// from accidentally allowing an operation in the wrong file mode.
func validateVBAFileOperation(file *vbaOpenFile, operation string) error {
	if file == nil {
		return ErrBadFileNumber
	}
	allowed := false
	switch operation {
	case "Get":
		allowed = (file.mode == VBAFileBinary || file.mode == VBAFileRandom) &&
			(file.access == VBAFileRead || file.access == VBAFileReadWrite)
	case "Put":
		allowed = (file.mode == VBAFileBinary || file.mode == VBAFileRandom) &&
			(file.access == VBAFileWrite || file.access == VBAFileReadWrite)
	case "Input":
		// Input # can read sequential text files and Binary streams.
		allowed = (file.mode == VBAFileBinary && (file.access == VBAFileRead || file.access == VBAFileReadWrite)) ||
			(file.mode == VBAFileInput && file.access == VBAFileRead)
	case "Line Input":
		// Line Input # accepts sequential Input files and readable Binary
		// streams. Binary ReadWrite is valid as well; write capability does
		// not prevent reading a line from the same stream.
		allowed = (file.mode == VBAFileBinary && (file.access == VBAFileRead || file.access == VBAFileReadWrite)) ||
			(file.mode == VBAFileInput && file.access == VBAFileRead)
	case "Print":
		// Print # and Write # are sequential text operations. Keep them
		// unavailable for Binary/Random files even though the raw byte
		// primitive below is also used by Put and other binary writers.
		allowed = (file.mode == VBAFileAppend && (file.access == VBAFileWrite || file.access == VBAFileReadWrite)) ||
			(file.mode == VBAFileOutput && file.access == VBAFileWrite)
	case "Write":
		// Write # is a sequential text operation, like Print #.
		allowed = (file.mode == VBAFileAppend && (file.access == VBAFileWrite || file.access == VBAFileReadWrite)) ||
			(file.mode == VBAFileOutput && file.access == VBAFileWrite)
	case "WriteBytes":
		// The shared raw-byte primitive backs Put as well as sequential
		// Print/Write output. Keep its broader Binary/Random permission
		// separate from the VBA Write # statement's mode matrix.
		allowed = ((file.mode == VBAFileBinary || file.mode == VBAFileRandom) &&
			(file.access == VBAFileWrite || file.access == VBAFileReadWrite)) ||
			(file.mode == VBAFileAppend && (file.access == VBAFileWrite || file.access == VBAFileReadWrite)) ||
			(file.mode == VBAFileOutput && file.access == VBAFileWrite)
	case "Seek", "Width", "Lock", "Unlock":
		switch file.mode {
		case VBAFileAppend:
			allowed = file.access == VBAFileWrite || file.access == VBAFileReadWrite
		case VBAFileBinary, VBAFileRandom:
			allowed = file.access == VBAFileRead || file.access == VBAFileWrite || file.access == VBAFileReadWrite
		case VBAFileInput:
			allowed = file.access == VBAFileRead
		case VBAFileOutput:
			allowed = file.access == VBAFileWrite
		}
	default:
		return fmt.Errorf("unknown VBA file operation %q", operation)
	}
	if !allowed {
		return fmt.Errorf("%w: %s is not permitted for mode %d and access %d", ErrBadFileMode, operation, file.mode, file.access)
	}
	return nil
}

type vbaOpenFile struct {
	path                string
	mode                VBAFileMode
	access              VBAFileAccess
	lock                VBAFileLock
	recordLen           int64
	fileLenAtOpen       int64
	fileLenAtOpenValid  bool
	fileLenAtOpenErr    error
	lineWidth           int
	lineColumn          int
	inputPendingEmpty   bool
	inputPendingReadErr error
	lastGetIncomplete   bool
	lastLoc             int64
	// binaryLocPreserved keeps the last confirmed logical position visible
	// after a failed explicit Seek, including a retry whose provider cursor
	// finally reaches the requested offset. A subsequent successful Get/Put
	// publishes fresh byte progress and clears this guard.
	binaryLocPreserved  bool
	stream              VBAFileStream
	// locked tracks the exact VBA Lock range arguments after Long coercion.
	// lockedProviderRefs coalesces ranges that map to the same host lock.
	locked              map[vbaFileRange]struct{}
	lockedProviderRefs  map[vbaFileRange]int
}

// vbaStreamSize returns the provider's logical length and rejects negative
// sizes, which cannot describe a valid file stream.
func vbaStreamSize(stream VBAFileStream) (int64, error) {
	size, err := stream.Size()
	if err != nil {
		return 0, err
	}
	if size < 0 {
		return 0, fmt.Errorf("invalid file size %d", size)
	}
	return size, nil
}

// FreeFileNumber returns the lowest unused VBA file number. rangeNumber 0
// searches 1..255; rangeNumber 1 searches 256..511.
func (c *EvaluationContext) FreeFileNumber(rangeNumber int) (int, error) {
	if c == nil || (rangeNumber != 0 && rangeNumber != 1) {
		return 0, fmt.Errorf("FreeFile: range must be 0 or 1")
	}
	start, end := 1, 255
	if rangeNumber == 1 {
		start, end = 256, 511
	}
	for number := start; number <= end; number++ {
		if c.openFiles == nil || c.openFiles[number] == nil {
			return number, nil
		}
	}
	return 0, fmt.Errorf("FreeFile: no available file numbers in range %d", rangeNumber)
}

// OpenFileNumber associates a VBA file number with a host-provided stream.
// Output truncation and append positioning are delegated to the provider.
func (c *EvaluationContext) OpenFileNumber(number int, path string, mode VBAFileMode, access VBAFileAccess) error {
	return c.OpenFileNumberWithLock(number, path, mode, access, VBAFileShared, false)
}

// OpenFileNumberWithLock opens a file with an optional host-enforced lock mode.
// A provider that only implements FileSystemIO remains compatible when no
// restrictive lock was requested; restrictive lock clauses are never ignored.
func (c *EvaluationContext) OpenFileNumberWithLock(number int, path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock, lockSpecified bool) error {
	if c == nil || path == "" {
		return fmt.Errorf("Open: invalid path")
	}
	if number < 1 || number > 511 {
		return fmt.Errorf("%w: %d", ErrBadFileNumber, number)
	}
	if c.openFiles == nil {
		c.openFiles = make(map[int]*vbaOpenFile)
	}
	if c.openFiles[number] != nil {
		return fmt.Errorf("%w: %d", ErrFileAlreadyOpen, number)
	}
	// MS-VBAL §5.4.5.1 prohibits Append/Output from associating a path
	// that is already associated with any currently open file number.
	if mode == VBAFileAppend || mode == VBAFileOutput {
		for openNumber, openFile := range c.openFiles {
			if openFile != nil && openFile.path == path {
				return fmt.Errorf("%w: path %q is already associated with file number %d", ErrFileAlreadyOpen, path, openNumber)
			}
		}
	}
	if mode < VBAFileInput || mode > VBAFileRandom {
		return fmt.Errorf("%w: Open mode %d", ErrBadFileMode, mode)
	}
	if access < VBAFileRead || access > VBAFileReadWrite {
		return fmt.Errorf("%w: Open access mode %d", ErrBadFileMode, access)
	}
	switch mode {
	case VBAFileInput:
		if access != VBAFileRead {
			return fmt.Errorf("%w: Input mode requires Read access", ErrBadFileMode)
		}
	case VBAFileOutput:
		if access != VBAFileWrite {
			return fmt.Errorf("%w: Output mode requires Write access", ErrBadFileMode)
		}
	case VBAFileAppend:
		if access != VBAFileWrite && access != VBAFileReadWrite {
			return fmt.Errorf("%w: Append mode requires Write or Read Write access", ErrBadFileMode)
		}
	}
	fs, err := c.requireFileSystem("Open")
	if err != nil {
		return err
	}
	if lock < VBAFileShared || lock > VBAFileLockReadWrite {
		return fmt.Errorf("%w: Open lock mode %d", ErrBadFileMode, lock)
	}
	// FileLen reports the length captured immediately before this file
	// number was opened, even when Output subsequently truncates the stream.
	preOpenInfo, preOpenStatErr := fs.Stat(path)
	fileLenAtOpenValid := preOpenStatErr == nil && !vbaFileInfoIsDir(preOpenInfo)

	var stream VBAFileStream
	if lockingProvider, ok := fs.(FileSystemIOLocking); ok {
		stream, err = lockingProvider.OpenFileWithLock(path, mode, access, lock)
	} else {
		if lockSpecified && lock != VBAFileShared {
			return fmt.Errorf("Open: filesystem provider does not support restrictive lock modes")
		}
		provider, ok := fs.(FileSystemIO)
		if !ok {
			return fmt.Errorf("Open: filesystem provider does not support file streams")
		}
		stream, err = provider.OpenFile(path, mode, access)
	}
	if err != nil {
		return fmt.Errorf("Open %q: %w", path, err)
	}
	if stream == nil {
		return fmt.Errorf("Open %q: provider returned a nil stream", path)
	}
	if mode == VBAFileAppend {
		position, seekErr := stream.Seek(0, io.SeekEnd)
		if seekErr != nil {
			_ = stream.Close()
			return fmt.Errorf("Open %q: seek append position: %w", path, seekErr)
		}
		if position < 0 {
			_ = stream.Close()
			return fmt.Errorf("Open %q: invalid append position %d", path, position)
		}
		size, sizeErr := vbaStreamSize(stream)
		if sizeErr != nil {
			_ = stream.Close()
			return fmt.Errorf("Open %q: get append size: %w", path, sizeErr)
		}
		if position != size {
			_ = stream.Close()
			return fmt.Errorf("Open %q: append seek position %d does not match file size %d", path, position, size)
		}
		current, currentErr := seekVBAStreamCurrent(stream)
		if currentErr != nil {
			_ = stream.Close()
			return fmt.Errorf("Open %q: verify append position: %w", path, currentErr)
		}
		if current != position {
			_ = stream.Close()
			return fmt.Errorf("Open %q: append seek reported position %d but current position is %d", path, position, current)
		}
	}
	recordLen := int64(0)
	if mode == VBAFileRandom {
		recordLen = 128 // VBA's default Random-mode record length.
	}
	c.openFiles[number] = &vbaOpenFile{
		path: path, mode: mode, access: access, lock: lock, recordLen: recordLen,
		fileLenAtOpen: preOpenInfo.Size, fileLenAtOpenValid: fileLenAtOpenValid, fileLenAtOpenErr: preOpenStatErr, stream: stream,
	}
	return nil
}

// SetSequentialBufferSize applies the Open Len clause to a sequential
// file. Providers opt in because buffering is an implementation detail of
// their storage backend; unsupported providers fail explicitly.
func (c *EvaluationContext) SetSequentialBufferSize(number int, size int) error {
	file := c.openFile(number, "Open Len")
	if file == nil {
		return fmt.Errorf("%w: Open Len file number %d is not open", ErrBadFileNumber, number)
	}
	if file.mode != VBAFileInput && file.mode != VBAFileOutput && file.mode != VBAFileAppend {
		return fmt.Errorf("%w: Open Len sequential buffer requires Input, Output, or Append mode", ErrBadFileMode)
	}
	if size < 1 || size > 32767 {
		return fmt.Errorf("Open Len: sequential buffer size must be in the range 1..32767")
	}
	sizer, ok := file.stream.(VBAFileSequentialBufferSizing)
	if !ok {
		return fmt.Errorf("Open Len: stream provider does not support sequential buffer sizing")
	}
	if err := sizer.SetSequentialBufferSize(size); err != nil {
		return fmt.Errorf("Open Len: set sequential buffer size: %w", err)
	}
	return nil
}

// CloseFileNumber closes one open file number. A failed close leaves the
// number registered so callers can retry or inspect the provider failure.
func (c *EvaluationContext) CloseFileNumber(number int) error {
	file := c.openFile(number, "Close")
	if file == nil {
		return fmt.Errorf("%w: Close file number %d is not open", ErrBadFileNumber, number)
	}
	if err := file.stream.Close(); err != nil {
		return fmt.Errorf("Close %d: %w", number, err)
	}
	// A successful provider Close releases every lock associated with this
	// file number. Keep the logical and coalesced-provider bookkeeping intact
	// on failure so the caller can retry, but discard it after Close succeeds.
	clear(file.locked)
	clear(file.lockedProviderRefs)
	delete(c.openFiles, number)
	return nil
}

// CloseAllFiles closes all streams owned by this context and returns the first
// error while still attempting every close.
func (c *EvaluationContext) CloseAllFiles() error {
	if c == nil {
		return nil
	}
	var result error
	// VBA file numbers are bounded to 1..511. Closing in numeric order makes
	// provider side effects and error aggregation deterministic. Failed
	// streams remain registered by CloseFileNumber for a later retry.
	for number := 1; number <= 511; number++ {
		if c.openFiles[number] == nil {
			continue
		}
		if err := c.CloseFileNumber(number); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (c *EvaluationContext) openFile(number int, operation string) *vbaOpenFile {
	if c == nil || number < 1 || number > 511 || c.openFiles[number] == nil {
		return nil
	}
	return c.openFiles[number]
}


// normalizeVBALockRange applies the MS-VBAL optional-bound defaults:
// no range means whole-file (0,0), an omitted start means 1, and an omitted
// end means the same position as start (a single byte or record).
func normalizeVBALockRange(start, end *int64) (vbaFileRange, error) {
	if start == nil && end == nil {
		return vbaFileRange{}, nil
	}
	first, last := int64(1), int64(0)
	if start != nil {
		first = *start
	}
	if end != nil {
		last = *end
	} else {
		last = first
	}
	if first < 1 || last < first {
		return vbaFileRange{}, fmt.Errorf("range must satisfy 1 <= start <= end")
	}
	return vbaFileRange{start: first, end: last}, nil
}

// providerRangeForVBALock maps a VBA range to the provider's effective lock.
// Sequential modes lock the whole file, but the original range remains part of
// the VBA Lock/Unlock pairing identity.
func providerRangeForVBALock(file *vbaOpenFile, requested vbaFileRange) vbaFileRange {
	if file.mode == VBAFileInput || file.mode == VBAFileOutput || file.mode == VBAFileAppend {
		return vbaFileRange{}
	}
	return requested
}

// LockFileNumber restricts external access to the whole file or an inclusive
// 1-based record (Random) / byte (Binary) range. Sequential modes apply a
// whole-file provider lock while retaining the requested range for pairing.
func (c *EvaluationContext) LockFileNumber(number int, start, end *int64) error {
	file := c.openFile(number, "Lock")
	if file == nil {
		return fmt.Errorf("%w: Lock file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Lock"); err != nil {
		return fmt.Errorf("Lock file number %d: %w", number, err)
	}
	locking, ok := file.stream.(VBAFileRangeLocking)
	if !ok {
		return fmt.Errorf("Lock: stream provider does not support range locking")
	}
	requested, err := normalizeVBALockRange(start, end)
	if err != nil {
		return fmt.Errorf("Lock: %w", err)
	}
	if file.locked == nil {
		file.locked = make(map[vbaFileRange]struct{})
	}
	if _, exists := file.locked[requested]; exists {
		return fmt.Errorf("Lock: range %d..%d is already locked", requested.start, requested.end)
	}
	providerRange := providerRangeForVBALock(file, requested)
	if file.lockedProviderRefs == nil {
		file.lockedProviderRefs = make(map[vbaFileRange]int)
	}
	if file.lockedProviderRefs[providerRange] == 0 {
		if err := locking.LockFileRange(providerRange.start, providerRange.end); err != nil {
			return fmt.Errorf("Lock %d (%d..%d): %w", number, providerRange.start, providerRange.end, err)
		}
	}
	file.lockedProviderRefs[providerRange]++
	file.locked[requested] = struct{}{}
	return nil
}

// UnlockFileNumber removes all locks when no range is supplied, or removes
// only the exact requested range established by a prior Lock on this number.
// A sequential-mode range still pairs by its original arguments even though
// the provider sees only one whole-file lock.
func (c *EvaluationContext) UnlockFileNumber(number int, start, end *int64) error {
	file := c.openFile(number, "Unlock")
	if file == nil {
		return fmt.Errorf("%w: Unlock file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Unlock"); err != nil {
		return fmt.Errorf("Unlock file number %d: %w", number, err)
	}
	locking, ok := file.stream.(VBAFileRangeLocking)
	if !ok {
		return fmt.Errorf("Unlock: stream provider does not support range locking")
	}
	if start == nil && end == nil {
		if err := locking.UnlockAllFileRanges(); err != nil {
			return fmt.Errorf("Unlock %d (all): %w", number, err)
		}
		file.locked = nil
		file.lockedProviderRefs = nil
		return nil
	}
	requested, err := normalizeVBALockRange(start, end)
	if err != nil {
		return fmt.Errorf("Unlock: %w", err)
	}
	if _, exists := file.locked[requested]; !exists {
		return fmt.Errorf("Unlock: range %d..%d does not match a prior Lock", requested.start, requested.end)
	}
	providerRange := providerRangeForVBALock(file, requested)
	refs := file.lockedProviderRefs[providerRange]
	if refs <= 1 {
		if err := locking.UnlockFileRange(providerRange.start, providerRange.end); err != nil {
			return fmt.Errorf("Unlock %d (%d..%d): %w", number, providerRange.start, providerRange.end, err)
		}
		delete(file.lockedProviderRefs, providerRange)
	} else {
		file.lockedProviderRefs[providerRange] = refs - 1
	}
	delete(file.locked, requested)
	return nil
}

// WriteFileNumber writes raw bytes, the primitive used by Print # and Put.
func (c *EvaluationContext) WriteFileNumber(number int, data []byte) (int, error) {
	file := c.openFile(number, "Write")
	if file == nil {
		return 0, fmt.Errorf("%w: Write file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "WriteBytes"); err != nil {
		return 0, fmt.Errorf("Write file number %d: %w", number, err)
	}
	n, err := file.stream.Write(data)
	if n < 0 || n > len(data) {
		return 0, fmt.Errorf("Write %d: invalid byte count %d for %d-byte buffer", number, n, len(data))
	}
	if err != nil {
		return n, fmt.Errorf("Write %d: wrote %d of %d bytes: %w", number, n, len(data), err)
	}
	if n != len(data) {
		return n, fmt.Errorf("Write %d: wrote %d of %d bytes: %w", number, n, len(data), io.ErrShortWrite)
	}
	return n, nil
}

// SetFileWidthNumber applies the Width # line-width setting to an open file.
// Binary and Random files accept the statement but ignore its setting.
func (c *EvaluationContext) SetFileWidthNumber(number, width int) error {
	file := c.openFile(number, "Width")
	if file == nil {
		return fmt.Errorf("%w: Width file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Width"); err != nil {
		return fmt.Errorf("Width file number %d: %w", number, err)
	}
	if width < 0 || width > 255 {
		return runtime.ErrInvalidProcedureCall
	}
	if file.mode != VBAFileBinary && file.mode != VBAFileRandom {
		file.lineWidth = width
		if width == 0 {
			file.lineColumn = 0
		}
	}
	return nil
}

// WriteLineFileNumber writes host-code-page text to a sequential Output or
// Append file and optionally appends the VBA text record terminator (CRLF).
// A nonzero Width # setting wraps output before the next character once the
// configured line length has been reached.
func (c *EvaluationContext) WriteLineFileNumber(number int, text string, terminate bool) error {
	file := c.openFile(number, "Print")
	if file == nil {
		return fmt.Errorf("%w: Print file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Print"); err != nil {
		return fmt.Errorf("Print file number %d: %w", number, err)
	}
	var output strings.Builder
	column := file.lineColumn
	wrappedAtEnd := false
	for _, character := range text {
		wrappedAtEnd = false
		if character == '\n' || character == '\r' {
			output.WriteRune(character)
			column = 0
			continue
		}
		output.WriteRune(character)
		column++
		if file.lineWidth > 0 && file.mode != VBAFileBinary && file.mode != VBAFileRandom && column >= file.lineWidth {
			output.WriteString("\r\n")
			column = 0
			wrappedAtEnd = true
		}
	}
	// Reaching Width # exactly already terminates the physical line. Avoid
	// writing a second CRLF for the Print statement's implicit terminator.
	if terminate && !wrappedAtEnd {
		output.WriteString("\r\n")
		column = 0
	}
	if output.Len() == 0 {
		return nil
	}
	data, err := c.currentFileTextCodec().Encode(output.String())
	if err != nil {
		return fmt.Errorf("Print %d: encode text: %w", number, err)
	}
	if _, err := c.WriteFileNumber(number, data); err != nil {
		return err
	}
	file.lineColumn = column
	return nil
}

// AdvancePrintZoneFileNumber moves sequential Print # output to the next
// fourteen-character print zone. A comma always advances, even when already
// positioned at the beginning of a zone.
func (c *EvaluationContext) AdvancePrintZoneFileNumber(number int) error {
	file := c.openFile(number, "Print")
	if file == nil {
		return fmt.Errorf("%w: Print file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Print"); err != nil {
		return fmt.Errorf("Print file number %d: %w", number, err)
	}
	spaces := 14 - (file.lineColumn % 14)
	return c.WriteLineFileNumber(number, strings.Repeat(" ", spaces), false)
}

// WritePrintSpacesFileNumber emits spacing requested by Spc(n). Width #
// wrapping is deliberately delegated to WriteLineFileNumber so spaces obey
// the same sequential-output line boundary as ordinary Print # characters.
func (c *EvaluationContext) WritePrintSpacesFileNumber(number int, count int64) error {
	file := c.openFile(number, "Print")
	if file == nil {
		return fmt.Errorf("%w: Print file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Print"); err != nil {
		return fmt.Errorf("Print file number %d: %w", number, err)
	}
	if count < 0 {
		return runtime.ErrInvalidProcedureCall
	}
	// Spc emits the requested number of spaces. Width # wrapping is
	// applied by WriteLineFileNumber at each physical line boundary; reducing
	// the count modulo Width would silently discard complete lines.
	spaces := count
	// strings.Repeat / strings.Builder must be given a size comfortably
	// below MaxInt: the runtime may reject near-MaxInt allocations even
	// though the count itself is representable as an int.
	maxRepeatCount := int64(int(^uint(0)>>1) / 2)
	if spaces > maxRepeatCount {
		return runtime.ErrOverflow
	}
	// Let WriteLineFileNumber perform Width wrapping. Pre-wrapping here
	// would discard the spaces that should fill the remainder of this line.
	return c.WriteLineFileNumber(number, strings.Repeat(" ", int(spaces)), false)
}

// PositionPrintFileNumber implements Tab(n). Columns are one-based; a target
// behind the current insertion point starts a new output line. Width #
// constrains the target column using VBA's modulo rule.
func (c *EvaluationContext) PositionPrintFileNumber(number int, column int64) error {
	file := c.openFile(number, "Print")
	if file == nil {
		return fmt.Errorf("%w: Print file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Print"); err != nil {
		return fmt.Errorf("Print file number %d: %w", number, err)
	}
	if column < 1 {
		column = 1
	}
	if file.lineWidth > 0 {
		width := int64(file.lineWidth)
		column %= width
		if column == 0 {
			column = width
		}
	}
	targetColumn := column - 1
	spaces := targetColumn - int64(file.lineColumn)
	wrap := spaces <= 0
	if wrap {
		spaces = targetColumn
	}
	maxRepeatCount := int64(int(^uint(0)>>1) / 2)
	if spaces > maxRepeatCount {
		return runtime.ErrOverflow
	}
	if wrap {
		if err := c.WriteLineFileNumber(number, "", true); err != nil {
			return err
		}
	}
	if spaces > 0 {
		return c.WritePrintSpacesFileNumber(number, spaces)
	}
	return nil
}

// ReadFileNumber reads raw bytes, the primitive used by Input # and Get.
func (c *EvaluationContext) ReadFileNumber(number int, data []byte) (int, error) {
	file := c.openFile(number, "Read")
	if file == nil {
		return 0, fmt.Errorf("%w: Read file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Input"); err != nil {
		return 0, fmt.Errorf("Input file number %d: %w", number, err)
	}
	n, err := file.stream.Read(data)
	if n < 0 || n > len(data) {
		return 0, fmt.Errorf("Read %d: invalid byte count %d for %d-byte buffer", number, n, len(data))
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return n, fmt.Errorf("Read %d: %w", number, err)
	}
	return n, err
}

// ReadLineFileNumber reads one CR, LF, or CRLF terminated text record.
func (c *EvaluationContext) ReadLineFileNumber(number int) (string, error) {
	file := c.openFile(number, "Line Input")
	if file == nil {
		return "", fmt.Errorf("%w: Line Input file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Line Input"); err != nil {
		return "", fmt.Errorf("Line Input file number %d: %w", number, err)
	}
	line := make([]byte, 0, 128)
	var one [1]byte
	emptyReads := 0
	codec := c.currentFileTextCodec()
	decodeLine := func() (string, error) {
		decoded, err := codec.Decode(line)
		if err != nil {
			return "", fmt.Errorf("Line Input %d: decode text: %w", number, err)
		}
		return decoded, nil
	}
	for {
		n, err := file.stream.Read(one[:])
		if n < 0 || n > len(one) {
			return "", fmt.Errorf("Line Input %d: invalid byte count %d for %d-byte buffer", number, n, len(one))
		}
		if n == 1 {
			if err != nil && !errors.Is(err, io.EOF) {
				if one[0] != '\n' && one[0] != '\r' {
					line = append(line, one[0])
				}
				decoded, decodeErr := decodeLine()
				if decodeErr != nil {
					return "", decodeErr
				}
				return decoded, fmt.Errorf("Line Input %d: %w", number, err)
			}
			switch one[0] {
			case '\n':
				return decodeLine()
			case '\r':
				if errors.Is(err, io.EOF) {
					return decodeLine()
				}
				position, seekErr := seekVBAStreamCurrent(file.stream)
				if seekErr != nil {
					return "", fmt.Errorf("Line Input %d: locate after carriage return: %w", number, seekErr)
				}
				var next [1]byte
				read, readErr := 0, error(nil)
				for emptyReads := 0; ; emptyReads++ {
					read, readErr = file.stream.Read(next[:])
					if read < 0 || read > len(next) {
						return "", fmt.Errorf("Line Input %d: inspect line terminator: invalid byte count %d for %d-byte buffer", number, read, len(next))
					}
					if read != 0 || readErr != nil {
						break
					}
					if emptyReads >= 99 {
						return "", fmt.Errorf("Line Input %d: inspect line terminator: %w", number, io.ErrNoProgress)
					}
				}
				if read == 1 && next[0] != '\n' {
					if rewindErr := seekVBAStreamStart(file.stream, position); rewindErr != nil {
						return "", fmt.Errorf("Line Input %d: restore position after carriage return: %w", number, rewindErr)
					}
				}
				if readErr != nil && !errors.Is(readErr, io.EOF) {
					return "", fmt.Errorf("Line Input %d: inspect line terminator: %w", number, readErr)
				}
				return decodeLine()
			default:
				line = append(line, one[0])
			}
		}
		if errors.Is(err, io.EOF) {
			if len(line) == 0 {
				return "", io.EOF
			}
			return decodeLine()
		}
		if n == 0 && err == nil {
			emptyReads++
			if emptyReads < 100 {
				continue
			}
			return "", fmt.Errorf("Line Input %d: %w", number, io.ErrNoProgress)
		}
		emptyReads = 0
		if err != nil {
			return "", fmt.Errorf("Line Input %d: %w", number, err)
		}
	}
}

// EOF applies mode-specific VBA end-of-file semantics: sequential modes compare
// the current position with the file length, Output is always EOF, and Random/
// Binary modes reflect whether the most recent Get could read a complete record.
func (c *EvaluationContext) EOF(number int) (bool, error) {
	file := c.openFile(number, "EOF")
	if file == nil {
		return false, fmt.Errorf("%w: EOF file number %d is not open", ErrBadFileNumber, number)
	}
	// MS-VBAL specifies EOF as True for files opened For Output,
	// independent of the stream's current position.
	if file.mode == VBAFileOutput {
		return true, nil
	}
	// Validate the provider cursor for every stream-backed mode, even when
	// Random/Binary EOF is determined by the most recent Get rather than by
	// comparing the cursor with the physical file length.
	position, err := seekVBAStreamCurrent(file.stream)
	if err != nil {
		// Random/Binary EOF is logical Get state, not a query of the
		// provider cursor. Preserve that state if the provider cannot
		// report its cursor, while still rejecting an invalid negative
		// position. Binary Loc must retain the same last confirmed logical
		// position across provider recovery, even if EOF is the first query
		// that observes the transient failure.
		if (file.mode == VBAFileRandom || file.mode == VBAFileBinary) && !errors.Is(err, errInvalidVBAStreamPosition) {
			if file.mode == VBAFileBinary {
				file.binaryLocPreserved = true
			}
			return file.lastGetIncomplete, nil
		}
		return false, fmt.Errorf("EOF %d: get position: %w", number, err)
	}
	// Random and Binary EOF is driven by the most recent Get attempt:
	// positioning beyond the current length alone does not establish EOF.
	if file.mode == VBAFileRandom || file.mode == VBAFileBinary {
		return file.lastGetIncomplete, nil
	}
	size, err := vbaStreamSize(file.stream)
	if err != nil {
		return false, fmt.Errorf("EOF %d: get size: %w", number, err)
	}
	return position >= size, nil
}

// LOF returns the stream length in the VBA Long range.
func (c *EvaluationContext) LOF(number int) (int32, error) {
	file := c.openFile(number, "LOF")
	if file == nil {
		return 0, fmt.Errorf("%w: LOF file number %d is not open", ErrBadFileNumber, number)
	}
	size, err := vbaStreamSize(file.stream)
	if err != nil {
		return 0, fmt.Errorf("LOF %d: get size: %w", number, err)
	}
	if size > math.MaxInt32 {
		return 0, fmt.Errorf("LOF: file length exceeds VBA Long range")
	}
	return int32(size), nil
}

// Loc returns the current zero-based byte offset in Binary mode and the last
// successfully completed Random record (zero before the first Get/Put).
// Sequential modes report the current byte position in 128-byte units; their
// Loc value is informational and is not required for program logic.
func (c *EvaluationContext) Loc(number int) (int64, error) {
	file := c.openFile(number, "Loc")
	if file == nil {
		return 0, fmt.Errorf("%w: Loc file number %d is not open", ErrBadFileNumber, number)
	}
	if file.mode == VBAFileRandom {
		// Random Loc is the last successfully completed Get/Put record;
		// explicit Seek and incomplete reads do not publish a new record.
		return file.lastLoc, nil
	}
	if file.mode == VBAFileBinary {
		// Seek changes the provider cursor, not the last completed Binary
		// transfer. Keep the last confirmed byte position visible until a
		// successful Get/Put publishes progress.
		if file.binaryLocPreserved {
			return file.lastLoc, nil
		}
		position, err := seekVBAStreamCurrent(file.stream)
		if err != nil {
			// Once a provider cannot report its cursor, retain the last
			// confirmed logical position across subsequent recovery queries.
			file.binaryLocPreserved = true
			if errors.Is(err, errInvalidVBAStreamPosition) {
				return 0, fmt.Errorf("Loc %d: get position: %w", number, err)
			}
			return file.lastLoc, nil
		}
		file.lastLoc = position
		return position, nil
	}
	position, err := seekVBAStreamCurrent(file.stream)
	if err != nil {
		return 0, fmt.Errorf("Loc %d: get position: %w", number, err)
	}
	return position / 128, nil
}

// SeekFileNumber gets the current 1-based logical position when position is
// nil, or moves to a requested 1-based position. Random mode interprets the
// position as a record number; other modes interpret it as a byte position.
func (c *EvaluationContext) SeekFileNumber(number int, position *int64) (int64, error) {
	file := c.openFile(number, "Seek")
	if file == nil {
		return 0, fmt.Errorf("%w: Seek file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Seek"); err != nil {
		return 0, fmt.Errorf("Seek file number %d: %w", number, err)
	}
	if file.mode == VBAFileRandom {
		if file.recordLen < 1 {
			return 0, fmt.Errorf("Seek: Random mode requires a configured record length")
		}
		if position != nil {
			return c.SeekFileRecord(number, *position)
		}
		current, err := seekVBAStreamCurrent(file.stream)
		if err != nil {
			return 0, fmt.Errorf("Seek %d: get position: %w", number, err)
		}
		record := current / file.recordLen
		if record == int64(^uint64(0)>>1) {
			return 0, runtime.ErrOverflow
		}
		return record + 1, nil
	}
	if position != nil {
		if *position < 1 {
			if file.mode == VBAFileBinary {
				// The caller attempted an explicit reposition, but its
				// coerced position is invalid. Preserve the previously
				// published Loc rather than exposing an unrelated provider
				// cursor on the next Loc query.
				file.binaryLocPreserved = true
			}
			return 0, fmt.Errorf("Seek: position must be greater than zero")
		}
		if err := extendVBAFileForSeek(file, *position); err != nil {
			if file.mode == VBAFileBinary {
				file.binaryLocPreserved = true
			}
			return 0, fmt.Errorf("Seek %d: %w", number, err)
		}
		if err := seekVBAStreamStart(file.stream, *position-1); err != nil {
			if file.mode == VBAFileBinary {
				file.binaryLocPreserved = true
			}
			return 0, fmt.Errorf("Seek %d: set position: %w", number, err)
		}

		// A successful explicit reposition starts a new Input # read
		// sequence; deferred state belongs to the previous stream position.
		file.inputPendingEmpty = false
		file.inputPendingReadErr = nil
	}
	current, err := seekVBAStreamCurrent(file.stream)
	if err != nil {
		if position != nil && file.mode == VBAFileBinary {
			file.binaryLocPreserved = true
		}
		return 0, fmt.Errorf("Seek %d: get position: %w", number, err)
	}
	if current == int64(^uint64(0)>>1) {
		if position != nil && file.mode == VBAFileBinary {
			file.binaryLocPreserved = true
		}
		return 0, runtime.ErrOverflow
	}
	if position != nil && file.mode == VBAFileBinary {
		// A normal explicit Seek publishes its new zero-based byte position.
		// If an earlier failed Seek already preserved Loc, however, a retry
		// only repairs the provider cursor and must not publish that cursor as
		// a completed Get/Put boundary.
		if !file.binaryLocPreserved {
			file.lastLoc = current
		}
		file.binaryLocPreserved = true
	}
	return current + 1, nil
}
