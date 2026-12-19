package interpreter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type memoryVBAStream struct {
	data   []byte
	pos    int64
	closed bool
	locks  map[vbaFileRange]struct{}
}

func (s *memoryVBAStream) Read(p []byte) (int, error) {
	if s.closed {
		return 0, errors.New("stream closed")
	}
	if s.pos >= int64(len(s.data)) {
		return 0, io.EOF
	}
	n := copy(p, s.data[s.pos:])
	s.pos += int64(n)
	return n, nil
}

func (s *memoryVBAStream) Write(p []byte) (int, error) {
	if s.closed {
		return 0, errors.New("stream closed")
	}
	end := s.pos + int64(len(p))
	if end > int64(len(s.data)) {
		s.data = append(s.data, make([]byte, end-int64(len(s.data)))...)
	}
	copy(s.data[s.pos:end], p)
	s.pos = end
	return len(p), nil
}

func (s *memoryVBAStream) Seek(offset int64, whence int) (int64, error) {
	if s.closed {
		return 0, errors.New("stream closed")
	}
	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = s.pos + offset
	case io.SeekEnd:
		next = int64(len(s.data)) + offset
	default:
		return 0, fmt.Errorf("invalid whence")
	}
	if next < 0 {
		return 0, fmt.Errorf("negative seek")
	}
	s.pos = next
	return next, nil
}

func (s *memoryVBAStream) Close() error {
	s.closed = true
	s.locks = nil // Closing a VBA file number releases every associated lock.
	return nil
}

func (s *memoryVBAStream) Size() (int64, error) {
	return int64(len(s.data)), nil
}

func (s *memoryVBAStream) Truncate(size int64) error {
	if size < 0 || size > int64(int(^uint(0)>>1)) {
		return fmt.Errorf("invalid truncate size %d", size)
	}
	if size <= int64(len(s.data)) {
		s.data = s.data[:size]
	} else {
		s.data = append(s.data, make([]byte, int(size)-len(s.data))...)
	}
	return nil
}

func (s *memoryVBAStream) LockFileRange(start, end int64) error {
	if s.closed {
		return errors.New("stream closed")
	}
	if s.locks == nil {
		s.locks = make(map[vbaFileRange]struct{})
	}
	key := vbaFileRange{start: start, end: end}
	if _, exists := s.locks[key]; exists {
		return fmt.Errorf("range already locked")
	}
	s.locks[key] = struct{}{}
	return nil
}

func (s *memoryVBAStream) UnlockFileRange(start, end int64) error {
	key := vbaFileRange{start: start, end: end}
	if _, exists := s.locks[key]; !exists {
		return fmt.Errorf("range not locked")
	}
	delete(s.locks, key)
	return nil
}

func (s *memoryVBAStream) UnlockAllFileRanges() error {
	s.locks = nil
	return nil
}

type memoryIOFileSystem struct {
	*testFileSystem
	files     map[string]*memoryVBAStream
	lockModes map[string]VBAFileLock
}

func (fs *memoryIOFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream := fs.files[path]
	if stream != nil && stream.closed {
		stream = &memoryVBAStream{data: append([]byte(nil), stream.data...)}
		fs.files[path] = stream
	}
	if stream == nil {
		if mode == VBAFileInput {
			return nil, fmt.Errorf("not found")
		}
		stream = &memoryVBAStream{}
		fs.files[path] = stream
	}
	switch mode {
	case VBAFileOutput:
		stream.data, stream.pos = nil, 0
	case VBAFileAppend:
		stream.pos = int64(len(stream.data))
	case VBAFileInput:
		stream.pos = 0
	}
	return stream, nil
}

func (fs *memoryIOFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fs.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fs.lockModes == nil {
		fs.lockModes = make(map[string]VBAFileLock)
	}
	fs.lockModes[path] = lock
	return stream, nil
}

func newFileIOContext() (*EvaluationContext, *memoryIOFileSystem) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	fs := &memoryIOFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
		files: map[string]*memoryVBAStream{
			"input.txt": {data: []byte("first\r\nsecond\nlast")},
		},
	}
	ctx.SetFileSystem(fs)
	return ctx, fs
}

func TestOpenLockModeIsPassedToProvider(t *testing.T) {
	tests := []struct {
		source string
		want   VBAFileLock
	}{
		{`Open "shared.txt" For Output Shared As #1`, VBAFileShared},
		{`Open "read.txt" For Binary Access Read Lock Read As #2`, VBAFileLockRead},
		{`Open "write.txt" For Binary Access Write Lock Write As #3`, VBAFileLockWrite},
		{`Open "both.txt" For Random Lock Read Write As #4`, VBAFileLockReadWrite},
	}
	ctx, fs := newFileIOContext()
	for _, test := range tests {
		executeFileSource(t, ctx, test.source)
	}
	for _, test := range []struct {
		path string
		want VBAFileLock
	}{
		{"shared.txt", VBAFileShared},
		{"read.txt", VBAFileLockRead},
		{"write.txt", VBAFileLockWrite},
		{"both.txt", VBAFileLockReadWrite},
	} {
		if got := fs.lockModes[test.path]; got != test.want {
			t.Errorf("%s lock = %d, want %d", test.path, got, test.want)
		}
	}
	if got := ctx.openFiles[1].lock; got != VBAFileShared {
		t.Fatalf("file handle lock = %d, want Shared", got)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

type legacyMemoryIOFileSystem struct {
	*testFileSystem
	stream *memoryVBAStream
}

func (fs *legacyMemoryIOFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	if fs.stream == nil || fs.stream.closed {
		fs.stream = &memoryVBAStream{}
	}
	if mode == VBAFileOutput {
		fs.stream.data, fs.stream.pos = nil, 0
	}
	return fs.stream, nil
}

func TestOpenLockRequiresOptionalProviderCapabilityOnlyWhenExplicit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	provider := &legacyMemoryIOFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
	}
	ctx.SetFileSystem(provider)
	if err := ctx.OpenFileNumber(1, "legacy.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatalf("legacy FileSystemIO provider should remain compatible without explicit lock: %v", err)
	}
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumberWithLock(2, "legacy.txt", VBAFileBinary, VBAFileReadWrite, VBAFileShared, true); err != nil {
		t.Fatalf("explicit Shared mode needs no restrictive lock capability: %v", err)
	}
	if err := ctx.CloseFileNumber(2); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumberWithLock(3, "legacy.txt", VBAFileBinary, VBAFileReadWrite, VBAFileLockRead, true); err == nil {
		t.Fatal("restrictive lock must fail when provider does not implement FileSystemIOLocking")
	}
}

func TestOpenAccessModeRestrictionsMatchVBASpecification(t *testing.T) {
	ctx, _ := newFileIOContext()
	tests := []struct {
		name   string
		mode   VBAFileMode
		access VBAFileAccess
		wantOK bool
	}{
		{"Input Read", VBAFileInput, VBAFileRead, true},
		{"Input ReadWrite", VBAFileInput, VBAFileReadWrite, false},
		{"Input Write", VBAFileInput, VBAFileWrite, false},
		{"Output Write", VBAFileOutput, VBAFileWrite, true},
		{"Output ReadWrite", VBAFileOutput, VBAFileReadWrite, false},
		{"Output Read", VBAFileOutput, VBAFileRead, false},
		{"Append Write", VBAFileAppend, VBAFileWrite, true},
		{"Append ReadWrite", VBAFileAppend, VBAFileReadWrite, true},
		{"Append Read", VBAFileAppend, VBAFileRead, false},
		{"Binary ReadWrite", VBAFileBinary, VBAFileReadWrite, true},
	}
	for i, test := range tests {
		err := ctx.OpenFileNumber(i+1, test.name, test.mode, test.access)
		if (err == nil) != test.wantOK {
			t.Errorf("%s: OpenFileNumber error = %v, want success=%v", test.name, err, test.wantOK)
		}
		if err == nil {
			if closeErr := ctx.CloseFileNumber(i + 1); closeErr != nil {
				t.Errorf("%s: close: %v", test.name, closeErr)
			}
		}
	}
}

func TestOpenAppendDefaultsToReadWriteAccessFromSource(t *testing.T) {
	ctx, _ := newFileIOContext()
	executeFileSource(t, ctx, `Open "append-default.txt" For Append As #40`)
	file := ctx.openFiles[40]
	if file == nil {
		t.Fatal("Append file number 40 was not opened")
	}
	if file.access != VBAFileReadWrite {
		t.Fatalf("Append default access = %d, want ReadWrite", file.access)
	}
	if err := ctx.CloseFileNumber(40); err != nil {
		t.Fatal(err)
	}
}

func TestVBAFileNumbersAndOutputAppend(t *testing.T) {
	ctx, fs := newFileIOContext()
	first, err := ctx.FreeFileNumber(0)
	if err != nil || first != 1 {
		t.Fatalf("FreeFileNumber = %d, %v", first, err)
	}
	if err := ctx.OpenFileNumber(first, "out.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.WriteFileNumber(first, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.LOF(first); err != nil || got != 5 {
		t.Fatalf("LOF = %d, %v", got, err)
	}
	if got, err := ctx.SeekFileNumber(first, nil); err != nil || got != 6 {
		t.Fatalf("Seek current = %d, %v", got, err)
	}
	if err := ctx.CloseFileNumber(first); err != nil {
		t.Fatal(err)
	}
	if !fs.files["out.txt"].closed {
		t.Fatal("stream should be closed")
	}
	if next, _ := ctx.FreeFileNumber(0); next != 1 {
		t.Fatalf("reused file number = %d", next)
	}

	if err := ctx.OpenFileNumber(1, "out.txt", VBAFileAppend, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.WriteFileNumber(1, []byte("!")); err != nil {
		t.Fatal(err)
	}
	if got := string(fs.files["out.txt"].data); got != "hello!" {
		t.Fatalf("append result = %q", got)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

func TestVBAFileInputLineEOFSeekAndRead(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(7, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if eof, err := ctx.EOF(7); err != nil || eof {
		t.Fatalf("initial EOF = %v, %v", eof, err)
	}
	if got, err := ctx.ReadLineFileNumber(7); err != nil || got != "first" {
		t.Fatalf("first line = %q, %v", got, err)
	}
	if got, err := ctx.Loc(7); err != nil || got != 0 {
		t.Fatalf("Loc after CRLF = %d, %v; want sequential byte position / 128", got, err)
	}
	if got, err := ctx.ReadLineFileNumber(7); err != nil || got != "second" {
		t.Fatalf("second line = %q, %v", got, err)
	}
	if got, err := ctx.ReadLineFileNumber(7); err != nil || got != "last" {
		t.Fatalf("last line = %q, %v", got, err)
	}
	if eof, err := ctx.EOF(7); err != nil || !eof {
		t.Fatalf("EOF at end = %v, %v", eof, err)
	}
	if _, err := ctx.ReadLineFileNumber(7); !errors.Is(err, io.EOF) {
		t.Fatalf("read after EOF = %v", err)
	}
	position := int64(1)
	if got, err := ctx.SeekFileNumber(7, &position); err != nil || got != 1 {
		t.Fatalf("Seek to 1 = %d, %v", got, err)
	}
	var data [5]byte
	if n, err := ctx.ReadFileNumber(7, data[:]); err != nil || n != 5 || string(data[:]) != "first" {
		t.Fatalf("Read = %d %q %v", n, data, err)
	}
	if err := ctx.CloseFileNumber(7); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.EOF(7); err == nil {
		t.Fatal("EOF on closed file should fail")
	}
}

func TestVBAFileCapabilityValidationAndNumberRanges(t *testing.T) {
	ctx, _ := newFileIOContext()
	if got, err := ctx.FreeFileNumber(1); err != nil || got != 256 {
		t.Fatalf("FreeFile range 1 = %d, %v", got, err)
	}
	if _, err := ctx.FreeFileNumber(2); err == nil {
		t.Fatal("invalid range should fail")
	}
	if err := ctx.OpenFileNumber(1, "input.txt", VBAFileInput, VBAFileWrite); err == nil {
		t.Fatal("Input write-only should fail")
	}
	if err := ctx.OpenFileNumber(1, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(1, "input.txt", VBAFileInput, VBAFileRead); err == nil {
		t.Fatal("duplicate file number should fail")
	}
	if _, err := ctx.WriteFileNumber(1, []byte("x")); err == nil {
		t.Fatal("writing Input stream should fail")
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}

	ctx.SetFileSystem(&metadataOnlyFileSystem{})
	if err := ctx.OpenFileNumber(2, "x", VBAFileOutput, VBAFileWrite); err == nil {
		t.Fatal("provider without IO capability should fail")
	}
}

func TestVBAFileWriteTextRecords(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(12, "records.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(12, "alpha", true); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(12, "beta", false); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["records.txt"].data), "alpha\r\nbeta"; got != want {
		t.Fatalf("written records = %q, want %q", got, want)
	}
	if err := ctx.CloseFileNumber(12); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(12, "records.txt", VBAFileAppend, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(12, "gamma", true); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["records.txt"].data), "alpha\r\nbetagamma\r\n"; got != want {
		t.Fatalf("append records = %q, want %q", got, want)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRandomLenConfiguresRecordLengthFromSource(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := "Open \"records.dat\" For Random As #1 Len = 4\nSeek #1, 2"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute Random Open/Seek: %v", err)
	}
	if got := ctx.openFiles[1].recordLen; got != 4 {
		t.Fatalf("record length = %d, want 4", got)
	}
	if got, err := ctx.SeekFileNumber(1, nil); err != nil || got != 2 {
		t.Fatalf("current record = %d, %v; want 2", got, err)
	}
}

func TestRandomOpenUsesVBAStandardRecordLength(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(8, "records.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if got := ctx.openFiles[8].recordLen; got != 128 {
		t.Fatalf("default record length = %d, want 128", got)
	}
}

func TestVBAOpenCloseStatementsExecuteFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	tokens, lexDiagnostics := lexer.New("Open \"out.txt\" For Output As #1\nClose #1\nOpen \"out.txt\" For Append Access Write As #2\nClose").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute Open/Close statements: %v", err)
	}
	if fs.files["out.txt"] == nil || !fs.files["out.txt"].closed {
		t.Fatal("expected Open/Close statements to create and close the host stream")
	}
	if len(ctx.openFiles) != 0 {
		t.Fatalf("open file handles remain: %+v", ctx.openFiles)
	}
}

func TestVBAOpenPrintCloseStatementsExecuteFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	source := "Open \"out.txt\" For Output As #1\nPrint #1, \"alpha\"; \"beta\"\nPrint #1, 42\nClose #1"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got, want := string(fs.files["out.txt"].data), "alphabeta\r\n42\r\n"; got != want {
		t.Fatalf("file output = %q, want %q", got, want)
	}
}

func TestVBALineInputStatementExecutesFromSource(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.Variables.Declare("lineText", runtime.String(""), false); err != nil {
		t.Fatal(err)
	}
	source := "Open \"input.txt\" For Input As #1\nLine Input #1, lineText\nClose #1"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute: %v", err)
	}
	got, err := ctx.Variables.Get("lineText")
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil || text != "first" {
		t.Fatalf("lineText = %q, %v", text, err)
	}
}

func TestVBAWriteInputRoundTripFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	for _, name := range []string{"name", "note"} {
		if err := ctx.Variables.Declare(name, runtime.String(""), false); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Variables.Declare("age", runtime.Long(0), false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("active", runtime.Boolean(false), false); err != nil {
		t.Fatal(err)
	}
	source := "Open \"records.txt\" For Output As #1\nWrite #1, \"Alice, A\" , 37, True, \"say \"\"hi\"\"\"\nClose #1\nOpen \"records.txt\" For Input As #1\nInput #1, name, age, active, note\nClose #1"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute: %v", err)
	}
	gotName, _ := ctx.Variables.Get("name")
	gotAge, _ := ctx.Variables.Get("age")
	gotActive, _ := ctx.Variables.Get("active")
	gotNote, _ := ctx.Variables.Get("note")
	if value, _ := gotName.Text(); value != "Alice, A" {
		t.Fatalf("name = %q", value)
	}
	if value, _ := gotAge.Int64(); value != 37 {
		t.Fatalf("age = %d", value)
	}
	if value, _ := gotActive.Bool(); !value {
		t.Fatalf("active = %v", value)
	}
	if value, _ := gotNote.Text(); value != "say \"hi\"" {
		t.Fatalf("note = %q", value)
	}
	if got := string(fs.files["records.txt"].data); got != "\"Alice, A\",37,#TRUE#,\"say \"\"hi\"\"\"\r\n" {
		t.Fatalf("serialized record = %q", got)
	}
}


func TestVBAFileModeErrorsMapToBadFileMode(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(1, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	_, writeErr := ctx.WriteFileNumber(1, []byte("x"))
	if !errors.Is(writeErr, ErrBadFileMode) {
		t.Fatalf("write to Input file error = %v, want ErrBadFileMode", writeErr)
	}
	if mapped := MapExecutionError(writeErr); mapped == nil || mapped.Number != 54 {
		t.Fatalf("mapped mode error = %#v, want VBA 54", mapped)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(2, "x", VBAFileMode(99), VBAFileReadWrite); !errors.Is(err, ErrBadFileMode) {
		t.Fatalf("invalid Open mode error = %v, want ErrBadFileMode", err)
	}
}



type shortWriteFileSystem struct {
	*memoryIOFileSystem
}

func (fs *shortWriteFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fs.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	return &shortWriteVBAStream{VBAFileStream: stream}, nil
}
func TestVBAFileShortWritesMapToDiskFull(t *testing.T) {
	ctx, base := newFileIOContext()
	ctx.SetFileSystem(&shortWriteFileSystem{memoryIOFileSystem: base})

	if err := ctx.OpenFileNumber(20, "short-output.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.WriteFileNumber(20, []byte("hello")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("WriteFileNumber error = %v, want io.ErrShortWrite", err)
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("short write mapped error = %#v, want VBA 61", mapped)
	}

	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(21, "short-binary.dat", VBAFileBinary, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PutFileBytes(21, nil, []byte{1, 2, 3}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("PutFileBytes error = %v, want io.ErrShortWrite", err)
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("Put short write mapped error = %#v, want VBA 61", mapped)
	}
}


type closeTrackingStream struct {
	VBAFileStream
	number int
	order  *[]int
	fail   bool
}

func (s *closeTrackingStream) Close() error {
	*s.order = append(*s.order, s.number)
	if s.fail {
		return errors.New("provider close failure")
	}
	return s.VBAFileStream.Close()
}

type closeTrackingFileSystem struct {
	*memoryIOFileSystem
	order *[]int
	fail  map[string]bool
}

func (fs *closeTrackingFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fs.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	number := 0
	if path == "first" {
		number = 2
	} else {
		number = 10
	}
	return &closeTrackingStream{VBAFileStream: stream, number: number, order: fs.order, fail: fs.fail[path]}, nil
}

func TestCloseAllFilesAttemptsEveryHandleInNumericOrderAndRetainsFailures(t *testing.T) {
	ctx, base := newFileIOContext()
	var order []int
	ctx.SetFileSystem(&closeTrackingFileSystem{
		memoryIOFileSystem: base,
		order: &order,
		fail: map[string]bool{"first": true},
	})
	if err := ctx.OpenFileNumber(10, "second", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(2, "first", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	err := ctx.CloseAllFiles()
	if err == nil {
		t.Fatal("expected provider close failure")
	}
	if len(order) != 2 || order[0] != 2 || order[1] != 10 {
		t.Fatalf("close order = %v, want [2 10]", order)
	}
	if ctx.openFiles[2] == nil {
		t.Fatal("failed close must retain the file handle for retry")
	}
	if ctx.openFiles[10] != nil {
		t.Fatal("successfully closed handle must be removed")
	}
}


var errInjectedSeekFailure = errors.New("injected seek failure")

type failingRewindStream struct {
	VBAFileStream
	currentSeeks int
}

func (s *failingRewindStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekCurrent {
		s.currentSeeks++
	}
	if whence == io.SeekStart && s.currentSeeks > 0 {
		return 0, errInjectedSeekFailure
	}
	return s.VBAFileStream.Seek(offset, whence)
}

type failingRewindFileSystem struct {
	*memoryIOFileSystem
}

func (fs *failingRewindFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fs.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	return &failingRewindStream{VBAFileStream: stream}, nil
}

func TestLineInputPropagatesCarriageReturnLookaheadRewindFailure(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["cr.txt"] = &memoryVBAStream{data: []byte("first\rsecond\n")}
	ctx.SetFileSystem(&failingRewindFileSystem{memoryIOFileSystem: base})
	if err := ctx.OpenFileNumber(30, "cr.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.ReadLineFileNumber(30); !errors.Is(err, errInjectedSeekFailure) {
		t.Fatalf("ReadLineFileNumber error = %v, want injected rewind failure", err)
	}
}


type permissionSizeStream struct {
	VBAFileStream
}

func (s *permissionSizeStream) Size() (int64, error) {
	return 0, fs.ErrPermission
}

type permissionSizeFileSystem struct {
	*memoryIOFileSystem
}

func (fsys *permissionSizeFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fsys.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	return &permissionSizeStream{VBAFileStream: stream}, nil
}

func TestFileLengthAndEOFQueriesPreserveProviderPermissionErrors(t *testing.T) {
	ctx, base := newFileIOContext()
	ctx.SetFileSystem(&permissionSizeFileSystem{memoryIOFileSystem: base})
	if err := ctx.OpenFileNumber(31, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.LOF(31); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("LOF error = %v, want fs.ErrPermission", err)
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 70 {
		t.Fatalf("LOF mapped error = %#v, want VBA 70", mapped)
	}
	if _, err := ctx.EOF(31); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("EOF error = %v, want fs.ErrPermission", err)
	} else if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 70 {
		t.Fatalf("EOF mapped error = %#v, want VBA 70", mapped)
	}
}


type hostFailureFileStream struct {
	VBAFileStream
	closeErr   error
	seekErr    error
	sizeErr    error
	shortWrite bool
}

func (s *hostFailureFileStream) Close() error {
	if s.closeErr != nil {
		return s.closeErr
	}
	return s.VBAFileStream.Close()
}

func (s *hostFailureFileStream) Seek(offset int64, whence int) (int64, error) {
	if s.seekErr != nil && whence == io.SeekStart {
		return 0, s.seekErr
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func (s *hostFailureFileStream) Size() (int64, error) {
	if s.sizeErr != nil {
		return 0, s.sizeErr
	}
	return s.VBAFileStream.Size()
}

func (s *hostFailureFileStream) Write(data []byte) (int, error) {
	if s.shortWrite && len(data) > 0 {
		return len(data) - 1, nil
	}
	return s.VBAFileStream.Write(data)
}

type hostFailureFileSystem struct {
	*memoryIOFileSystem
	closeErr   error
	seekErr    error
	sizeErr    error
	shortWrite bool
}

func (fsys *hostFailureFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fsys.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	return &hostFailureFileStream{
		VBAFileStream: stream,
		closeErr:      fsys.closeErr,
		seekErr:       fsys.seekErr,
		sizeErr:       fsys.sizeErr,
		shortWrite:    fsys.shortWrite,
	}, nil
}

func TestCloseFileNumberPreservesWrappedHostErrorMetadata(t *testing.T) {
	ctx, base := newFileIOContext()
	hostErr := runtime.NewHostError(440, "host close rejected", "Office.FileSystem.Close", "office-help.chm", 91, fs.ErrPermission)
	ctx.SetFileSystem(&hostFailureFileSystem{memoryIOFileSystem: base, closeErr: hostErr})
	if err := ctx.OpenFileNumber(32, "close.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	mapped := MapExecutionError(ctx.CloseFileNumber(32))
	if mapped == nil || mapped.Number != 440 || mapped.Description != "host close rejected" ||
		mapped.Source != "Office.FileSystem.Close" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 91 || !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatalf("Close metadata not preserved: %#v", mapped)
	}
}

func TestSeekFileNumberPreservesWrappedHostErrorMetadata(t *testing.T) {
	ctx, base := newFileIOContext()
	hostErr := runtime.NewHostError(0, "host seek denied", "Office.FileSystem.Seek", "office-help.chm", 92, fs.ErrPermission)
	ctx.SetFileSystem(&hostFailureFileSystem{memoryIOFileSystem: base, seekErr: hostErr})
	if err := ctx.OpenFileNumber(33, "seek.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	position := int64(2)
	_, err := ctx.SeekFileNumber(33, &position)
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 70 || mapped.Description != "host seek denied" ||
		mapped.Source != "Office.FileSystem.Seek" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 92 || !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatalf("Seek metadata not preserved: %#v (err=%v)", mapped, err)
	}
}

func TestRandomPutShortWriteMapsDiskFull(t *testing.T) {
	ctx, base := newFileIOContext()
	ctx.SetFileSystem(&hostFailureFileSystem{memoryIOFileSystem: base, shortWrite: true})
	if err := ctx.OpenFileNumber(34, "short-write.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(34, 4); err != nil {
		t.Fatal(err)
	}
	err := ctx.PutFileRecord(34, 1, []byte{1, 2, 3, 4})
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("PutFileRecord error = %v, want io.ErrShortWrite", err)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("mapped error = %#v, want VBA 61", mapped)
	}
}

func TestLOFPreservesWrappedHostErrorMetadata(t *testing.T) {
	ctx, base := newFileIOContext()
	hostErr := runtime.NewHostError(0, "host size denied", "Office.FileSystem.Size", "office-help.chm", 93, fs.ErrPermission)
	ctx.SetFileSystem(&hostFailureFileSystem{memoryIOFileSystem: base, sizeErr: hostErr})
	if err := ctx.OpenFileNumber(35, "size.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.LOF(35)
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 70 || mapped.Description != "host size denied" ||
		mapped.Source != "Office.FileSystem.Size" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 93 || !errors.Is(mapped.Cause, fs.ErrPermission) {
		t.Fatalf("LOF metadata not preserved: %#v (err=%v)", mapped, err)
	}
}


type eofWithByteStream struct {
	VBAFileStream
	reads int
}

func (s *eofWithByteStream) Read(data []byte) (int, error) {
	s.reads++
	n, err := s.VBAFileStream.Read(data)
	if s.reads == 2 && n > 0 {
		return n, io.EOF
	}
	return n, err
}

type eofWithByteFileSystem struct {
	*memoryIOFileSystem
}

func (fsys *eofWithByteFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fsys.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	return &eofWithByteStream{VBAFileStream: stream}, nil
}

func TestLineInputRewindsLookaheadByteReturnedWithEOF(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["cr-lookahead.txt"] = &memoryVBAStream{data: []byte("\rX\n")}
	ctx.SetFileSystem(&eofWithByteFileSystem{memoryIOFileSystem: base})
	if err := ctx.OpenFileNumber(36, "cr-lookahead.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.ReadLineFileNumber(36); err != nil || got != "" {
		t.Fatalf("first line = %q, %v; want empty line", got, err)
	}
	if got, err := ctx.ReadLineFileNumber(36); err != nil || got != "X" {
		t.Fatalf("second line = %q, %v; want X", got, err)
	}
}


func TestOpenWithoutModeDefaultsToRandomAtRuntime(t *testing.T) {
	ctx, _ := newFileIOContext()
	executeFileSource(t, ctx, `Open "implicit-random.dat" As #41`)
	file := ctx.openFiles[41]
	if file == nil {
		t.Fatal("file number 41 was not opened")
	}
	if file.mode != VBAFileRandom {
		t.Fatalf("mode = %d, want Random", file.mode)
	}
	if file.access != VBAFileReadWrite {
		t.Fatalf("access = %d, want ReadWrite", file.access)
	}
	if file.recordLen != 128 {
		t.Fatalf("record length = %d, want VBA default 128", file.recordLen)
	}
	if err := ctx.CloseFileNumber(41); err != nil {
		t.Fatal(err)
	}
}


func TestOpenLenUsesVBALimitAndBinaryIgnoresExpression(t *testing.T) {
	ctx, _ := newFileIOContext()
	executeFileSource(t, ctx, `Open "binary-len.dat" For Binary As #42 Len = missingLenVariable`)
	if file := ctx.openFiles[42]; file == nil || file.mode != VBAFileBinary {
		t.Fatalf("Binary Open with ignored Len did not open: %#v", file)
	}
	if err := ctx.CloseFileNumber(42); err != nil {
		t.Fatal(err)
	}

	tokens, lexDiagnostics := lexer.New(`Open "too-large.dat" For Random As #43 Len = 32768`).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); err == nil {
		t.Fatal("Random Len=32768 should exceed the VBA 32767 limit")
	}
	if ctx.openFiles[43] != nil {
		t.Fatal("invalid Random Len must not leave an open file handle")
	}
}



func executeFileSourceResultForTest(ctx *EvaluationContext, source string) error {
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		return fmt.Errorf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		return fmt.Errorf("parser diagnostics: %+v", parseDiagnostics)
	}
	return ctx.Execute(statements)
}

func TestLockUnlockFileRangeLifecycle(t *testing.T) {
	ctx, fs := newFileIOContext()
	executeFileSource(t, ctx, `Open "locked.dat" For Random As #51 Len = 16
Lock #51, 2
Lock #51, 4 To 8
Unlock #51, 2
Unlock #51, 4 To 8`)
	stream := fs.files["locked.dat"]
	if len(stream.locks) != 0 {
		t.Fatalf("locks remain after matching Unlock statements: %#v", stream.locks)
	}
	if err := ctx.CloseFileNumber(51); err != nil {
		t.Fatal(err)
	}
}

func TestLockUnlockWholeFileAndSequentialModeSemantics(t *testing.T) {
	ctx, fs := newFileIOContext()
	executeFileSource(t, ctx, `Open "sequential-lock.txt" For Output As #52
Lock #52, missingStart To missingEnd
Unlock #52, anotherMissingStart To anotherMissingEnd`)
	stream := fs.files["sequential-lock.txt"]
	if len(stream.locks) != 0 {
		t.Fatalf("whole-file lock should be released: %#v", stream.locks)
	}
	if err := ctx.CloseFileNumber(52); err != nil {
		t.Fatal(err)
	}
}

func TestUnlockRequiresExactPreviouslyLockedRange(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := executeFileSourceResultForTest(ctx, `Open "mismatch.dat" For Binary As #53
Lock #53, 10 To 20
Unlock #53, 10 To 19`); err == nil {
		t.Fatal("Unlock with a non-identical range should fail")
	}
	want := vbaFileRange{start: 10, end: 20}
	if _, ok := ctx.openFiles[53].locked[want]; !ok {
		t.Fatalf("mismatched Unlock removed interpreter lock: %#v", ctx.openFiles[53].locked)
	}
	if _, ok := fs.files["mismatch.dat"].locks[want]; !ok {
		t.Fatalf("mismatched Unlock removed provider lock: %#v", fs.files["mismatch.dat"].locks)
	}
	if err := ctx.CloseFileNumber(53); err != nil {
		t.Fatal(err)
	}
}

func TestLockRejectsInvalidRangeAndDuplicate(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := executeFileSourceResultForTest(ctx, `Open "invalid-range.dat" For Binary As #54
Lock #54, 8 To 3`); err == nil {
		t.Fatal("reversed Lock range should fail")
	}
	if len(ctx.openFiles[54].locked) != 0 || len(fs.files["invalid-range.dat"].locks) != 0 {
		t.Fatalf("invalid range changed lock state: interpreter=%#v provider=%#v", ctx.openFiles[54].locked, fs.files["invalid-range.dat"].locks)
	}
	if err := executeFileSourceResultForTest(ctx, `Lock #54, 2 To 4
Lock #54, 2 To 4`); err == nil {
		t.Fatal("duplicate Lock range should fail")
	}
	want := vbaFileRange{start: 2, end: 4}
	if len(ctx.openFiles[54].locked) != 1 || len(fs.files["invalid-range.dat"].locks) != 1 {
		t.Fatalf("duplicate Lock changed lock count: interpreter=%#v provider=%#v", ctx.openFiles[54].locked, fs.files["invalid-range.dat"].locks)
	}
	if _, ok := ctx.openFiles[54].locked[want]; !ok {
		t.Fatalf("duplicate Lock lost original interpreter lock: %#v", ctx.openFiles[54].locked)
	}
	if _, ok := fs.files["invalid-range.dat"].locks[want]; !ok {
		t.Fatalf("duplicate Lock lost original provider lock: %#v", fs.files["invalid-range.dat"].locks)
	}
	if err := ctx.CloseFileNumber(54); err != nil {
		t.Fatal(err)
	}
}


func TestLockRangeOmittedStartDefaultsToOne(t *testing.T) {
	ctx, fs := newFileIOContext()
	executeFileSource(t, ctx, `Open "default-start.dat" For Binary As #55
Lock #55, To 6
Unlock #55, To 6`)
	if len(fs.files["default-start.dat"].locks) != 0 {
		t.Fatalf("matching omitted-start range was not unlocked: %#v", fs.files["default-start.dat"].locks)
	}
	if len(ctx.openFiles[55].locked) != 0 {
		t.Fatalf("interpreter retained omitted-start lock bookkeeping: %#v", ctx.openFiles[55].locked)
	}
	if err := ctx.CloseFileNumber(55); err != nil {
		t.Fatal(err)
	}
}

func TestCloseReleasesAllFileRangeLocks(t *testing.T) {
	ctx, fs := newFileIOContext()
	executeFileSource(t, ctx, `Open "close-lock.dat" For Binary As #56
Lock #56, 1 To 4
Lock #56, 8 To 12`)
	stream := fs.files["close-lock.dat"]
	if len(stream.locks) != 2 {
		t.Fatalf("got %d active locks before Close, want 2", len(stream.locks))
	}
	if err := ctx.CloseFileNumber(56); err != nil {
		t.Fatal(err)
	}
	if len(stream.locks) != 0 {
		t.Fatalf("Close left locks behind: %#v", stream.locks)
	}
}



func TestInputFieldPropagatesCarriageReturnLookaheadRewindFailure(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{name: "unquoted field", data: "first\rsecond\n"},
		{name: "quoted field", data: "\"first\"\rsecond\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, base := newFileIOContext()
			base.files["cr-input.txt"] = &memoryVBAStream{data: []byte(tt.data)}
			ctx.SetFileSystem(&failingRewindFileSystem{memoryIOFileSystem: base})
			if err := ctx.OpenFileNumber(37, "cr-input.txt", VBAFileInput, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if _, err := ctx.readInputFieldFileNumber(37, runtime.StringKind); !errors.Is(err, errInjectedSeekFailure) {
				t.Fatalf("readInputFieldFileNumber error = %v, want injected rewind failure", err)
			}
		})
	}
}


type inputReadErrorWithDataStream struct {
	VBAFileStream
	reads      int
	failOnRead int
	err        error
}

func (s *inputReadErrorWithDataStream) Read(data []byte) (int, error) {
	n, err := s.VBAFileStream.Read(data)
	s.reads++
	failOnRead := s.failOnRead
	if failOnRead == 0 {
		failOnRead = 3
	}
	if s.reads == failOnRead && n > 0 {
		return n, s.err
	}
	return n, err
}

func TestInputFieldPreservesReadErrorReturnedWithByte(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-read-error.txt"] = &memoryVBAStream{data: []byte("abc")}
	if err := ctx.OpenFileNumber(38, "input-read-error.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[38]
	file.stream = &inputReadErrorWithDataStream{
		VBAFileStream: file.stream,
		err:           errInjectedSeekFailure,
	}
	if _, err := ctx.readInputFieldFileNumber(38, runtime.StringKind); !errors.Is(err, errInjectedSeekFailure) {
		t.Fatalf("readInputFieldFileNumber error = %v, want provider read error", err)
	}
}


func TestInputFieldRetainsReadErrorAfterFieldDelimiter(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-delimiter-error.txt"] = &memoryVBAStream{data: []byte("a,b")}
	if err := ctx.OpenFileNumber(39, "input-delimiter-error.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[39]
	file.stream = &inputReadErrorWithDataStream{
		VBAFileStream: file.stream,
		failOnRead:    2,
		err:           errInjectedSeekFailure,
	}
	value, err := ctx.readInputFieldFileNumber(39, runtime.StringKind)
	text, textErr := value.Text()
	if err != nil || textErr != nil || text != "a" {
		t.Fatalf("first field = %v, %v (text error %v); want a, nil", value, err, textErr)
	}
	if _, err := ctx.readInputFieldFileNumber(39, runtime.StringKind); !errors.Is(err, errInjectedSeekFailure) {
		t.Fatalf("second field error = %v, want pending provider read error", err)
	}
}

type inputNoProgressStream struct {
	VBAFileStream
	reads int
}

func (s *inputNoProgressStream) Read([]byte) (int, error) {
	s.reads++
	return 0, nil
}

type inputTransientEmptyReadStream struct {
	VBAFileStream
	emptyReads int
}

func (s *inputTransientEmptyReadStream) Read(data []byte) (int, error) {
	if s.emptyReads > 0 {
		s.emptyReads--
		return 0, nil
	}
	return s.VBAFileStream.Read(data)
}

func TestInputFieldRetriesTransientEmptyRead(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-transient-empty.txt"] = &memoryVBAStream{data: []byte("ok")}
	if err := ctx.OpenFileNumber(41, "input-transient-empty.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[41]
	file.stream = &inputTransientEmptyReadStream{VBAFileStream: file.stream, emptyReads: 2}
	value, err := ctx.readInputFieldFileNumber(41, runtime.StringKind)
	text, textErr := value.Text()
	if err != nil || textErr != nil || text != "ok" {
		t.Fatalf("field = %q, %v (text error %v); want ok, nil", text, err, textErr)
	}
}

func TestInputFieldRejectsReaderWithoutProgress(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-no-progress.txt"] = &memoryVBAStream{data: []byte("x")}
	if err := ctx.OpenFileNumber(40, "input-no-progress.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[40]
	stream := &inputNoProgressStream{VBAFileStream: file.stream}
	file.stream = stream
	if _, err := ctx.readInputFieldFileNumber(40, runtime.StringKind); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("readInputFieldFileNumber error = %v, want io.ErrNoProgress", err)
	}
	if stream.reads != 100 {
		t.Fatalf("empty read count = %d, want 100", stream.reads)
	}
}

func TestSeekFileNumberClearsPendingInputState(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-seek-state.txt"] = &memoryVBAStream{data: []byte("abc")}
	if err := ctx.OpenFileNumber(42, "input-seek-state.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[42]
	file.inputPendingEmpty = true
	file.inputPendingReadErr = errInjectedSeekFailure

	position := int64(1)
	if got, err := ctx.SeekFileNumber(42, &position); err != nil || got != 1 {
		t.Fatalf("Seek to 1 = %d, %v; want 1, nil", got, err)
	}
	if file.inputPendingEmpty || file.inputPendingReadErr != nil {
		t.Fatalf("pending Input state not cleared after successful Seek: empty=%v err=%v",
			file.inputPendingEmpty, file.inputPendingReadErr)
	}
	value, err := ctx.readInputFieldFileNumber(42, runtime.StringKind)
	text, textErr := value.Text()
	if err != nil || textErr != nil || text != "abc" {
		t.Fatalf("Input field = %q, %v (text error %v); want abc, nil", text, err, textErr)
	}
}


func TestReadLineRetriesTransientEmptyRead(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["line-input-transient-empty.txt"] = &memoryVBAStream{data: []byte("first\r\nsecond")}
	if err := ctx.OpenFileNumber(43, "line-input-transient-empty.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[43]
	file.stream = &inputTransientEmptyReadStream{VBAFileStream: file.stream, emptyReads: 2}
	line, err := ctx.ReadLineFileNumber(43)
	if err != nil || line != "first" {
		t.Fatalf("Line Input = %q, %v; want first, nil", line, err)
	}
}

func TestReadLineRejectsPersistentNoProgress(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["line-input-no-progress.txt"] = &memoryVBAStream{data: []byte("unused")}
	if err := ctx.OpenFileNumber(44, "line-input-no-progress.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[44]
	stream := &inputNoProgressStream{VBAFileStream: file.stream}
	file.stream = stream
	if _, err := ctx.ReadLineFileNumber(44); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("Line Input error = %v, want io.ErrNoProgress", err)
	}
	if stream.reads != 100 {
		t.Fatalf("empty read count = %d, want 100", stream.reads)
	}
}


type inputEmptyReadAtStream struct {
	VBAFileStream
	reads      int
	emptyAt    int
	emptyCount int
}

func (s *inputEmptyReadAtStream) Read(data []byte) (int, error) {
	s.reads++
	if s.reads == s.emptyAt && s.emptyCount > 0 {
		s.emptyCount--
		return 0, nil
	}
	return s.VBAFileStream.Read(data)
}

func TestReadLineRetriesTransientEmptyCRLookahead(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["line-input-cr-lookahead-empty.txt"] = &memoryVBAStream{data: []byte("first\r\nsecond")}
	if err := ctx.OpenFileNumber(45, "line-input-cr-lookahead-empty.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[45]
	file.stream = &inputEmptyReadAtStream{
		VBAFileStream: file.stream,
		emptyAt:       7,
		emptyCount:    1,
	}
	line, err := ctx.ReadLineFileNumber(45)
	if err != nil || line != "first" {
		t.Fatalf("Line Input = %q, %v; want first, nil", line, err)
	}
}

func TestReadLinePreservesReadErrorReturnedWithData(t *testing.T) {
	tests := []struct {
		name        string
		data        string
		failOnRead  int
		wantLine    string
	}{
		{name: "ordinary byte", data: "abc", failOnRead: 2, wantLine: "ab"},
		{name: "line terminator", data: "a\nb", failOnRead: 2, wantLine: "a"},
		{name: "carriage return", data: "a\rb", failOnRead: 2, wantLine: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, base := newFileIOContext()
			path := "line-input-read-error.txt"
			base.files[path] = &memoryVBAStream{data: []byte(tt.data)}
			if err := ctx.OpenFileNumber(46, path, VBAFileInput, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[46]
			file.stream = &inputReadErrorWithDataStream{
				VBAFileStream: file.stream,
				failOnRead:    tt.failOnRead,
				err:           errInjectedSeekFailure,
			}
			line, err := ctx.ReadLineFileNumber(46)
			if line != tt.wantLine {
				t.Fatalf("Line Input line = %q, want %q", line, tt.wantLine)
			}
			if !errors.Is(err, errInjectedSeekFailure) {
				t.Fatalf("Line Input error = %v, want injected read error", err)
			}
		})
	}
}


// TestVBAWidthControlsSequentialPrintWrapping verifies Width # wrapping,
// persistent column tracking across Print fragments, and Width # 0 reset.
func TestVBAWidthControlsSequentialPrintWrapping(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(31, "width.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFileWidthNumber(31, 5); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(31, "abc", false); err != nil {
		t.Fatal(err)
	}
	if got := ctx.openFiles[31].lineColumn; got != 3 {
		t.Fatalf("column = %d, want 3", got)
	}
	if err := ctx.WriteLineFileNumber(31, "def", false); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["width.txt"].data), "abcde\r\nf"; got != want {
		t.Fatalf("wrapped output = %q, want %q", got, want)
	}
	if got := ctx.openFiles[31].lineColumn; got != 1 {
		t.Fatalf("column after wrap = %d, want 1", got)
	}
	if err := ctx.SetFileWidthNumber(31, 0); err != nil {
		t.Fatal(err)
	}
	if got := ctx.openFiles[31].lineColumn; got != 0 {
		t.Fatalf("column after Width 0 = %d, want 0", got)
	}
	if err := ctx.WriteLineFileNumber(31, "ghijkl", false); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["width.txt"].data), "abcde\r\nfghijkl"; got != want {
		t.Fatalf("output after disabling width = %q, want %q", got, want)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

// TestVBAWidthValidationAndModeSemantics covers the Width # domain and its
// specified no-op behavior for Binary and Random files.
func TestVBAWidthValidationAndModeSemantics(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.SetFileWidthNumber(1, 80); !errors.Is(err, ErrBadFileNumber) {
		t.Fatalf("Width unopened file = %v", err)
	}
	if err := ctx.OpenFileNumber(1, "output.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{-1, 256} {
		if err := ctx.SetFileWidthNumber(1, width); !errors.Is(err, runtime.ErrInvalidProcedureCall) {
			t.Errorf("Width %d = %v", width, err)
		}
	}
	if err := ctx.SetFileWidthNumber(1, 255); err != nil {
		t.Fatalf("Width 255: %v", err)
	}
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		if err := ctx.OpenFileNumber(2, "records.dat", mode, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetFileWidthNumber(2, 40); err != nil {
			t.Errorf("Width mode %d: %v", mode, err)
		}
		if got := ctx.openFiles[2].lineWidth; got != 0 {
			t.Errorf("mode %d stored Width %d, want no-op", mode, got)
		}
		if err := ctx.CloseFileNumber(2); err != nil {
			t.Fatal(err)
		}
	}
}

// TestVBASequentialPrintTabSpcAndPrintZones exercises the shared output
// column state used by Tab, Spc, and comma-separated Print zones.
func TestVBASequentialPrintTabSpcAndPrintZones(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(41, "layout.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PositionPrintFileNumber(41, 5); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(41, "x", false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PositionPrintFileNumber(41, 3); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(41, "y", false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WritePrintSpacesFileNumber(41, 2); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(41, "z", false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.AdvancePrintZoneFileNumber(41); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["layout.txt"].data), "    x\r\n  y  z        "; got != want {
		t.Fatalf("Tab/Spc/zone output = %q, want %q", got, want)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

// TestVBAPrintWidthWrapsSpacingAndTab verifies that positioning and explicit
// spaces use the same Width # wrapping rules as ordinary Print text.
func TestVBAPrintWidthWrapsSpacingAndTab(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(42, "wrapped-layout.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFileWidthNumber(42, 4); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WritePrintSpacesFileNumber(42, 5); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PositionPrintFileNumber(42, 3); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(42, "q", false); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["wrapped-layout.txt"].data), "   q"; got != want {
		t.Fatalf("wrapped spacing/Tab output = %q, want %q", got, want)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}


// TestVBAWidthExactBoundaryDoesNotEmitDuplicateRecordTerminator verifies
// that automatic Width # wrapping satisfies Print's implicit line ending.
func TestVBAWidthExactBoundaryDoesNotEmitDuplicateRecordTerminator(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(43, "exact-width.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFileWidthNumber(43, 5); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(43, "abcde", true); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["exact-width.txt"].data), "abcde\r\n"; got != want {
		t.Fatalf("exact-width terminated output = %q, want %q", got, want)
	}
	if err := ctx.WriteLineFileNumber(43, "f", true); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["exact-width.txt"].data), "abcde\r\nf\r\n"; got != want {
		t.Fatalf("following record output = %q, want %q", got, want)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

func TestSequentialTextFileIOUsesConfiguredHostCodec(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["ansi-print.txt"] = &memoryVBAStream{}
	if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(71, "ansi-print.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(71, "Price: €", true); err != nil {
		t.Fatal(err)
	}
	want := []byte{'P', 'r', 'i', 'c', 'e', ':', ' ', 0x80, '\r', '\n'}
	if got := fs.files["ansi-print.txt"].data; !bytes.Equal(got, want) {
		t.Fatalf("Print bytes = %x, want %x", got, want)
	}
	if err := ctx.CloseFileNumber(71); err != nil {
		t.Fatal(err)
	}

	fs.files["ansi-input.txt"] = &memoryVBAStream{data: []byte{'P', 'r', 'i', 'c', 'e', ':', ' ', 0x80, '\r', '\n'}}
	if err := ctx.OpenFileNumber(72, "ansi-input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.ReadLineFileNumber(72)
	if err != nil || got != "Price: €" {
		t.Fatalf("Line Input = %q, %v; want %q", got, err, "Price: €")
	}
}

func TestSequentialTextFileIORejectsUnmappableAndUndefinedHostText(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["ascii-output.txt"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(73, "ascii-output.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(73, "€", true); err == nil {
		t.Fatal("Print accepted text that the default ASCII codec cannot represent")
	}
	if got := fs.files["ascii-output.txt"].data; len(got) != 0 {
		t.Fatalf("Print wrote partial bytes %x after codec rejection", got)
	}
	if got := ctx.openFiles[73].lineColumn; got != 0 {
		t.Fatalf("Print column = %d after codec rejection, want unchanged 0", got)
	}

	fs.files["undefined-input.txt"] = &memoryVBAStream{data: []byte{'A', 0x81, '\r', '\n'}}
	if err := ctx.SetFileTextCodec(VBAWindows1252FileTextCodec{}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(74, "undefined-input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.ReadLineFileNumber(74); err == nil || got != "" {
		t.Fatalf("Line Input = %q, %v; want atomic decode failure", got, err)
	}
}

func TestSequentialTextStatementsRejectIncompatibleFileModes(t *testing.T) {
	ctx, _ := newFileIOContext()
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom, VBAFileInput} {
		number := int(mode) + 80
		if err := ctx.OpenFileNumber(number, fmt.Sprintf("print-mode-%d", mode), mode, map[VBAFileMode]VBAFileAccess{
			VBAFileInput: VBAFileRead,
			VBAFileBinary: VBAFileReadWrite,
			VBAFileRandom: VBAFileReadWrite,
		}[mode]); err != nil {
			t.Fatalf("open mode %d: %v", mode, err)
		}
		if err := ctx.WriteLineFileNumber(number, "x", true); !errors.Is(err, ErrBadFileMode) {
			t.Errorf("Print in mode %d error = %v, want ErrBadFileMode", mode, err)
		}
		if err := ctx.CloseFileNumber(number); err != nil {
			t.Fatal(err)
		}
	}

	for _, mode := range []VBAFileMode{VBAFileOutput, VBAFileAppend, VBAFileBinary, VBAFileRandom} {
		number := int(mode) + 90
		access := VBAFileWrite
		if mode == VBAFileBinary || mode == VBAFileRandom {
			access = VBAFileReadWrite
		}
		if err := ctx.OpenFileNumber(number, fmt.Sprintf("line-input-mode-%d", mode), mode, access); err != nil {
			t.Fatalf("open mode %d: %v", mode, err)
		}
		if _, err := ctx.ReadLineFileNumber(number); !errors.Is(err, ErrBadFileMode) {
			t.Errorf("Line Input in mode %d error = %v, want ErrBadFileMode", mode, err)
		}
		if err := ctx.CloseFileNumber(number); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPrintControlHelpersRejectNonSequentialOutputModes(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(111, "binary-print-control.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PositionPrintFileNumber(111, 1); !errors.Is(err, ErrBadFileMode) {
		t.Fatalf("PositionPrintFileNumber on Binary = %v, want ErrBadFileMode", err)
	}
	if err := ctx.WritePrintSpacesFileNumber(111, 0); !errors.Is(err, ErrBadFileMode) {
		t.Fatalf("WritePrintSpacesFileNumber(0) on Binary = %v, want ErrBadFileMode", err)
	}
	if err := ctx.AdvancePrintZoneFileNumber(111); !errors.Is(err, ErrBadFileMode) {
		t.Fatalf("AdvancePrintZoneFileNumber on Binary = %v, want ErrBadFileMode", err)
	}
	if err := ctx.CloseFileNumber(111); err != nil {
		t.Fatal(err)
	}

	if err := ctx.OpenFileNumber(112, "random-print-control.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PositionPrintFileNumber(112, 1); !errors.Is(err, ErrBadFileMode) {
		t.Fatalf("PositionPrintFileNumber on Random = %v, want ErrBadFileMode", err)
	}
}

func TestPositionPrintFileNumberRejectsUnrepresentableColumnWithoutMutation(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["tab-overflow.txt"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(58, "tab-overflow.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[58]
	file.lineColumn = 7
	if err := ctx.PositionPrintFileNumber(58, int64(^uint64(0)>>1)); !errors.Is(err, runtime.ErrOverflow) {
		t.Fatalf("Tab overflow error = %v, want runtime.ErrOverflow", err)
	}
	if file.lineColumn != 7 {
		t.Fatalf("line column after rejected Tab = %d, want 7", file.lineColumn)
	}
	if len(fs.files["tab-overflow.txt"].data) != 0 {
		t.Fatalf("Tab overflow wrote bytes: %v", fs.files["tab-overflow.txt"].data)
	}
	if position := fs.files["tab-overflow.txt"].pos; position != 0 {
		t.Fatalf("stream position after rejected Tab = %d, want 0", position)
	}
}

func TestPositionPrintFileNumberAppliesWidthBeforeColumnRangeCheck(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["tab-width-overflow.txt"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(59, "tab-width-overflow.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFileWidthNumber(59, 80); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PositionPrintFileNumber(59, int64(^uint64(0)>>1)); err != nil {
		t.Fatalf("Tab with Width # modulo should be representable: %v", err)
	}
	if got := ctx.openFiles[59].lineColumn; got < 0 || got >= 80 {
		t.Fatalf("line column after width-limited Tab = %d, want 0..79", got)
	}
}

func TestSeekCurrentRejectsOneBasedPositionOverflow(t *testing.T) {
	const maxInt64 = int64(^uint64(0) >> 1)
	t.Run("byte position", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.OpenFileNumber(60, "seek-byte-overflow.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		stream := fs.files["seek-byte-overflow.bin"]
		stream.pos = maxInt64
		if got, err := ctx.SeekFileNumber(60, nil); !errors.Is(err, runtime.ErrOverflow) || got != 0 {
			t.Fatalf("Seek current = %d, %v; want 0, runtime.ErrOverflow", got, err)
		}
		if stream.pos != maxInt64 {
			t.Fatalf("stream position after overflow = %d, want unchanged %d", stream.pos, maxInt64)
		}
	})

	t.Run("Random record position", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.OpenFileNumber(61, "seek-record-overflow.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		stream := fs.files["seek-record-overflow.dat"]
		ctx.openFiles[61].recordLen = 1
		stream.pos = maxInt64
		if got, err := ctx.SeekFileNumber(61, nil); !errors.Is(err, runtime.ErrOverflow) || got != 0 {
			t.Fatalf("Random Seek current = %d, %v; want 0, runtime.ErrOverflow", got, err)
		}
		if stream.pos != maxInt64 {
			t.Fatalf("Random stream position after overflow = %d, want unchanged %d", stream.pos, maxInt64)
		}
	})
}

type invalidCountReadVBAStream struct {
	VBAFileStream
	count int
}

func (s invalidCountReadVBAStream) Read([]byte) (int, error) {
	return s.count, nil
}

type invalidCountWriteVBAStream struct {
	VBAFileStream
	count int
}

func (s invalidCountWriteVBAStream) Write([]byte) (int, error) {
	return s.count, nil
}

func TestFileNumberReadAndWriteRejectInvalidProviderCounts(t *testing.T) {
	t.Run("negative read count", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(62, "invalid-read-count.bin", VBAFileBinary, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[62]
		file.stream = invalidCountReadVBAStream{VBAFileStream: file.stream, count: -1}
		var data [2]byte
		if n, err := ctx.ReadFileNumber(62, data[:]); n != 0 || err == nil || !strings.Contains(err.Error(), "invalid byte count -1") {
			t.Fatalf("ReadFileNumber = %d, %v; want sanitized invalid-count error", n, err)
		}
	})

	t.Run("oversized read count", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(63, "invalid-read-count-large.bin", VBAFileBinary, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[63]
		file.stream = invalidCountReadVBAStream{VBAFileStream: file.stream, count: 3}
		var data [2]byte
		if n, err := ctx.ReadFileNumber(63, data[:]); n != 0 || err == nil || !strings.Contains(err.Error(), "invalid byte count 3") {
			t.Fatalf("ReadFileNumber = %d, %v; want sanitized invalid-count error", n, err)
		}
	})

	t.Run("negative write count", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(64, "invalid-write-count.bin", VBAFileOutput, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[64]
		file.stream = invalidCountWriteVBAStream{VBAFileStream: file.stream, count: -1}
		if n, err := ctx.WriteFileNumber(64, []byte{1, 2}); n != 0 || err == nil || !strings.Contains(err.Error(), "invalid byte count -1") {
			t.Fatalf("WriteFileNumber = %d, %v; want sanitized invalid-count error", n, err)
		}
	})

	t.Run("oversized write count", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(65, "invalid-write-count-large.bin", VBAFileOutput, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[65]
		file.stream = invalidCountWriteVBAStream{VBAFileStream: file.stream, count: 3}
		if n, err := ctx.WriteFileNumber(65, []byte{1, 2}); n != 0 || err == nil || !strings.Contains(err.Error(), "invalid byte count 3") {
			t.Fatalf("WriteFileNumber = %d, %v; want sanitized invalid-count error", n, err)
		}
	})
}

func TestLineInputRejectsInvalidProviderReadCounts(t *testing.T) {
	for _, count := range []int{-1, 2} {
		t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := ctx.OpenFileNumber(68, "invalid-line-read-count.txt", VBAFileInput, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[68]
			file.stream = invalidCountReadVBAStream{VBAFileStream: file.stream, count: count}
			if got, err := ctx.ReadLineFileNumber(68); got != "" || err == nil || !strings.Contains(err.Error(), fmt.Sprintf("invalid byte count %d", count)) {
				t.Fatalf("ReadLineFileNumber = %q, %v; want invalid provider count error", got, err)
			}
		})
	}
}

func TestSeekFileNumberRejectsMismatchedAbsoluteSeek(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(73, "mismatched-seek.bin", VBAFileBinary, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[73]
	file.stream = mismatchedSeekVBAStream{VBAFileStream: file.stream}
	position := int64(3)
	if got, err := ctx.SeekFileNumber(73, &position); err == nil || got != 0 || !strings.Contains(err.Error(), "invalid seek position") {
		t.Fatalf("SeekFileNumber = %d, %v; want mismatched absolute-seek error", got, err)
	}
}

type negativeCurrentPositionVBAStream struct {
	VBAFileStream
}

func (s negativeCurrentPositionVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekCurrent {
		return -1, nil
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestFilePositionQueriesRejectNegativeProviderPositions(t *testing.T) {
	for _, operation := range []string{"EOF", "Loc", "Seek"} {
		t.Run(operation, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := ctx.OpenFileNumber(74, "negative-current-position.bin", VBAFileBinary, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[74]
			file.stream = negativeCurrentPositionVBAStream{VBAFileStream: file.stream}
			switch operation {
			case "EOF":
				if got, err := ctx.EOF(74); err == nil || got || !strings.Contains(err.Error(), "invalid current seek position -1") {
					t.Fatalf("EOF = %v, %v; want negative-position error", got, err)
				}
			case "Loc":
				if got, err := ctx.Loc(74); err == nil || got != 0 || !strings.Contains(err.Error(), "invalid current seek position -1") {
					t.Fatalf("Loc = %d, %v; want negative-position error", got, err)
				}
			case "Seek":
				if got, err := ctx.SeekFileNumber(74, nil); err == nil || got != 0 || !strings.Contains(err.Error(), "invalid current seek position -1") {
					t.Fatalf("Seek = %d, %v; want negative-position error", got, err)
				}
			}
		})
	}
}

func TestLineInputRejectsNegativePositionAfterCarriageReturn(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["negative-cr-position.txt"] = &memoryVBAStream{data: []byte("\rnext")}
	if err := ctx.OpenFileNumber(75, "negative-cr-position.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[75]
	file.stream = negativeCurrentPositionVBAStream{VBAFileStream: file.stream}
	if got, err := ctx.ReadLineFileNumber(75); got != "" || err == nil || !strings.Contains(err.Error(), "invalid current seek position -1") {
		t.Fatalf("ReadLineFileNumber = %q, %v; want negative-position error", got, err)
	}
}

type invalidSizeVBAStream struct {
	VBAFileStream
	size int64
}

func (s invalidSizeVBAStream) Size() (int64, error) {
	return s.size, nil
}

type mismatchedEndSeekVBAStream struct {
	VBAFileStream
}

func (s mismatchedEndSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	position, err := s.VBAFileStream.Seek(offset, whence)
	if err != nil {
		return position, err
	}
	if whence == io.SeekEnd {
		return position + 1, nil
	}
	return position, nil
}

type nonMovingEndSeekVBAStream struct {
	VBAFileStream
}

func (s nonMovingEndSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekEnd {
		return s.VBAFileStream.Size()
	}
	return s.VBAFileStream.Seek(offset, whence)
}

type appendValidationFileSystem struct {
	*memoryIOFileSystem
	wrap func(VBAFileStream) VBAFileStream
}

func (fsys *appendValidationFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fsys.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fsys.wrap != nil {
		stream = fsys.wrap(stream)
	}
	return stream, nil
}

func (fsys *appendValidationFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fsys.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fsys.lockModes == nil {
		fsys.lockModes = make(map[string]VBAFileLock)
	}
	fsys.lockModes[path] = lock
	return stream, nil
}

func TestAppendOpenRejectsInvalidEndPositionAndSize(t *testing.T) {
	t.Run("mismatched SeekEnd position", func(t *testing.T) {
		ctx, base := newFileIOContext()
		base.files["append-mismatch.txt"] = &memoryVBAStream{data: []byte("content")}
		ctx.SetFileSystem(&appendValidationFileSystem{
			memoryIOFileSystem: base,
			wrap: func(stream VBAFileStream) VBAFileStream {
				return mismatchedEndSeekVBAStream{VBAFileStream: stream}
			},
		})
		if err := ctx.OpenFileNumber(76, "append-mismatch.txt", VBAFileAppend, VBAFileWrite); err == nil ||
			!strings.Contains(err.Error(), "append seek position") {
			t.Fatalf("Open append error = %v; want mismatched end-position error", err)
		}
		if base.files["append-mismatch.txt"].closed != true {
			t.Fatal("stream should be closed after invalid append positioning")
		}
	})

	t.Run("SeekEnd reports end without moving current position", func(t *testing.T) {
		ctx, base := newFileIOContext()
		base.files["append-nonmoving.txt"] = &memoryVBAStream{data: []byte("content")}
		ctx.SetFileSystem(&appendValidationFileSystem{
			memoryIOFileSystem: base,
			wrap: func(stream VBAFileStream) VBAFileStream {
				return nonMovingEndSeekVBAStream{VBAFileStream: stream}
			},
		})
		if err := ctx.OpenFileNumber(79, "append-nonmoving.txt", VBAFileAppend, VBAFileWrite); err == nil ||
			!strings.Contains(err.Error(), "current position") {
			t.Fatalf("Open append error = %v; want current-position mismatch error", err)
		}
		if !base.files["append-nonmoving.txt"].closed {
			t.Fatal("stream should be closed after invalid append positioning")
		}
	})

	t.Run("negative provider size", func(t *testing.T) {
		ctx, base := newFileIOContext()
		base.files["append-negative-size.txt"] = &memoryVBAStream{data: []byte("content")}
		ctx.SetFileSystem(&appendValidationFileSystem{
			memoryIOFileSystem: base,
			wrap: func(stream VBAFileStream) VBAFileStream {
				return invalidSizeVBAStream{VBAFileStream: stream, size: -1}
			},
		})
		if err := ctx.OpenFileNumber(77, "append-negative-size.txt", VBAFileAppend, VBAFileWrite); err == nil ||
			!strings.Contains(err.Error(), "invalid file size -1") {
			t.Fatalf("Open append error = %v; want negative-size error", err)
		}
		if base.files["append-negative-size.txt"].closed != true {
			t.Fatal("stream should be closed after invalid append size")
		}
	})
}

func TestLocUsesModeSpecificPositionUnits(t *testing.T) {
	newContextWithData := func(path string, data []byte) (*EvaluationContext, *memoryIOFileSystem) {
		ctx, fs := newFileIOContext()
		fs.files[path] = &memoryVBAStream{data: append([]byte(nil), data...)}
		return ctx, fs
	}

	t.Run("Input divides byte position by 128", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-input.dat", bytes.Repeat([]byte{'I'}, 300))
		if err := ctx.OpenFileNumber(89, "loc-input.dat", VBAFileInput, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		position := int64(129)
		if _, err := ctx.SeekFileNumber(89, &position); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(89); err != nil || got != 1 {
			t.Fatalf("Loc(Input at byte 129) = %d, %v; want 1", got, err)
		}
	})

	t.Run("Append divides byte position by 128", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-append.dat", bytes.Repeat([]byte{'A'}, 300))
		if err := ctx.OpenFileNumber(90, "loc-append.dat", VBAFileAppend, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(90); err != nil || got != 2 {
			t.Fatalf("Loc(Append at byte 300) = %d, %v; want 2", got, err)
		}
	})

	t.Run("Output divides byte position by 128", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-output.dat", nil)
		if err := ctx.OpenFileNumber(91, "loc-output.dat", VBAFileOutput, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		position := int64(129)
		if _, err := ctx.SeekFileNumber(91, &position); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(91); err != nil || got != 1 {
			t.Fatalf("Loc(Output at byte 129) = %d, %v; want 1", got, err)
		}
	})

	t.Run("Binary Seek does not change last I/O position", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-binary.dat", bytes.Repeat([]byte{'B'}, 300))
		if err := ctx.OpenFileNumber(92, "loc-binary.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		position := int64(129)
		if _, err := ctx.SeekFileNumber(92, &position); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(92); err != nil || got != 0 {
			t.Fatalf("Loc(Binary after Seek to byte 129) = %d, %v; want 0 before any I/O", got, err)
		}
	})

	t.Run("Binary partial Get reports last byte actually read", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-binary-partial.dat", []byte("ABC"))
		if err := ctx.OpenFileNumber(94, "loc-binary-partial.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		position := int64(2)
		gotBytes, err := ctx.GetFileBytes(94, &position, 4)
		if !errors.Is(err, io.ErrUnexpectedEOF) || !bytes.Equal(gotBytes, []byte("BC")) {
			t.Fatalf("partial Binary Get at byte 2 = %q, %v; want BC and io.ErrUnexpectedEOF", gotBytes, err)
		}
		if got, err := ctx.Loc(94); err != nil || got != 3 {
			t.Fatalf("Loc after partial Binary Get = %d, %v; want last byte 3", got, err)
		}
	})

	t.Run("Binary reports last byte after Get and Put", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-binary-io.dat", []byte("ABCDE"))
		if err := ctx.OpenFileNumber(93, "loc-binary-io.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		readPosition := int64(2)
		gotBytes, err := ctx.GetFileBytes(93, &readPosition, 2)
		if err != nil || !bytes.Equal(gotBytes, []byte("BC")) {
			t.Fatalf("Binary Get at byte 2 = %q, %v; want BC", gotBytes, err)
		}
		if got, err := ctx.Loc(93); err != nil || got != 3 {
			t.Fatalf("Loc after Binary Get bytes 2..3 = %d, %v; want last byte 3", got, err)
		}
		seekPosition := int64(1)
		if _, err := ctx.SeekFileNumber(93, &seekPosition); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(93); err != nil || got != 3 {
			t.Fatalf("Loc after Seek following Binary Get = %d, %v; want last byte 3", got, err)
		}
		writePosition := int64(4)
		if err := ctx.PutFileBytes(93, &writePosition, []byte("XY")); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(93); err != nil || got != 5 {
			t.Fatalf("Loc after Binary Put bytes 4..5 = %d, %v; want last byte 5", got, err)
		}
	})
}

func TestRandomLOFEOFAndPositionQueriesAtPartialAndBeyondEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-lof-eof-position.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("ABCDEF")}
	if err := ctx.OpenFileNumber(86, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(86, 4); err != nil {
		t.Fatal(err)
	}

	if got, err := ctx.LOF(86); err != nil || got != 6 {
		t.Fatalf("LOF = %d, %v; want byte length 6", got, err)
	}
	if err := func() error {
		_, err := ctx.SeekFileRecord(86, 2)
		return err
	}(); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.EOF(86); err != nil || got {
		t.Fatalf("EOF at byte offset 4 of 6 = %v, %v; want false", got, err)
	}
	if got, err := ctx.Loc(86); err != nil || got != 0 {
		t.Fatalf("Loc after Seek to record 2 = %d, %v; want 0 before any successful Get/Put", got, err)
	}
	if got, err := ctx.SeekFileNumber(86, nil); err != nil || got != 2 {
		t.Fatalf("Seek at byte offset 4 = %d, %v; want 2", got, err)
	}
	if record, err := ctx.GetFileRecord(86, 1); err != nil || !bytes.Equal(record, []byte("ABCD")) {
		t.Fatalf("Get complete Random record 1 = %q, %v; want ABCD", record, err)
	}
	if got, err := ctx.Loc(86); err != nil || got != 1 {
		t.Fatalf("Loc after complete Random Get record 1 = %d, %v; want 1", got, err)
	}
	if partial, err := ctx.GetFileRecord(86, 2); !errors.Is(err, io.ErrUnexpectedEOF) || !bytes.Equal(partial, []byte("EF")) {
		t.Fatalf("Get partial Random record 2 = %q, %v; want EF and io.ErrUnexpectedEOF", partial, err)
	}
	if got, err := ctx.Loc(86); err != nil || got != 1 {
		t.Fatalf("Loc after incomplete Random Get of record 2 = %d, %v; want last complete record 1", got, err)
	}
	if got, err := ctx.EOF(86); err != nil || !got {
		t.Fatalf("EOF after incomplete Random Get of record 2 = %v, %v; want true", got, err)
	}

	if _, err := ctx.SeekFileRecord(86, 3); err != nil {
		t.Fatal(err)
	}
	position, err := fs.files[path].Seek(0, io.SeekCurrent)
	if err != nil || position != 8 {
		t.Fatalf("stream position after Seek record 3 = %d, %v; want 8", position, err)
	}
	if got, err := ctx.EOF(86); err != nil || got {
		t.Fatalf("EOF after Seek beyond byte length = %v, %v; want false until an incomplete Get", got, err)
	}
	if got, err := ctx.Loc(86); err != nil || got != 1 {
		t.Fatalf("Loc after Seek to record 3 = %d, %v; want last I/O record 1", got, err)
	}
	if _, err := ctx.GetFileRecord(86, 3); !errors.Is(err, io.EOF) {
		t.Fatalf("Get record beyond EOF error = %v; want io.EOF", err)
	}
	if got, err := ctx.EOF(86); err != nil || !got {
		t.Fatalf("EOF after incomplete Random Get = %v, %v; want true", got, err)
	}
	if got, err := ctx.Loc(86); err != nil || got != 1 {
		t.Fatalf("Loc after incomplete Get beyond EOF = %d, %v; want last completed record 1", got, err)
	}
	if got, err := ctx.SeekFileNumber(86, nil); err != nil || got != 3 {
		t.Fatalf("Seek beyond EOF = %d, %v; want 3", got, err)
	}
	position, err = fs.files[path].Seek(0, io.SeekCurrent)
	if err != nil || position != 8 {
		t.Fatalf("EOF/Loc/Seek queries changed stream position to %d, %v; want 8", position, err)
	}
}

func TestBinaryEOFTracksIncompleteGetRatherThanSeekPosition(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-eof-get-state.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("ABC")}
	if err := ctx.OpenFileNumber(88, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	position := int64(5)
	if _, err := ctx.SeekFileNumber(88, &position); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.EOF(88); err != nil || got {
		t.Fatalf("EOF after Binary Seek beyond EOF = %v, %v; want false", got, err)
	}
	if _, err := ctx.GetFileBytes(88, nil, 1); !errors.Is(err, io.EOF) {
		t.Fatalf("Binary Get beyond EOF error = %v; want io.EOF", err)
	}
	if got, err := ctx.EOF(88); err != nil || !got {
		t.Fatalf("EOF after incomplete Binary Get = %v, %v; want true", got, err)
	}
	position = 1
	if _, err := ctx.GetFileBytes(88, &position, 1); err != nil {
		t.Fatalf("complete Binary Get error = %v", err)
	}
	if got, err := ctx.EOF(88); err != nil || got {
		t.Fatalf("EOF after subsequent complete Binary Get = %v, %v; want false", got, err)
	}
}

func TestEOFForOutputModeIsAlwaysTrue(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "eof-output-always-true.txt"
	fs.files[path] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(87, path, VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(87, "payload", false); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.EOF(87); err != nil || !got {
		t.Fatalf("EOF after Output write = %v, %v; want true", got, err)
	}
	position := int64(1)
	if _, err := ctx.SeekFileNumber(87, &position); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.EOF(87); err != nil || !got {
		t.Fatalf("EOF after rewinding Output file = %v, %v; want true regardless of position", got, err)
	}
	if got, err := ctx.LOF(87); err != nil || got != int32(len("payload")) {
		t.Fatalf("LOF after Output rewind = %d, %v; want payload length %d", got, err, len("payload"))
	}
}

func TestEOFRejectsNegativeProviderSize(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(78, "negative-size.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[78]
	file.stream = invalidSizeVBAStream{VBAFileStream: file.stream, size: -1}
	if got, err := ctx.EOF(78); err == nil || got || !strings.Contains(err.Error(), "invalid file size -1") {
		t.Fatalf("EOF = %v, %v; want negative-size error", got, err)
	}
	if got, err := ctx.LOF(78); err == nil || got != 0 || !strings.Contains(err.Error(), "invalid file size -1") {
		t.Fatalf("LOF = %d, %v; want negative-size error", got, err)
	}
}



type failingAppendSeekVBAStream struct {
	VBAFileStream
	whence int
}

func (s failingAppendSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == s.whence {
		return 0, errInjectedSeekFailure
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestAppendOpenPropagatesSeekValidationFailures(t *testing.T) {
	for _, test := range []struct {
		name   string
		whence int
		want   string
	}{
		{name: "SeekEnd failure", whence: io.SeekEnd, want: "seek append position"},
		{name: "current-position query failure", whence: io.SeekCurrent, want: "verify append position"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, base := newFileIOContext()
			path := "append-seek-failure.txt"
			base.files[path] = &memoryVBAStream{data: []byte("content")}
			ctx.SetFileSystem(&appendValidationFileSystem{
				memoryIOFileSystem: base,
				wrap: func(stream VBAFileStream) VBAFileStream {
					return failingAppendSeekVBAStream{VBAFileStream: stream, whence: test.whence}
				},
			})
			if err := ctx.OpenFileNumber(80, path, VBAFileAppend, VBAFileWrite); err == nil ||
				!strings.Contains(err.Error(), test.want) || !errors.Is(err, errInjectedSeekFailure) {
				t.Fatalf("Open append error = %v; want %q wrapping injected seek failure", err, test.want)
			}
			if !base.files[path].closed {
				t.Fatal("stream should be closed after append seek validation failure")
			}
			if ctx.openFiles[80] != nil {
				t.Fatal("invalid append stream must not be registered")
			}
		})
	}
}


type invalidCRLookaheadCountVBAStream struct {
	VBAFileStream
	reads int
	count int
}

func (s *invalidCRLookaheadCountVBAStream) Read(data []byte) (int, error) {
	s.reads++
	if s.reads == 2 {
		return s.count, nil
	}
	return s.VBAFileStream.Read(data)
}

func TestLineInputRejectsInvalidCRLookaheadProviderCounts(t *testing.T) {
	for _, count := range []int{-1, 2} {
		t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
			ctx, base := newFileIOContext()
			path := "line-input-invalid-cr-lookahead.txt"
			base.files[path] = &memoryVBAStream{data: []byte("\rnext")}
			if err := ctx.OpenFileNumber(81, path, VBAFileInput, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[81]
			stream := &invalidCRLookaheadCountVBAStream{VBAFileStream: file.stream, count: count}
			file.stream = stream
			if got, err := ctx.ReadLineFileNumber(81); got != "" || err == nil ||
				!strings.Contains(err.Error(), fmt.Sprintf("inspect line terminator: invalid byte count %d", count)) {
				t.Fatalf("ReadLineFileNumber = %q, %v; want invalid CR lookahead count error", got, err)
			}
			if stream.reads != 2 {
				t.Fatalf("provider read calls = %d, want 2", stream.reads)
			}
		})
	}
}

type inputCRLookaheadNoProgressStream struct {
	VBAFileStream
	reads int
}

func (s *inputCRLookaheadNoProgressStream) Read(data []byte) (int, error) {
	s.reads++
	if s.reads > 1 {
		return 0, nil
	}
	return s.VBAFileStream.Read(data)
}

func TestLineInputRejectsPersistentNoProgressDuringCRLookahead(t *testing.T) {
	ctx, base := newFileIOContext()
	path := "line-input-cr-lookahead-no-progress.txt"
	base.files[path] = &memoryVBAStream{data: []byte("\rnext")}
	if err := ctx.OpenFileNumber(82, path, VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[82]
	stream := &inputCRLookaheadNoProgressStream{VBAFileStream: file.stream}
	file.stream = stream
	if got, err := ctx.ReadLineFileNumber(82); got != "" || !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("ReadLineFileNumber = %q, %v; want CR lookahead no-progress error", got, err)
	}
	if stream.reads != 101 {
		t.Fatalf("provider read calls = %d, want 101 (one CR plus 100 empty lookahead reads)", stream.reads)
	}
}


type failingCRLookaheadPositionStream struct {
	VBAFileStream
}

func (s failingCRLookaheadPositionStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekCurrent {
		return 0, errInjectedSeekFailure
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestLineInputPropagatesCarriageReturnLookaheadPositionFailure(t *testing.T) {
	ctx, base := newFileIOContext()
	path := "cr-lookahead-position-failure.txt"
	base.files[path] = &memoryVBAStream{data: []byte("\rnext")}
	if err := ctx.OpenFileNumber(83, path, VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[83]
	file.stream = failingCRLookaheadPositionStream{VBAFileStream: file.stream}
	if got, err := ctx.ReadLineFileNumber(83); got != "" || !errors.Is(err, errInjectedSeekFailure) ||
		!strings.Contains(err.Error(), "locate after carriage return") {
		t.Fatalf("ReadLineFileNumber = %q, %v; want wrapped current-position failure", got, err)
	}
}


func TestWindowsCodePageCodecsMatchDefinedByteDomains(t *testing.T) {
	tests := []struct {
		name      string
		codec     VBAFileTextCodec
		undefined []byte
		pairs     []struct {
			value string
			byte  byte
		}
	}{
		{
			name: "Windows-1252", codec: VBAWindows1252FileTextCodec{},
			undefined: []byte{0x81, 0x8d, 0x8f, 0x90, 0x9d},
			pairs: []struct { value string; byte byte }{
				{"€", 0x80}, {"‚", 0x82}, {"Œ", 0x8c}, {"ž", 0x9e}, {"Ÿ", 0x9f}, {"é", 0xe9},
			},
		},
		{
			name: "Windows-1251", codec: VBAWindows1251FileTextCodec{},
			undefined: []byte{0x98},
			pairs: []struct { value string; byte byte }{
				{"Ђ", 0x80}, {"Љ", 0x8a}, {"Ё", 0xa8}, {"№", 0xb9}, {"А", 0xc0}, {"я", 0xff},
			},
		},
		{
			name: "Windows-1250", codec: VBAWindows1250FileTextCodec{},
			undefined: []byte{0x81, 0x83, 0x88, 0x90, 0x98},
			pairs: []struct { value string; byte byte }{
				{"€", 0x80}, {"Ś", 0x8c}, {"Ž", 0x8e}, {"Ą", 0xa5}, {"Ł", 0xa3}, {"ż", 0xbf},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for _, value := range test.undefined {
				if _, err := test.codec.Decode([]byte{value}); err == nil {
					t.Errorf("Decode(%02x) succeeded; want undefined-byte error", value)
				}
			}
			for _, pair := range test.pairs {
				encoded, err := test.codec.Encode(pair.value)
				if err != nil {
					t.Errorf("Encode(%q): %v", pair.value, err)
					continue
				}
				if !bytes.Equal(encoded, []byte{pair.byte}) {
					t.Errorf("Encode(%q) = %x, want %02x", pair.value, encoded, pair.byte)
				}
				decoded, err := test.codec.Decode([]byte{pair.byte})
				if err != nil || decoded != pair.value {
					t.Errorf("Decode(%02x) = %q, %v; want %q", pair.byte, decoded, err, pair.value)
				}
			}
			if _, err := test.codec.Encode("漢"); err == nil {
				t.Error("Encode(unrepresentable Han character) succeeded")
			}
		})
	}
}

func TestWindowsCodePageCodecsRoundTripEveryDefinedByte(t *testing.T) {
	tests := []struct {
		name      string
		codec     VBAFileTextCodec
		undefined map[byte]bool
	}{
		{"Windows-1252", VBAWindows1252FileTextCodec{}, map[byte]bool{0x81: true, 0x8d: true, 0x8f: true, 0x90: true, 0x9d: true}},
		{"Windows-1251", VBAWindows1251FileTextCodec{}, map[byte]bool{0x98: true}},
		{"Windows-1250", VBAWindows1250FileTextCodec{}, map[byte]bool{0x81: true, 0x83: true, 0x88: true, 0x90: true, 0x98: true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for raw := 0; raw <= 0xff; raw++ {
				input := []byte{byte(raw)}
				decoded, err := test.codec.Decode(input)
				if test.undefined[byte(raw)] {
					if err == nil {
						t.Errorf("Decode(%02x) succeeded; want undefined-byte error", raw)
					}
					continue
				}
				if err != nil {
					t.Errorf("Decode(%02x): %v", raw, err)
					continue
				}
				encoded, err := test.codec.Encode(decoded)
				if err != nil || !bytes.Equal(encoded, input) {
					t.Errorf("round trip %02x -> %q -> %x, err %v", raw, decoded, encoded, err)
				}
			}
		})
	}
}


type writeResultVBAStream struct {
	VBAFileStream
	count int
	err   error
}

func (s writeResultVBAStream) Write(data []byte) (int, error) {
	return s.count, s.err
}

func TestWriteFileNumberPreservesPartialCountAndProviderError(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(116, "partial-write-error.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	providerErr := fs.ErrPermission
	file := ctx.openFiles[116]
	file.stream = writeResultVBAStream{VBAFileStream: file.stream, count: 2, err: providerErr}

	n, err := ctx.WriteFileNumber(116, []byte{1, 2, 3, 4})
	if n != 2 {
		t.Fatalf("WriteFileNumber count = %d, want provider-reported partial count 2", n)
	}
	if !errors.Is(err, providerErr) {
		t.Fatalf("WriteFileNumber error = %v, want wrapped provider error %v", err, providerErr)
	}
	if errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("WriteFileNumber error = %v; provider error must take precedence over synthetic short-write", err)
	}
}


func TestRandomSeekPastEOFExtendsWritableFileByWholeRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-extends-file.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("ABCDEF")}
	if err := ctx.OpenFileNumber(94, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(94, 4); err != nil {
		t.Fatal(err)
	}

	if got, err := ctx.SeekFileRecord(94, 3); err != nil || got != 3 {
		t.Fatalf("SeekFileRecord(3) = %d, %v; want 3", got, err)
	}
	if got, err := ctx.LOF(94); err != nil || got != 12 {
		t.Fatalf("LOF after seeking to record 3 = %d, %v; want 12-byte three-record file", got, err)
	}
	if got, err := ctx.EOF(94); err != nil || got {
		t.Fatalf("EOF at start of extended record 3 = %v, %v; want false", got, err)
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 8 {
		t.Fatalf("stream position = %d, %v; want record 3 offset 8", position, err)
	}
}

func TestRandomSeekPastEOFDoesNotExtendReadOnlyFile(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-readonly-no-extend.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("ABCDEF")}
	if err := ctx.OpenFileNumber(95, path, VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(95, 4); err != nil {
		t.Fatal(err)
	}

	if got, err := ctx.SeekFileRecord(95, 3); err != nil || got != 3 {
		t.Fatalf("SeekFileRecord(3) = %d, %v; want 3", got, err)
	}
	if got, err := ctx.LOF(95); err != nil || got != 6 {
		t.Fatalf("LOF after read-only seek = %d, %v; want unchanged 6", got, err)
	}
	if got, err := ctx.EOF(95); err != nil || !got {
		t.Fatalf("EOF at read-only position beyond file = %v, %v; want true", got, err)
	}
}


func TestSeekPastEOFExtendsWritableByteModeFiles(t *testing.T) {
	tests := []struct {
		name   string
		mode   VBAFileMode
		access VBAFileAccess
		data   []byte
	}{
		{name: "Binary", mode: VBAFileBinary, access: VBAFileReadWrite, data: []byte("abc")},
		{name: "Output", mode: VBAFileOutput, access: VBAFileWrite},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := fmt.Sprintf("seek-byte-mode-%d.dat", i)
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), tt.data...)}
			if err := ctx.OpenFileNumber(96+i, path, tt.mode, tt.access); err != nil {
				t.Fatal(err)
			}
			position := int64(8)
			if got, err := ctx.SeekFileNumber(96+i, &position); err != nil || got != 8 {
				t.Fatalf("SeekFileNumber(8) = %d, %v; want 8", got, err)
			}
			if got, err := ctx.LOF(96 + i); err != nil || got != 8 {
				t.Fatalf("LOF after Seek = %d, %v; want 8", got, err)
			}
			if got, err := ctx.EOF(96 + i); err != nil || got {
				t.Fatalf("EOF at newly extended byte position = %v, %v; want false", got, err)
			}
		})
	}
}

func TestSeekPastEOFDoesNotExtendReadOnlyByteModeFile(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "seek-input-readonly.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("abc")}
	if err := ctx.OpenFileNumber(98, path, VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	position := int64(8)
	if got, err := ctx.SeekFileNumber(98, &position); err != nil || got != 8 {
		t.Fatalf("SeekFileNumber(8) = %d, %v; want 8", got, err)
	}
	if got, err := ctx.LOF(98); err != nil || got != 3 {
		t.Fatalf("LOF after read-only Seek = %d, %v; want unchanged 3", got, err)
	}
	if got, err := ctx.EOF(98); err != nil || !got {
		t.Fatalf("EOF beyond read-only file = %v, %v; want true", got, err)
	}
}


type failingVBAStreamResizer struct {
	*memoryVBAStream
	err error
}

func (s *failingVBAStreamResizer) Truncate(int64) error { return s.err }

type noResizeVBAStream struct{ VBAFileStream }

type noOpVBAStreamResizer struct{ *memoryVBAStream }

func (s *noOpVBAStreamResizer) Truncate(int64) error { return nil }

func TestSeekPastEOFRespectsModeAccessMatrix(t *testing.T) {
	tests := []struct {
		name       string
		mode       VBAFileMode
		access     VBAFileAccess
		recordLen  int64
		wantSize   int64
	}{
		{name: "Append ReadWrite", mode: VBAFileAppend, access: VBAFileReadWrite, wantSize: 5},
		{name: "Append Write", mode: VBAFileAppend, access: VBAFileWrite, wantSize: 5},
		{name: "Binary Read", mode: VBAFileBinary, access: VBAFileRead, wantSize: 2},
		{name: "Binary ReadWrite", mode: VBAFileBinary, access: VBAFileReadWrite, wantSize: 5},
		{name: "Binary Write", mode: VBAFileBinary, access: VBAFileWrite, wantSize: 5},
		{name: "Input Read", mode: VBAFileInput, access: VBAFileRead, wantSize: 2},
		{name: "Output Write", mode: VBAFileOutput, access: VBAFileWrite, wantSize: 5},
		{name: "Random Read", mode: VBAFileRandom, access: VBAFileRead, recordLen: 2, wantSize: 2},
		{name: "Random ReadWrite", mode: VBAFileRandom, access: VBAFileReadWrite, recordLen: 2, wantSize: 10},
		{name: "Random Write", mode: VBAFileRandom, access: VBAFileWrite, recordLen: 2, wantSize: 10},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := fmt.Sprintf("seek-access-matrix-%d.dat", i)
			fs.files[path] = &memoryVBAStream{data: []byte("ab")}
			number := 100 + i
			if err := ctx.OpenFileNumber(number, path, tt.mode, tt.access); err != nil {
				t.Fatal(err)
			}
			if tt.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(number, tt.recordLen); err != nil {
					t.Fatal(err)
				}
			}
			position := int64(5)
			if got, err := ctx.SeekFileNumber(number, &position); err != nil || got != 5 {
				t.Fatalf("SeekFileNumber(5) = %d, %v; want 5", got, err)
			}
			if got, err := ctx.LOF(number); err != nil || got != tt.wantSize {
				t.Fatalf("LOF = %d, %v; want %d", got, err, tt.wantSize)
			}
		})
	}
}

func TestSeekPastEOFPropagatesProviderResizeFailureWithoutMovingCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "seek-resize-failure.dat"
	stream := &memoryVBAStream{data: []byte("abc"), pos: 1}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(120, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	resizeErr := errors.New("provider resize failed")
	ctx.openFiles[120].stream = &failingVBAStreamResizer{memoryVBAStream: stream, err: resizeErr}

	position := int64(8)
	if _, err := ctx.SeekFileNumber(120, &position); !errors.Is(err, resizeErr) {
		t.Fatalf("SeekFileNumber error = %v; want wrapped resize error", err)
	}
	if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 1 {
		t.Fatalf("cursor after resize failure = %d, %v; want unchanged 1", got, err)
	}
	if got, err := ctx.LOF(120); err != nil || got != 3 {
		t.Fatalf("LOF after resize failure = %d, %v; want unchanged 3", got, err)
	}
}

// TestRandomSeekPastEOFPropagatesProviderResizeFailureWithoutMovingCursor
// verifies that Random record-to-byte conversion does not commit the cursor or
// file extension when the host provider rejects the required resize.
func TestRandomSeekPastEOFPropagatesProviderResizeFailureWithoutMovingCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-resize-failure.dat"
	stream := &memoryVBAStream{data: []byte("ABCDEF"), pos: 2}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(179, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(179, 4); err != nil {
		t.Fatal(err)
	}
	resizeErr := errors.New("random provider resize failed")
	ctx.openFiles[179].stream = &failingVBAStreamResizer{memoryVBAStream: stream, err: resizeErr}

	if got, err := ctx.SeekFileRecord(179, 3); !errors.Is(err, resizeErr) {
		t.Fatalf("SeekFileRecord(3) error = %v; want wrapped resize error (position %d)", err, got)
	}
	if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 2 {
		t.Fatalf("cursor after Random resize failure = %d, %v; want unchanged 2", got, err)
	}
	if got, err := ctx.LOF(179); err != nil || got != 6 {
		t.Fatalf("LOF after Random resize failure = %d, %v; want unchanged 6", got, err)
	}
	if got, err := ctx.EOF(179); err != nil || got {
		t.Fatalf("EOF after Random resize failure = %v, %v; want false at original cursor", got, err)
	}
}

func TestSeekPastEOFRejectsWritableProviderWithoutResizeCapability(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "seek-no-resize-capability.dat"
	stream := &memoryVBAStream{data: []byte("abc"), pos: 1}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(121, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	ctx.openFiles[121].stream = noResizeVBAStream{VBAFileStream: stream}
	position := int64(8)
	if _, err := ctx.SeekFileNumber(121, &position); err == nil || !strings.Contains(err.Error(), "cannot extend") {
		t.Fatalf("SeekFileNumber error = %v; want missing-resizer error", err)
	}
	if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 1 {
		t.Fatalf("cursor after unsupported resize = %d, %v; want unchanged 1", got, err)
	}
}


func TestSeekPastEOFRejectsProviderThatDoesNotActuallyExtend(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "seek-noop-resize.dat"
	stream := &memoryVBAStream{data: []byte("abc"), pos: 1}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(122, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	ctx.openFiles[122].stream = &noOpVBAStreamResizer{memoryVBAStream: stream}
	position := int64(8)
	if _, err := ctx.SeekFileNumber(122, &position); err == nil || !strings.Contains(err.Error(), "reported successful resize") {
		t.Fatalf("SeekFileNumber error = %v; want verified-size mismatch", err)
	}
	if got, err := stream.Seek(0, io.SeekCurrent); err != nil || got != 1 {
		t.Fatalf("cursor after no-op resize = %d, %v; want unchanged 1", got, err)
	}
	if got, err := ctx.LOF(122); err != nil || got != 3 {
		t.Fatalf("LOF after no-op resize = %d, %v; want unchanged 3", got, err)
	}
}


func TestVBAPrintSpcModuloAndTabAtCurrentColumn(t *testing.T) {
	t.Run("Spc applies modulo before line wrapping", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.OpenFileNumber(121, "spc-modulo.txt", VBAFileOutput, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetFileWidthNumber(121, 4); err != nil {
			t.Fatal(err)
		}
		if err := ctx.WritePrintSpacesFileNumber(121, 5); err != nil {
			t.Fatal(err)
		}
		if got, want := string(fs.files["spc-modulo.txt"].data), " "; got != want {
			t.Fatalf("Spc(5) with Width 4 = %q, want %q", got, want)
		}
		if got := ctx.openFiles[121].lineColumn; got != 1 {
			t.Fatalf("line column after Spc(5) = %d, want 1", got)
		}
		if err := ctx.CloseAllFiles(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Tab at current column starts a new line", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.OpenFileNumber(122, "tab-current-column.txt", VBAFileOutput, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.WriteLineFileNumber(122, "abc", false); err != nil {
			t.Fatal(err)
		}
		if err := ctx.PositionPrintFileNumber(122, 4); err != nil {
			t.Fatal(err)
		}
		if got, want := string(fs.files["tab-current-column.txt"].data), "abc\r\n   "; got != want {
			t.Fatalf("Tab(4) at current column = %q, want %q", got, want)
		}
		if got := ctx.openFiles[122].lineColumn; got != 3 {
			t.Fatalf("line column after Tab(4) = %d, want 3", got)
		}
		if err := ctx.CloseAllFiles(); err != nil {
			t.Fatal(err)
		}
	})
}


func TestFormatPrintFileValueMSVBAL30TypeMatrix(t *testing.T) {
	date := runtime.Date(time.Date(2026, time.December, 18, 0, 0, 0, 0, time.UTC))
	dateText, err := runtime.CStr(date)
	if err != nil {
		t.Fatal(err)
	}
	wantDate, err := dateText.Text()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		in   runtime.Variant
		want string
		emit bool
	}{
		{name: "Boolean true", in: runtime.Boolean(true), want: "True", emit: true},
		{name: "Boolean false", in: runtime.Boolean(false), want: "False", emit: true},
		{name: "Empty", in: runtime.Empty(), want: "", emit: false},
		{name: "Null", in: runtime.Null(), want: "Null", emit: true},
		{name: "Error", in: runtime.ErrorValue(5), want: "Error 5", emit: true},
		{name: "numeric Double", in: runtime.Double(12.5), want: " 12.5 ", emit: true},
		{name: "String", in: runtime.String("value"), want: "value", emit: true},
		{name: "Date", in: date, want: wantDate, emit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, emit, err := formatPrintFileValue(tt.in)
			if err != nil {
				t.Fatalf("formatPrintFileValue() error = %v", err)
			}
			if got != tt.want || emit != tt.emit {
				t.Fatalf("formatPrintFileValue() = (%q, %t), want (%q, %t)", got, emit, tt.want, tt.emit)
			}
		})
	}
}


func TestFileLenReturnsPreOpenSizeForTruncatedOpenFile(t *testing.T) {
	ctx, fs := newFileIOContext()
	const original = "existing file contents"
	fs.files["input.txt"] = &memoryVBAStream{data: []byte(original)}
	fs.entries["input.txt"] = VBAFileInfo{Size: int64(len(original))}

	executeFileSource(t, ctx, `Open "input.txt" For Output As #41`)
	if got := len(fs.files["input.txt"].data); got != 0 {
		t.Fatalf("Output open left %d bytes, want truncation to zero", got)
	}

	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, `FileLen("input.txt")`))
	if err != nil {
		t.Fatalf("FileLen on open file: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != int64(len(original)) {
		t.Fatalf("FileLen on open file = %d, %v; want pre-open size %d", got, err, len(original))
	}

	length, err := ctx.LOF(41)
	if err != nil || length != 0 {
		t.Fatalf("LOF on truncated open file = %d, %v; want current size 0", length, err)
	}
	if err := ctx.CloseFileNumber(41); err != nil {
		t.Fatalf("close file: %v", err)
	}
}


// failingVBAFileRangeLocker injects provider errors without changing the
// underlying lock set, allowing the interpreter's bookkeeping to be checked.
type failingVBAFileRangeLocker struct {
	VBAFileStream
	lockErr      error
	unlockErr    error
	unlockAllErr error
}

func (s failingVBAFileRangeLocker) LockFileRange(int64, int64) error {
	return s.lockErr
}

func (s failingVBAFileRangeLocker) UnlockFileRange(int64, int64) error {
	return s.unlockErr
}

func (s failingVBAFileRangeLocker) UnlockAllFileRanges() error {
	return s.unlockAllErr
}

func TestLockUnlockProviderFailuresPreserveBookkeeping(t *testing.T) {
	t.Run("Lock failure is retryable and does not publish a lock", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "lock-provider-failure.dat"
		fs.files[path] = &memoryVBAStream{}
		if err := ctx.OpenFileNumber(171, path, VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[171]
		providerErr := errors.New("provider rejected Lock")
		base := file.stream
		file.stream = failingVBAFileRangeLocker{VBAFileStream: base, lockErr: providerErr}

		start, end := int64(2), int64(5)
		if err := ctx.LockFileNumber(171, &start, &end); !errors.Is(err, providerErr) {
			t.Fatalf("Lock error = %v, want provider error", err)
		}
		if len(file.locked) != 0 {
			t.Fatalf("failed Lock published bookkeeping: %#v", file.locked)
		}
		if len(fs.files[path].locks) != 0 {
			t.Fatalf("failed Lock changed provider lock set: %#v", fs.files[path].locks)
		}

		file.stream = base
		if err := ctx.LockFileNumber(171, &start, &end); err != nil {
			t.Fatalf("retry Lock after provider recovery: %v", err)
		}
		if len(file.locked) != 1 || len(fs.files[path].locks) != 1 {
			t.Fatalf("retry Lock state: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
	})

	t.Run("single-range Unlock failure retains bookkeeping and is retryable", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "unlock-provider-failure.dat"
		fs.files[path] = &memoryVBAStream{}
		if err := ctx.OpenFileNumber(172, path, VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		start, end := int64(3), int64(7)
		if err := ctx.LockFileNumber(172, &start, &end); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[172]
		base := file.stream
		providerErr := errors.New("provider rejected Unlock")
		file.stream = failingVBAFileRangeLocker{VBAFileStream: base, unlockErr: providerErr}

		if err := ctx.UnlockFileNumber(172, &start, &end); !errors.Is(err, providerErr) {
			t.Fatalf("Unlock error = %v, want provider error", err)
		}
		key := vbaFileRange{start: start, end: end}
		if _, exists := file.locked[key]; !exists {
			t.Fatalf("failed Unlock removed bookkeeping for %#v", key)
		}
		if len(fs.files[path].locks) != 1 {
			t.Fatalf("failed Unlock changed provider lock set: %#v", fs.files[path].locks)
		}

		file.stream = base
		if err := ctx.UnlockFileNumber(172, &start, &end); err != nil {
			t.Fatalf("retry Unlock after provider recovery: %v", err)
		}
		if len(file.locked) != 0 || len(fs.files[path].locks) != 0 {
			t.Fatalf("retry Unlock left locks: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
	})

	t.Run("Unlock all failure retains every lock", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "unlock-all-provider-failure.dat"
		fs.files[path] = &memoryVBAStream{}
		if err := ctx.OpenFileNumber(173, path, VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		firstStart, firstEnd := int64(1), int64(2)
		secondStart, secondEnd := int64(8), int64(10)
		if err := ctx.LockFileNumber(173, &firstStart, &firstEnd); err != nil {
			t.Fatal(err)
		}
		if err := ctx.LockFileNumber(173, &secondStart, &secondEnd); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[173]
		base := file.stream
		providerErr := errors.New("provider rejected UnlockAll")
		file.stream = failingVBAFileRangeLocker{VBAFileStream: base, unlockAllErr: providerErr}

		if err := ctx.UnlockFileNumber(173, nil, nil); !errors.Is(err, providerErr) {
			t.Fatalf("Unlock all error = %v, want provider error", err)
		}
		if len(file.locked) != 2 || len(fs.files[path].locks) != 2 {
			t.Fatalf("failed Unlock all lost locks: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}

		file.stream = base
		if err := ctx.UnlockFileNumber(173, nil, nil); err != nil {
			t.Fatalf("retry Unlock all after provider recovery: %v", err)
		}
		if len(file.locked) != 0 || len(fs.files[path].locks) != 0 {
			t.Fatalf("retry Unlock all left locks: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
	})
}


// failOnceCloseVBAFileStream models a provider whose first Close fails without
// releasing the underlying stream or its locks, but whose retry succeeds.
type failOnceCloseVBAFileStream struct {
	VBAFileStream
	closeErr error
	failed bool
}

func (s *failOnceCloseVBAFileStream) Close() error {
	if !s.failed {
		s.failed = true
		return s.closeErr
	}
	return s.VBAFileStream.Close()
}

// TestCloseFailureRetainsFileAndLockStateForRetry verifies that failed Close
// leaves the file number and lock bookkeeping intact, while a successful retry
// releases provider locks and unregisters the file number.
func TestCloseFailureRetainsFileAndLockStateForRetry(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "close-failure-retains-locks.dat"
	fs.files[path] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(174, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	start, end := int64(2), int64(6)
	if err := ctx.LockFileNumber(174, &start, &end); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[174]
	providerErr := errors.New("provider close failed before releasing locks")
	stream := &failOnceCloseVBAFileStream{VBAFileStream: file.stream, closeErr: providerErr}
	file.stream = stream

	if err := ctx.CloseFileNumber(174); !errors.Is(err, providerErr) {
		t.Fatalf("first Close = %v, want provider error", err)
	}
	if ctx.openFiles[174] != file {
		t.Fatal("failed Close must retain the registered file handle")
	}
	key := vbaFileRange{start: start, end: end}
	if _, exists := file.locked[key]; !exists {
		t.Fatalf("failed Close lost lock bookkeeping for %#v", key)
	}
	if len(fs.files[path].locks) != 1 {
		t.Fatalf("failed Close released provider lock unexpectedly: %#v", fs.files[path].locks)
	}

	if err := ctx.CloseFileNumber(174); err != nil {
		t.Fatalf("retry Close after provider recovery: %v", err)
	}
	if ctx.openFiles[174] != nil {
		t.Fatal("successful Close retry must unregister the file number")
	}
	if len(fs.files[path].locks) != 0 {
		t.Fatalf("successful Close retry did not release provider locks: %#v", fs.files[path].locks)
	}
	if !fs.files[path].closed {
		t.Fatal("successful Close retry did not close the provider stream")
	}
}


// TestCloseAllFilesRetriesFailedCloseWithoutLosingLocks verifies that a bulk
// close attempts every handle, retains a failed handle and its provider locks,
// and can complete that handle on a later CloseAllFiles call.
func TestCloseAllFilesRetriesFailedCloseWithoutLosingLocks(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "close-all-retry-retains-locks.dat"
	fs.files[path] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(174, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(175, "close-all-retry-peer.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	start, end := int64(4), int64(9)
	if err := ctx.LockFileNumber(174, &start, &end); err != nil {
		t.Fatal(err)
	}

	file := ctx.openFiles[174]
	providerErr := errors.New("bulk close provider failure")
	file.stream = &failOnceCloseVBAFileStream{VBAFileStream: file.stream, closeErr: providerErr}

	if err := ctx.CloseAllFiles(); !errors.Is(err, providerErr) {
		t.Fatalf("first CloseAllFiles = %v, want provider error", err)
	}
	if ctx.openFiles[174] != file {
		t.Fatal("failed bulk close must retain the failed file number")
	}
	if ctx.openFiles[175] != nil {
		t.Fatal("bulk close must continue and close unaffected handles")
	}
	key := vbaFileRange{start: start, end: end}
	if _, exists := file.locked[key]; !exists {
		t.Fatalf("failed bulk close lost lock bookkeeping for %#v", key)
	}
	if len(fs.files[path].locks) != 1 {
		t.Fatalf("failed bulk close released provider lock: %#v", fs.files[path].locks)
	}

	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("retry CloseAllFiles: %v", err)
	}
	if ctx.openFiles[174] != nil {
		t.Fatal("successful bulk-close retry must unregister the file number")
	}
	if len(fs.files[path].locks) != 0 {
		t.Fatalf("successful bulk-close retry left provider locks: %#v", fs.files[path].locks)
	}
	if !fs.files[path].closed {
		t.Fatal("successful bulk-close retry did not close the provider stream")
	}
}


func TestCloseAllFilesJoinsEveryProviderCloseFailure(t *testing.T) {
	ctx, base := newFileIOContext()
	var order []int
	ctx.SetFileSystem(&closeTrackingFileSystem{
		memoryIOFileSystem: base,
		order: &order,
		fail: map[string]bool{"first": true, "second": true},
	})
	if err := ctx.OpenFileNumber(10, "second", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(2, "first", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}

	err := ctx.CloseAllFiles()
	if err == nil {
		t.Fatal("expected joined provider close failures")
	}
	if got := strings.Count(err.Error(), "provider close failure"); got != 2 {
		t.Fatalf("joined error contains %d provider failures, want 2: %v", got, err)
	}
	if len(order) != 2 || order[0] != 2 || order[1] != 10 {
		t.Fatalf("close order = %v, want [2 10]", order)
	}
	if ctx.openFiles[2] == nil || ctx.openFiles[10] == nil {
		t.Fatalf("both failed handles must remain registered: %#v", ctx.openFiles)
	}
}


// TestUnlockAllFailureAndRetryPreserveLastGetEOF verifies that neither a
// rejected UnlockAll nor its later successful retry replaces the EOF result
// from the most recent incomplete Get.
func TestUnlockAllFailureAndRetryPreserveLastGetEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "unlock-all-preserves-last-get-eof.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{0x11}}
	if err := ctx.OpenFileNumber(176, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(176, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileRecord(176, 1); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
	}
	if eof, err := ctx.EOF(176); err != nil || !eof {
		t.Fatalf("EOF after incomplete Get = %v, %v; want true", eof, err)
	}

	start1, end1 := int64(1), int64(2)
	start2, end2 := int64(5), int64(8)
	if err := ctx.LockFileNumber(176, &start1, &end1); err != nil {
		t.Fatal(err)
	}
	if err := ctx.LockFileNumber(176, &start2, &end2); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[176]
	base := file.stream
	providerErr := errors.New("provider rejected UnlockAll")
	file.stream = failingVBAFileRangeLocker{VBAFileStream: base, unlockAllErr: providerErr}

	if err := ctx.UnlockFileNumber(176, nil, nil); !errors.Is(err, providerErr) {
		t.Fatalf("failed UnlockAll = %v, want provider error", err)
	}
	if len(file.locked) != 2 || len(fs.files[path].locks) != 2 {
		t.Fatalf("failed UnlockAll changed lock state: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
	}
	if eof, err := ctx.EOF(176); err != nil || !eof {
		t.Fatalf("EOF after failed UnlockAll = %v, %v; want true", eof, err)
	}

	file.stream = base
	if err := ctx.UnlockFileNumber(176, nil, nil); err != nil {
		t.Fatalf("retry UnlockAll: %v", err)
	}
	if len(file.locked) != 0 || len(fs.files[path].locks) != 0 {
		t.Fatalf("successful UnlockAll left locks: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
	}
	if eof, err := ctx.EOF(176); err != nil || !eof {
		t.Fatalf("EOF after successful UnlockAll retry = %v, %v; want last-Get state true", eof, err)
	}
}


// TestSequentialFileLocksAlwaysUseWholeFileRange verifies that Input, Output,
// and Append ignore record/byte range arguments and lock the entire file.
// The provider contract represents the whole-file lock as the pair (0, 0).
func TestSequentialFileLocksAlwaysUseWholeFileRange(t *testing.T) {
	tests := []struct {
		name   string
		mode   VBAFileMode
		access VBAFileAccess
	}{
		{name: "Input", mode: VBAFileInput, access: VBAFileRead},
		{name: "Output", mode: VBAFileOutput, access: VBAFileWrite},
		{name: "Append", mode: VBAFileAppend, access: VBAFileWrite},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "sequential-whole-file-lock-" + strings.ToLower(test.name) + ".dat"
			if test.mode == VBAFileInput {
				fs.files[path] = &memoryVBAStream{data: []byte("input")}
			}
			if err := ctx.OpenFileNumber(177, path, test.mode, test.access); err != nil {
				t.Fatal(err)
			}
			stream := fs.files[path]
			start, end := int64(2), int64(5)
			if err := ctx.LockFileNumber(177, &start, &end); err != nil {
				t.Fatalf("Lock with range arguments: %v", err)
			}
			wholeFile := vbaFileRange{}
			if len(stream.locks) != 1 {
				t.Fatalf("provider locks = %#v, want exactly one whole-file lock", stream.locks)
			}
			if _, exists := stream.locks[wholeFile]; !exists {
				t.Fatalf("provider lock = %#v, want whole-file key (0, 0)", stream.locks)
			}
			if len(ctx.openFiles[177].locked) != 1 {
				t.Fatalf("interpreter lock bookkeeping = %#v, want one whole-file lock", ctx.openFiles[177].locked)
			}
			if _, exists := ctx.openFiles[177].locked[wholeFile]; !exists {
				t.Fatalf("interpreter bookkeeping = %#v, want whole-file key (0, 0)", ctx.openFiles[177].locked)
			}

			// Sequential modes still address the same whole-file lock even if
			// Unlock is written with different valid range expressions.
			unlockStart, unlockEnd := int64(9), int64(12)
			if err := ctx.UnlockFileNumber(177, &unlockStart, &unlockEnd); err != nil {
				t.Fatalf("Unlock whole-file lock: %v", err)
			}
			if len(stream.locks) != 0 || len(ctx.openFiles[177].locked) != 0 {
				t.Fatalf("whole-file lock remains after Unlock: provider=%#v bookkeeping=%#v", stream.locks, ctx.openFiles[177].locked)
			}
			if err := ctx.CloseFileNumber(177); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// overlapRejectingVBAFileRangeLocker models a host whose locking mechanism
// rejects overlapping ranges. MS-VBAL leaves the concrete lock mechanism and
// applicability implementation-defined, so the interpreter must preserve
// provider authority rather than hard-code one overlap policy.
type overlapRejectingVBAFileRangeLocker struct {
	VBAFileStream
	ranges map[vbaFileRange]struct{}
}

func (s *overlapRejectingVBAFileRangeLocker) LockFileRange(start, end int64) error {
	requested := vbaFileRange{start: start, end: end}
	for existing := range s.ranges {
		if requested.start <= existing.end && existing.start <= requested.end {
			return fmt.Errorf("provider lock conflict: requested %d..%d overlaps %d..%d", start, end, existing.start, existing.end)
		}
	}
	if err := s.VBAFileStream.(VBAFileRangeLocking).LockFileRange(start, end); err != nil {
		return err
	}
	s.ranges[requested] = struct{}{}
	return nil
}

func (s *overlapRejectingVBAFileRangeLocker) UnlockFileRange(start, end int64) error {
	key := vbaFileRange{start: start, end: end}
	if err := s.VBAFileStream.(VBAFileRangeLocking).UnlockFileRange(start, end); err != nil {
		return err
	}
	delete(s.ranges, key)
	return nil
}

func (s *overlapRejectingVBAFileRangeLocker) UnlockAllFileRanges() error {
	if err := s.VBAFileStream.(VBAFileRangeLocking).UnlockAllFileRanges(); err != nil {
		return err
	}
	clear(s.ranges)
	return nil
}

// TestOverlappingLockRangesDeferConflictPolicyToProvider verifies that
// overlapping-range rejection is supplied by the host provider, while a
// rejected request leaves the interpreter's successful lock bookkeeping intact.
func TestOverlappingLockRangesDeferConflictPolicyToProvider(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "provider-overlap-policy.dat"
	fs.files[path] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(178, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[178]
	base := file.stream
	provider := &overlapRejectingVBAFileRangeLocker{
		VBAFileStream: base,
		ranges:        make(map[vbaFileRange]struct{}),
	}
	file.stream = provider

	firstStart, firstEnd := int64(2), int64(5)
	if err := ctx.LockFileNumber(178, &firstStart, &firstEnd); err != nil {
		t.Fatalf("first Lock: %v", err)
	}
	overlapStart, overlapEnd := int64(5), int64(8)
	if err := ctx.LockFileNumber(178, &overlapStart, &overlapEnd); err == nil {
		t.Fatal("overlapping Lock should be rejected by this provider")
	}
	first := vbaFileRange{start: firstStart, end: firstEnd}
	if len(file.locked) != 1 {
		t.Fatalf("rejected overlapping Lock changed interpreter bookkeeping: %#v", file.locked)
	}
	if _, exists := file.locked[first]; !exists {
		t.Fatalf("rejected overlapping Lock lost the first range: %#v", file.locked)
	}
	if len(provider.ranges) != 1 || len(fs.files[path].locks) != 1 {
		t.Fatalf("provider state after conflict: wrapper=%#v underlying=%#v", provider.ranges, fs.files[path].locks)
	}

	disjointStart, disjointEnd := int64(6), int64(9)
	if err := ctx.LockFileNumber(178, &disjointStart, &disjointEnd); err != nil {
		t.Fatalf("disjoint second Lock should be accepted: %v", err)
	}
	if len(file.locked) != 2 || len(provider.ranges) != 2 || len(fs.files[path].locks) != 2 {
		t.Fatalf("disjoint Lock state: interpreter=%#v provider=%#v underlying=%#v", file.locked, provider.ranges, fs.files[path].locks)
	}
	if err := ctx.UnlockFileNumber(178, &firstStart, &firstEnd); err != nil {
		t.Fatalf("Unlock first range: %v", err)
	}
	if err := ctx.UnlockFileNumber(178, &disjointStart, &disjointEnd); err != nil {
		t.Fatalf("Unlock disjoint range: %v", err)
	}
	if len(file.locked) != 0 || len(provider.ranges) != 0 || len(fs.files[path].locks) != 0 {
		t.Fatalf("locks remain after exact Unlock: interpreter=%#v provider=%#v underlying=%#v", file.locked, provider.ranges, fs.files[path].locks)
	}
	if err := ctx.CloseFileNumber(178); err != nil {
		t.Fatal(err)
	}
}


// TestExplicitWholeFileLockInBinaryAndRandomModes covers the omitted-range
// Lock/Unlock form through parsed VBA statements, independently of sequential
// mode normalization and of single-record/single-byte range handling.
func TestExplicitWholeFileLockInBinaryAndRandomModes(t *testing.T) {
	tests := []struct {
		name string
		open string
	}{
		{name: "Binary", open: `Open "whole-binary.dat" For Binary As #179`},
		{name: "Random", open: `Open "whole-random.dat" For Random As #179 Len = 8`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			executeFileSource(t, ctx, test.open+`
Lock #179
`)
			path := "whole-" + strings.ToLower(test.name) + ".dat"
			stream := fs.files[path]
			whole := vbaFileRange{}
			if len(stream.locks) != 1 {
				t.Fatalf("provider locks = %#v, want one whole-file lock", stream.locks)
			}
			if _, exists := stream.locks[whole]; !exists {
				t.Fatalf("provider locks = %#v, want whole-file key (0, 0)", stream.locks)
			}
			if len(ctx.openFiles[179].locked) != 1 {
				t.Fatalf("interpreter locks = %#v, want one whole-file lock", ctx.openFiles[179].locked)
			}
			if _, exists := ctx.openFiles[179].locked[whole]; !exists {
				t.Fatalf("interpreter locks = %#v, want whole-file key (0, 0)", ctx.openFiles[179].locked)
			}

			executeFileSource(t, ctx, "Unlock #179")
			if len(stream.locks) != 0 || len(ctx.openFiles[179].locked) != 0 {
				t.Fatalf("whole-file Unlock left locks: provider=%#v interpreter=%#v", stream.locks, ctx.openFiles[179].locked)
			}
			if err := ctx.CloseFileNumber(179); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestLockRangeArgumentsPreserveVBARecordAndByteUnits verifies that a single
// range expression means one record/byte and that an inclusive range is passed
// through without an off-by-one conversion. Random uses record numbers;
// Binary uses byte positions.
func TestLockRangeArgumentsPreserveVBARecordAndByteUnits(t *testing.T) {
	tests := []struct {
		name string
		open string
		path string
	}{
		{name: "Random records", open: `Open "lock-random-units.dat" For Random As #180 Len = 16`, path: "lock-random-units.dat"},
		{name: "Binary bytes", open: `Open "lock-binary-units.dat" For Binary As #180`, path: "lock-binary-units.dat"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			executeFileSource(t, ctx, test.open+`
Lock #180, 3
Lock #180, 5 To 9
`)
			want := []vbaFileRange{{start: 3, end: 3}, {start: 5, end: 9}}
			provider := fs.files[test.path].locks
			bookkeeping := ctx.openFiles[180].locked
			if len(provider) != len(want) || len(bookkeeping) != len(want) {
				t.Fatalf("lock counts: provider=%#v interpreter=%#v, want %d each", provider, bookkeeping, len(want))
			}
			for _, key := range want {
				if _, ok := provider[key]; !ok {
					t.Errorf("provider lock set %#v missing %#v", provider, key)
				}
				if _, ok := bookkeeping[key]; !ok {
					t.Errorf("interpreter lock set %#v missing %#v", bookkeeping, key)
				}
			}

			executeFileSource(t, ctx, `Unlock #180, 3
Unlock #180, 5 To 9
`)
			if len(provider) != 0 || len(bookkeeping) != 0 {
				t.Fatalf("Unlock left locks: provider=%#v interpreter=%#v", provider, bookkeeping)
			}
			if err := ctx.CloseFileNumber(180); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestLockUnlockRangeArgumentsUseVBALongCoercion verifies MS-VBAL's
// Let-coercion of range expressions to Long, including banker's rounding and
// overflow/positive-position validation before any lock state is published.
func TestLockUnlockRangeArgumentsUseVBALongCoercion(t *testing.T) {
	t.Run("Lock rounds scalar range expressions using CLng", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		executeFileSource(t, ctx, `Open "lock-long-rounding.dat" For Binary As #181
Lock #181, 2.5 To 4.5`)
		want := vbaFileRange{start: 2, end: 4}
		if _, ok := fs.files["lock-long-rounding.dat"].locks[want]; !ok {
			t.Fatalf("Lock range = %#v, want banker-rounded Long range %#v", fs.files["lock-long-rounding.dat"].locks, want)
		}
		if _, ok := ctx.openFiles[181].locked[want]; !ok {
			t.Fatalf("interpreter bookkeeping = %#v, want %#v", ctx.openFiles[181].locked, want)
		}
		if err := ctx.CloseFileNumber(181); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Unlock applies the same Long coercion", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		executeFileSource(t, ctx, `Open "unlock-long-rounding.dat" For Binary As #182
Lock #182, 2
Unlock #182, 2.5`)
		if len(fs.files["unlock-long-rounding.dat"].locks) != 0 || len(ctx.openFiles[182].locked) != 0 {
			t.Fatalf("CLng-equivalent Unlock left state: provider=%#v interpreter=%#v", fs.files["unlock-long-rounding.dat"].locks, ctx.openFiles[182].locked)
		}
		if err := ctx.CloseFileNumber(182); err != nil {
			t.Fatal(err)
		}
	})

	for _, test := range []struct {
		name  string
		rangeExpr string
	}{
		{name: "zero start", rangeExpr: "0"},
		{name: "negative start", rangeExpr: "-1"},
		{name: "Long overflow start", rangeExpr: "2147483648"},
		{name: "Long overflow end", rangeExpr: "1 To 2147483648"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			source := `Open "invalid-long-range.dat" For Binary As #183
Lock #183, ` + test.rangeExpr
			if err := executeFileSourceResultForTest(ctx, source); err == nil {
				t.Fatalf("Lock range %q should fail", test.rangeExpr)
			}
			if len(ctx.openFiles[183].locked) != 0 || len(fs.files["invalid-long-range.dat"].locks) != 0 {
				t.Fatalf("rejected Long range published lock state: interpreter=%#v provider=%#v", ctx.openFiles[183].locked, fs.files["invalid-long-range.dat"].locks)
			}
			if err := ctx.CloseFileNumber(183); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// failOnceCloseFileSystem injects a single Close failure into streams opened
// through the source-level Open statement. It embeds the in-memory provider so
// its filesystem metadata behavior remains unchanged.
type failOnceCloseFileSystem struct {
	*memoryIOFileSystem
	closeErr error
}

func (fs *failOnceCloseFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	stream, err := fs.memoryIOFileSystem.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	return &failOnceCloseVBAFileStream{VBAFileStream: stream, closeErr: fs.closeErr}, nil
}

// TestVBACloseStatementCanRetryProviderFailureFromSource verifies that a
// provider Close failure is surfaced by Close # without unregistering the file
// number, and that a later source-level Close # can complete the same handle.
func TestVBACloseStatementCanRetryProviderFailureFromSource(t *testing.T) {
	ctx, baseFS := newFileIOContext()
	providerErr := errors.New("source-level Close provider failure")
	fs := &failOnceCloseFileSystem{memoryIOFileSystem: baseFS, closeErr: providerErr}
	ctx.SetFileSystem(fs)

	openAndClose, lexDiagnostics := lexer.New("Open \"close-retry.txt\" For Binary Access Read Write As #1\nClose #1").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, parseDiagnostics := parser.New(openAndClose).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(statements); !errors.Is(err, providerErr) {
		t.Fatalf("first source-level Close = %v, want provider error", err)
	}
	file := ctx.openFiles[1]
	if file == nil {
		t.Fatal("failed source-level Close must retain file number 1")
	}
	if fs.files["close-retry.txt"].closed {
		t.Fatal("failed source-level Close unexpectedly closed the provider stream")
	}

	retryTokens, lexDiagnostics := lexer.New("Close #1").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("retry lexer diagnostics: %+v", lexDiagnostics)
	}
	retryStatements, parseDiagnostics := parser.New(retryTokens).ParseStatements()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("retry parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.Execute(retryStatements); err != nil {
		t.Fatalf("retry source-level Close: %v", err)
	}
	if ctx.openFiles[1] != nil {
		t.Fatal("successful source-level Close retry must unregister file number 1")
	}
	if !fs.files["close-retry.txt"].closed {
		t.Fatal("successful source-level Close retry did not close the provider stream")
	}
}


// TestVBAUnlockAllStatementCanRetryProviderFailureFromSource verifies that a
// failed provider UnlockAll is surfaced by the VBA Unlock # statement without
// losing interpreter/provider lock state, and that the same source statement
// can complete after the provider recovers.
func TestVBAUnlockAllStatementCanRetryProviderFailureFromSource(t *testing.T) {
	ctx, fs := newFileIOContext()
	executeFileSource(t, ctx, `Open "unlock-retry.bin" For Binary Access Read Write As #1
Lock #1, 2 To 5
Lock #1, 9 To 12`)

	file := ctx.openFiles[1]
	if file == nil {
		t.Fatal("Open did not register file number 1")
	}
	base := file.stream
	providerErr := errors.New("source-level UnlockAll provider failure")
	file.stream = failingVBAFileRangeLocker{VBAFileStream: base, unlockAllErr: providerErr}

	if err := executeFileSourceResultForTest(ctx, "Unlock #1"); !errors.Is(err, providerErr) {
		t.Fatalf("first source-level Unlock # = %v, want provider error", err)
	}
	if len(file.locked) != 2 || len(fs.files["unlock-retry.bin"].locks) != 2 {
		t.Fatalf("failed source-level Unlock # lost locks: bookkeeping=%#v provider=%#v", file.locked, fs.files["unlock-retry.bin"].locks)
	}

	file.stream = base
	executeFileSource(t, ctx, "Unlock #1")
	if len(file.locked) != 0 || len(fs.files["unlock-retry.bin"].locks) != 0 {
		t.Fatalf("retried source-level Unlock # left locks: bookkeeping=%#v provider=%#v", file.locked, fs.files["unlock-retry.bin"].locks)
	}
	executeFileSource(t, ctx, "Close #1")
	if ctx.openFiles[1] != nil {
		t.Fatal("Close #1 did not unregister the recovered file")
	}
}

// TestVBALockAndUnlockRangeStatementsRetryProviderFailures verifies that
// the VBA statement path preserves lock state and propagates provider errors
// for both single-range Lock and Unlock, then succeeds after recovery.
func TestVBALockAndUnlockRangeStatementsRetryProviderFailures(t *testing.T) {
	t.Run("Lock # retries after provider failure", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "source-lock-retry.dat"
		fs.files[path] = &memoryVBAStream{}
		executeFileSource(t, ctx, `Open "source-lock-retry.dat" For Binary Access Read Write As #1`)
		file := ctx.openFiles[1]
		base := file.stream
		providerErr := errors.New("source-level Lock provider failure")
		file.stream = failingVBAFileRangeLocker{VBAFileStream: base, lockErr: providerErr}
		if err := executeFileSourceResultForTest(ctx, "Lock #1, 2 To 5"); !errors.Is(err, providerErr) {
			t.Fatalf("source-level Lock # = %v, want provider error", err)
		}
		if len(file.locked) != 0 || len(fs.files[path].locks) != 0 {
			t.Fatalf("failed source-level Lock # published state: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
		file.stream = base
		executeFileSource(t, ctx, "Lock #1, 2 To 5")
		key := vbaFileRange{start: 2, end: 5}
		if len(file.locked) != 1 || len(fs.files[path].locks) != 1 {
			t.Fatalf("retried source-level Lock # state: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
		if _, ok := file.locked[key]; !ok {
			t.Fatalf("retried source-level Lock # missing range %#v", key)
		}
		executeFileSource(t, ctx, "Close #1")
	})

	t.Run("Unlock # range retries after provider failure", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "source-unlock-retry.dat"
		fs.files[path] = &memoryVBAStream{}
		executeFileSource(t, ctx, `Open "source-unlock-retry.dat" For Binary Access Read Write As #2
Lock #2, 3 To 7`)
		file := ctx.openFiles[2]
		base := file.stream
		providerErr := errors.New("source-level range Unlock provider failure")
		file.stream = failingVBAFileRangeLocker{VBAFileStream: base, unlockErr: providerErr}
		if err := executeFileSourceResultForTest(ctx, "Unlock #2, 3 To 7"); !errors.Is(err, providerErr) {
			t.Fatalf("source-level Unlock # range = %v, want provider error", err)
		}
		key := vbaFileRange{start: 3, end: 7}
		if _, ok := file.locked[key]; !ok || len(fs.files[path].locks) != 1 {
			t.Fatalf("failed source-level Unlock # lost state: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
		file.stream = base
		executeFileSource(t, ctx, "Unlock #2, 3 To 7")
		if len(file.locked) != 0 || len(fs.files[path].locks) != 0 {
			t.Fatalf("retried source-level Unlock # left state: bookkeeping=%#v provider=%#v", file.locked, fs.files[path].locks)
		}
		executeFileSource(t, ctx, "Close #2")
	})
}
