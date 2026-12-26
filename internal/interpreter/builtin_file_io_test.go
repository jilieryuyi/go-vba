package interpreter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Source: internal/interpreter/binary_file_io_test.go
func TestBinaryGetPutUsesOneBasedBytePositions(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["binary.dat"] = &memoryVBAStream{data: []byte{0x10, 0x20, 0x30, 0x40}}
	if err := ctx.OpenFileNumber(2, "binary.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	position := int64(2)
	got, err := ctx.GetFileBytes(2, &position, 2)
	if err != nil || !bytes.Equal(got, []byte{0x20, 0x30}) {
		t.Fatalf("Get = %v, %v", got, err)
	}
	if err := ctx.PutFileBytes(2, &position, []byte{0xAA, 0xBB}); err != nil {
		t.Fatal(err)
	}
	if want := []byte{0x10, 0xAA, 0xBB, 0x40}; !bytes.Equal(fs.files["binary.dat"].data, want) {
		t.Fatalf("data = %v, want %v", fs.files["binary.dat"].data, want)
	}
	if partial, err := ctx.GetFileBytes(2, nil, 8); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short read error = %v, want io.ErrUnexpectedEOF", err)
	} else {
		if !bytes.Equal(partial, []byte{0x40}) {
			t.Fatalf("partial Get bytes = %v, want [64]", partial)
		}
		if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 62 {
			t.Fatalf("short read mapped error = %#v, want VBA 62", mapped)
		}
		if position, seekErr := fs.files["binary.dat"].Seek(0, io.SeekCurrent); seekErr != nil || position != 4 {
			t.Fatalf("position after partial Get = %d, %v; want EOF position 4", position, seekErr)
		}
	}
}

func TestRandomFileRecordsAreExplicitFixedLengthBytes(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["records.dat"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(3, "records.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(3, 4); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PutFileRecord(3, 2, []byte{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PutFileRecord(3, 1, []byte{5, 6, 7, 8}); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.GetFileRecord(3, 2)
	if err != nil || !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Fatalf("record 2 = %v, %v", got, err)
	}
	if _, err := ctx.SeekFileRecord(3, 1); err != nil {
		t.Fatal(err)
	}
	if err := ctx.PutFileRecord(3, 1, []byte{1, 2, 3, 4, 5}); err == nil {
		t.Fatal("expected oversized record payload to be rejected")
	}
	if err := ctx.PutFileRecord(3, 1, []byte{9, 10}); err != nil {
		t.Fatalf("PutFileRecord short payload: %v", err)
	}
	if position, err := fs.files["records.dat"].Seek(0, io.SeekCurrent); err != nil || position != 4 {
		t.Fatalf("stream position after short Put = %d, %v; want next record boundary 4", position, err)
	}
	if want := []byte{9, 10, 7, 8, 1, 2, 3, 4}; !bytes.Equal(fs.files["records.dat"].data, want) {
		t.Fatalf("records = %v, want %v", fs.files["records.dat"].data, want)
	}
}

func TestRandomRecordAPIRejectsBinaryMode(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(4, "bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(4, 8); err == nil {
		t.Fatal("expected mode validation")
	}
}

func TestRandomLocTracksLastRecordReadOrWrittenNotSeekPosition(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["records.dat"] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
	if err := ctx.OpenFileNumber(5, "records.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(5, 4); err != nil {
		t.Fatal(err)
	}
	if got, err := ctx.Loc(5); err != nil || got != 0 {
		t.Fatalf("initial Loc = %d, %v; want 0", got, err)
	}

	position := int64(2)
	if got, err := ctx.SeekFileNumber(5, &position); err != nil || got != 2 {
		t.Fatalf("Seek #2 = %d, %v", got, err)
	}
	if got, err := ctx.Loc(5); err != nil || got != 0 {
		t.Fatalf("Loc after Seek #2 = %d, %v; want last completed record 0", got, err)
	}
	if got, err := ctx.SeekFileNumber(5, nil); err != nil || got != 2 {
		t.Fatalf("Seek() = %d, %v; want next record 2", got, err)
	}

	if _, err := ctx.GetFileRecord(5, 2); err != nil {
		t.Fatalf("Get record 2: %v", err)
	}
	if got, err := ctx.Loc(5); err != nil || got != 2 {
		t.Fatalf("Loc after Get record 2 = %d, %v; want 2", got, err)
	}

	position = 1
	if _, err := ctx.SeekFileNumber(5, &position); err != nil {
		t.Fatalf("Seek record 1: %v", err)
	}
	if got, err := ctx.Loc(5); err != nil || got != 2 {
		t.Fatalf("Loc after repositioning to record 1 = %d, %v; want last completed record 2", got, err)
	}
	if err := ctx.PutFileRecord(5, 1, []byte{9, 9, 9, 9}); err != nil {
		t.Fatalf("Put record 1: %v", err)
	}
	if got, err := ctx.Loc(5); err != nil || got != 1 {
		t.Fatalf("Loc after Put record 1 = %d, %v; want 1", got, err)
	}
	if err := ctx.CloseFileNumber(5); err != nil {
		t.Fatal(err)
	}
}

func TestSeekFileNumberRetainsOneBasedBinaryBytePositions(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(6, "binary.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	position := int64(3)
	if got, err := ctx.SeekFileNumber(6, &position); err != nil || got != 3 {
		t.Fatalf("Seek = %d, %v", got, err)
	}
	// Explicit Seek changes the provider cursor, not the last completed
	// Binary Get/Put boundary. No transfer has completed, so Loc stays zero.
	if got, err := ctx.Loc(6); err != nil || got != 0 {
		t.Fatalf("Loc = %d, %v; want last completed Get/Put position 0", got, err)
	}
}

func TestSeekStatementExecutesAgainstRandomFile(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["records.dat"] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
	if err := ctx.OpenFileNumber(7, "records.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(7, 4); err != nil {
		t.Fatal(err)
	}
	tokens, lexDiagnostics := lexer.New("Seek #7, 2").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := parser.New(tokens).ParseStatements()
	if len(diagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", diagnostics)
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("execute Seek #: %v", err)
	}
	got, err := ctx.SeekFileNumber(7, nil)
	if err != nil || got != 2 {
		t.Fatalf("current record = %d, %v; want 2", got, err)
	}
}

func TestRandomRecordOffsetEnforcesVBALongRecordNumberRange(t *testing.T) {
	if got, err := randomRecordOffset(1, 4); err != nil || got != 0 {
		t.Fatalf("first record offset = %d, %v; want 0, nil", got, err)
	}
	if got, err := randomRecordOffset(2, 4); err != nil || got != 4 {
		t.Fatalf("second record offset = %d, %v; want 4, nil", got, err)
	}
	if got, err := randomRecordOffset(math.MaxInt32, 1); err != nil || got != math.MaxInt32-1 {
		t.Fatalf("maximum VBA Long record offset = %d, %v; want %d, nil", got, err, int64(math.MaxInt32-1))
	}
	if got, err := randomRecordOffset(math.MaxInt32, math.MaxInt16); err != nil || got != (math.MaxInt32-1)*math.MaxInt16 {
		t.Fatalf("maximum record with maximum Len offset = %d, %v; want %d, nil", got, err, int64(math.MaxInt32-1)*math.MaxInt16)
	}
	for _, record := range []int64{math.MaxInt32 + 1, math.MaxInt64, 1 << 62, 0, -1} {
		if _, err := randomRecordOffset(record, 4); err == nil {
			t.Errorf("randomRecordOffset(%d, 4) succeeded; want VBA Long/positive record validation", record)
		}
	}
	if _, err := randomRecordOffset(1, 0); err == nil {
		t.Fatal("expected non-positive record length to be rejected")
	}
}

func TestRandomGetPutSeekRejectRecordNumbersOutsideVBALong(t *testing.T) {
	for _, operation := range []struct {
		name string
		run  func(*EvaluationContext, int64) error
	}{
		{
			name: "Get",
			run: func(ctx *EvaluationContext, record int64) error {
				_, err := ctx.GetFileRecord(83, record)
				return err
			},
		},
		{
			name: "Put",
			run: func(ctx *EvaluationContext, record int64) error {
				return ctx.PutFileRecord(83, record, []byte{1})
			},
		},
		{
			name: "Seek",
			run: func(ctx *EvaluationContext, record int64) error {
				_, err := ctx.SeekFileRecord(83, record)
				return err
			},
		},
	} {
		t.Run(operation.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-record-number-range.dat"
			fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3, 4}}
			if err := ctx.OpenFileNumber(83, path, VBAFileRandom, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(83, 4); err != nil {
				t.Fatal(err)
			}
			if err := operation.run(ctx, int64(math.MaxInt32)+1); err == nil || !strings.Contains(err.Error(), "VBA Long maximum") {
				t.Fatalf("%s out-of-range record error = %v; want VBA Long range error", operation.name, err)
			}
			if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 0 {
				t.Fatalf("%s changed stream position before rejecting record number: %d, %v", operation.name, position, err)
			}
			if got := fs.files[path].data; !bytes.Equal(got, []byte{1, 2, 3, 4}) {
				t.Fatalf("%s changed file contents before rejecting record number: %v", operation.name, got)
			}
		})
	}
}


func TestRandomGetShortRecordMapsToInputPastEnd(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["short-record.dat"] = &memoryVBAStream{data: []byte{1, 2, 3}}
	if err := ctx.OpenFileNumber(41, "short-record.dat", VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(41, 4); err != nil {
		t.Fatal(err)
	}
	partial, err := ctx.GetFileRecord(41, 1)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("GetFileRecord error = %v, want io.ErrUnexpectedEOF", err)
	}
	if !bytes.Equal(partial, []byte{1, 2, 3}) {
		t.Fatalf("partial GetFileRecord = %v, want [1 2 3]", partial)
	}
	if position, seekErr := fs.files["short-record.dat"].Seek(0, io.SeekCurrent); seekErr != nil || position != 3 {
		t.Fatalf("position after partial GetFileRecord = %d, %v; want EOF position 3", position, seekErr)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 62 {
		t.Fatalf("GetFileRecord mapped error = %#v, want VBA 62", mapped)
	}
}


type partialErrorVBAStream struct {
	VBAFileStream
	writeErr error
}

func (s partialErrorVBAStream) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, s.writeErr
	}
	return len(data) - 1, s.writeErr
}

type shortWriteVBAStream struct {
	VBAFileStream
}

func (s shortWriteVBAStream) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	return len(data) - 1, nil
}

type prefixWriteVBAStream struct {
	VBAFileStream
	writeErr error
}

func (s prefixWriteVBAStream) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, s.writeErr
	}
	n := len(data) - 1
	written, err := s.VBAFileStream.Write(data[:n])
	if err != nil {
		return written, err
	}
	return written, s.writeErr
}

func TestBinaryPutShortWriteRetainsVBAErrorAndOperationContext(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(42, "short-write.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[42]
	file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

	err := ctx.PutFileBytes(42, nil, []byte{1, 2, 3})
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("PutFileBytes error = %v, want wrapped io.ErrShortWrite", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Put: write 2 of 3 bytes") {
		t.Fatalf("PutFileBytes error = %v, want byte-count context", err)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("PutFileBytes mapped error = %#v, want VBA 61", mapped)
	}
}

func TestBinaryPutPartialWriteLeavesConsumedPrefixAndPosition(t *testing.T) {
	providerErr := errors.New("partial binary write")
	ctx, fs := newFileIOContext()
	fs.files["partial-prefix.bin"] = &memoryVBAStream{data: []byte{0, 0, 0, 0}}
	if err := ctx.OpenFileNumber(50, "partial-prefix.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[50]
	file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

	err := ctx.PutFileBytes(50, nil, []byte{1, 2, 3})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileBytes error = %v, want provider error", err)
	}
	if got, want := fs.files["partial-prefix.bin"].data, []byte{1, 2, 0, 0}; !bytes.Equal(got, want) {
		t.Fatalf("file bytes = %v, want %v", got, want)
	}
	if position, seekErr := fs.files["partial-prefix.bin"].Seek(0, io.SeekCurrent); seekErr != nil || position != 2 {
		t.Fatalf("position after partial Put = %d, %v; want 2", position, seekErr)
	}
	if got, locErr := ctx.Loc(50); locErr != nil || got != 2 {
		t.Fatalf("Loc after partial Binary Put = %d, %v; want last written byte position 2", got, locErr)
	}
}

func TestRandomPutPartialWriteLeavesConsumedPrefixAndPosition(t *testing.T) {
	providerErr := errors.New("partial record write")
	ctx, fs := newFileIOContext()
	fs.files["partial-prefix-record.bin"] = &memoryVBAStream{data: []byte{0, 0, 0, 0, 0, 0}}
	if err := ctx.OpenFileNumber(51, "partial-prefix-record.bin", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(51, 3); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[51]
	file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

	err := ctx.PutFileRecord(51, 2, []byte{4, 5, 6})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileRecord error = %v, want provider error", err)
	}
	if got, want := fs.files["partial-prefix-record.bin"].data, []byte{0, 0, 0, 4, 5, 0}; !bytes.Equal(got, want) {
		t.Fatalf("record bytes = %v, want %v", got, want)
	}
	if position, seekErr := fs.files["partial-prefix-record.bin"].Seek(0, io.SeekCurrent); seekErr != nil || position != 5 {
		t.Fatalf("position after partial Put = %d, %v; want 5", position, seekErr)
	}
	if got, locErr := ctx.Loc(51); locErr != nil || got != 0 {
		t.Fatalf("Random Loc after partial record Put = %d, %v; want no completed record (0)", got, locErr)
	}
}

func TestRandomPutShortWriteRetainsRecordContext(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(43, "short-record-write.bin", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(43, 3); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[43]
	file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

	err := ctx.PutFileRecord(43, 2, []byte{1, 2, 3})
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("PutFileRecord error = %v, want wrapped io.ErrShortWrite", err)
	}
	if err == nil || !strings.Contains(err.Error(), "Put: write record 2: wrote 2 of 3 bytes") {
		t.Fatalf("PutFileRecord error = %v, want record and byte-count context", err)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("PutFileRecord mapped error = %#v, want VBA 61", mapped)
	}
}


func TestBinaryGetPartialReadIncludesByteCount(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["partial-read.bin"] = &memoryVBAStream{data: []byte{0x01}}
	if err := ctx.OpenFileNumber(44, "partial-read.bin", VBAFileBinary, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.GetFileBytes(44, nil, 3)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("GetFileBytes error = %v, want io.ErrUnexpectedEOF", err)
	}
	if !strings.Contains(err.Error(), "Get: read 1 of 3 bytes") {
		t.Fatalf("GetFileBytes error = %v, want partial byte count", err)
	}
	if got, locErr := ctx.Loc(44); locErr != nil || got != 1 {
		t.Fatalf("Loc after partial Binary Get = %d, %v; want last consumed byte position 1", got, locErr)
	}
}

func TestBinaryPutPartialWritePreservesProviderErrorAndByteCount(t *testing.T) {
	providerErr := errors.New("provider write failure")
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(45, "partial-write.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[45]
	file.stream = partialErrorVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

	err := ctx.PutFileBytes(45, nil, []byte{1, 2, 3})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileBytes error = %v, want provider error", err)
	}
	if !strings.Contains(err.Error(), "Put: write 2 of 3 bytes") {
		t.Fatalf("PutFileBytes error = %v, want partial byte count", err)
	}
}

func TestRandomGetPartialReadIncludesRecordAndByteCount(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["partial-record.bin"] = &memoryVBAStream{data: []byte{1, 2}}
	if err := ctx.OpenFileNumber(46, "partial-record.bin", VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(46, 4); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.GetFileRecord(46, 1)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("GetFileRecord error = %v, want io.ErrUnexpectedEOF", err)
	}
	if !strings.Contains(err.Error(), "Get: read record 1: read 2 of 4 bytes") {
		t.Fatalf("GetFileRecord error = %v, want record and partial byte count", err)
	}
	if got, locErr := ctx.Loc(46); locErr != nil || got != 0 {
		t.Fatalf("Random Loc after partial record Get = %d, %v; want no completed record (0)", got, locErr)
	}
}

func TestRandomPutPartialWritePreservesProviderErrorAndRecordContext(t *testing.T) {
	providerErr := errors.New("provider record write failure")
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(47, "partial-record-write.bin", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(47, 3); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[47]
	file.stream = partialErrorVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

	err := ctx.PutFileRecord(47, 2, []byte{1, 2, 3})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileRecord error = %v, want provider error", err)
	}
	if !strings.Contains(err.Error(), "Put: write record 2: wrote 2 of 3 bytes") {
		t.Fatalf("PutFileRecord error = %v, want record and partial byte count", err)
	}
}


func TestWriteFileNumberShortWriteIncludesByteCountAndVBAError(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(48, "short-write.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[48]
	file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

	n, err := ctx.WriteFileNumber(48, []byte("abcd"))
	if n != 3 {
		t.Fatalf("WriteFileNumber wrote %d bytes, want 3", n)
	}
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("WriteFileNumber error = %v, want io.ErrShortWrite", err)
	}
	if !strings.Contains(err.Error(), "Write 48: wrote 3 of 4 bytes") {
		t.Fatalf("WriteFileNumber error = %v, want byte-count context", err)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
		t.Fatalf("WriteFileNumber mapped error = %#v, want VBA 61", mapped)
	}
}

func TestWriteFileNumberPartialProviderErrorPreservesCauseAndByteCount(t *testing.T) {
	providerErr := errors.New("provider sequential write failure")
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(49, "partial-write.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[49]
	file.stream = partialErrorVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

	n, err := ctx.WriteFileNumber(49, []byte("abcd"))
	if n != 3 {
		t.Fatalf("WriteFileNumber wrote %d bytes, want 3", n)
	}
	if !errors.Is(err, providerErr) {
		t.Fatalf("WriteFileNumber error = %v, want provider error", err)
	}
	if !strings.Contains(err.Error(), "Write 49: wrote 3 of 4 bytes") {
		t.Fatalf("WriteFileNumber error = %v, want byte-count context", err)
	}
}

func TestRandomRecordLengthUsesVBAIntegerRange(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(50, "record-length.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	for _, length := range []int{-1, 0, 32768} {
		if err := ctx.SetRandomRecordLength(50, length); err == nil {
			t.Errorf("SetRandomRecordLength(%d) succeeded; want VBA Integer range error", length)
		}
	}
	if err := ctx.SetRandomRecordLength(50, 32767); err != nil {
		t.Fatalf("SetRandomRecordLength(32767) = %v; want success", err)
	}
	if got := ctx.openFiles[50].recordLen; got != 32767 {
		t.Fatalf("record length = %d, want 32767", got)
	}
}

func TestPutRejectsInvalidProviderWriteCounts(t *testing.T) {
	t.Run("Binary", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(66, "invalid-binary-put-count.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[66]
		file.stream = invalidCountWriteVBAStream{VBAFileStream: file.stream, count: 4}
		err := ctx.PutFileBytes(66, nil, []byte{1, 2, 3})
		if err == nil || !strings.Contains(err.Error(), "invalid byte count 4") {
			t.Fatalf("PutFileBytes error = %v; want invalid provider count", err)
		}
	})

	t.Run("Random preserves prior state for invalid counts", func(t *testing.T) {
		for _, count := range []int{-1, 4} {
			t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := fmt.Sprintf("invalid-random-put-count-%d.dat", count)
				original := []byte("ABCDEFGH")
				fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
				if err := ctx.OpenFileNumber(67, path, VBAFileRandom, VBAFileReadWrite); err != nil {
					t.Fatal(err)
				}
				if err := ctx.SetRandomRecordLength(67, 4); err != nil {
					t.Fatal(err)
				}
				file := ctx.openFiles[67]
				file.lastLoc = 3
				file.lastGetIncomplete = true
				file.stream = invalidCountWriteVBAStream{VBAFileStream: file.stream, count: count}

				err := ctx.PutFileRecord(67, 1, []byte{1, 2, 3})
				if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("invalid byte count %d", count)) {
					t.Fatalf("PutFileRecord error = %v; want invalid provider count %d", err, count)
				}
				if got, locErr := ctx.Loc(67); locErr != nil || got != 3 {
					t.Fatalf("Loc after invalid provider count = %d, %v; want prior 3", got, locErr)
				}
				if !file.lastGetIncomplete {
					t.Fatal("invalid provider count cleared prior incomplete-Get state")
				}
				if got := fs.files[path].data; !bytes.Equal(got, original) {
					t.Fatalf("invalid provider count changed file data: %v, want %v", got, original)
				}
				if cursor, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || cursor != 0 {
					t.Fatalf("cursor after invalid provider count = %d, %v; want record start 0", cursor, seekErr)
				}
			})
		}
	})
}

func TestGetRejectsInvalidProviderReadCounts(t *testing.T) {
	t.Run("Binary", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(68, "invalid-binary-get-count.bin", VBAFileBinary, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[68]
		file.stream = invalidCountReadVBAStream{VBAFileStream: file.stream, count: 4}
		got, err := ctx.GetFileBytes(68, nil, 3)
		if err == nil || len(got) != 0 || !strings.Contains(err.Error(), "invalid byte count 4") {
			t.Fatalf("GetFileBytes = %v, %v; want invalid provider count error", got, err)
		}
	})

	t.Run("Random", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(69, "invalid-random-get-count.dat", VBAFileRandom, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(69, 4); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[69]
		file.stream = invalidCountReadVBAStream{VBAFileStream: file.stream, count: -1}
		got, err := ctx.GetFileRecord(69, 1)
		if err == nil || len(got) != 0 || !strings.Contains(err.Error(), "invalid byte count -1") {
			t.Fatalf("GetFileRecord = %v, %v; want invalid provider count error", got, err)
		}
	})
}

type failingAbsoluteSeekVBAStream struct {
	VBAFileStream
	err error
	failed bool
}

func (s *failingAbsoluteSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && !s.failed {
		s.failed = true
		position, _ := s.VBAFileStream.Seek(offset, whence)
		return position, s.err
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestRandomSeekFileRecordFailurePreservesCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-provider-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
	if err := ctx.OpenFileNumber(87, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(87, 4); err != nil {
		t.Fatal(err)
	}
	stream := fs.files[path]
	if _, err := stream.Seek(2, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[87]
	file.stream = &failingAbsoluteSeekVBAStream{VBAFileStream: file.stream, err: errInjectedSeekFailure}

	if _, err := ctx.SeekFileRecord(87, 2); !errors.Is(err, errInjectedSeekFailure) {
		t.Fatalf("SeekFileRecord error = %v; want injected provider error", err)
	}
	position, err := stream.Seek(0, io.SeekCurrent)
	if err != nil || position != 2 {
		t.Fatalf("cursor after failed SeekFileRecord = %d, %v; want unchanged position 2", position, err)
	}
	if got, err := ctx.Loc(87); err != nil || got != 0 {
		t.Fatalf("Loc after failed SeekFileRecord = %d, %v; want 0", got, err)
	}
	if got, err := ctx.SeekFileNumber(87, nil); err != nil || got != 1 {
		t.Fatalf("implicit Seek after failed SeekFileRecord = %d, %v; want 1", got, err)
	}
}

type mismatchedSeekVBAStream struct {
	VBAFileStream
}

func (s mismatchedSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	position, err := s.VBAFileStream.Seek(offset, whence)
	if err != nil {
		return position, err
	}
	if whence == io.SeekStart {
		return position + 1, nil
	}
	return position, nil
}

func TestGetPutRejectProviderAbsoluteSeekMismatch(t *testing.T) {
	t.Run("Binary Get", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(70, "mismatched-binary-get.bin", VBAFileBinary, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[70]
		file.stream = mismatchedSeekVBAStream{VBAFileStream: file.stream}
		position := int64(2)
		if _, err := ctx.GetFileBytes(70, &position, 1); err == nil || !strings.Contains(err.Error(), "invalid seek position") {
			t.Fatalf("GetFileBytes error = %v; want mismatched absolute-seek error", err)
		}
	})

	t.Run("Binary Put", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(71, "mismatched-binary-put.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[71]
		file.stream = mismatchedSeekVBAStream{VBAFileStream: file.stream}
		position := int64(2)
		if err := ctx.PutFileBytes(71, &position, []byte{0x7f}); err == nil || !strings.Contains(err.Error(), "invalid seek position") {
			t.Fatalf("PutFileBytes error = %v; want mismatched absolute-seek error", err)
		}
	})

	t.Run("Random Get and Put", func(t *testing.T) {
		for _, mode := range []struct {
			name string
			put  bool
		}{{name: "Get"}, {name: "Put", put: true}} {
			t.Run(mode.name, func(t *testing.T) {
				ctx, fs := newFileIOContext()
				access := VBAFileRead
				if mode.put {
					access = VBAFileReadWrite
				}
				// Ensure record 2 begins within the file so GetFileRecord reaches
				// absolute-seek validation instead of its beyond-EOF fast path.
				fs.files["mismatched-random.dat"] = &memoryVBAStream{data: []byte("AAAABBBB")}
				if err := ctx.OpenFileNumber(72, "mismatched-random.dat", VBAFileRandom, access); err != nil {
					t.Fatal(err)
				}
				if err := ctx.SetRandomRecordLength(72, 4); err != nil {
					t.Fatal(err)
				}
				file := ctx.openFiles[72]
				file.stream = mismatchedSeekVBAStream{VBAFileStream: file.stream}
				var err error
				if mode.put {
					err = ctx.PutFileRecord(72, 2, []byte{1})
				} else {
					_, err = ctx.GetFileRecord(72, 2)
				}
				if err == nil || !strings.Contains(err.Error(), "invalid seek position") {
					t.Fatalf("Random %s error = %v; want mismatched absolute-seek error", mode.name, err)
				}
			})
		}
	})
}



func TestRandomGetSuccessfulRecordLeavesStreamAtNextBoundary(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-cursor.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBBCCCC")}
	if err := ctx.OpenFileNumber(73, path, VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(73, 4); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[73]

	for _, test := range []struct {
		record int64
		want   string
		cursor int64
	}{
		{record: 2, want: "BBBB", cursor: 8},
		{record: 1, want: "AAAA", cursor: 4},
		{record: 3, want: "CCCC", cursor: 12},
	} {
		got, err := ctx.GetFileRecord(73, test.record)
		if err != nil || string(got) != test.want {
			t.Fatalf("Get record %d = %q, %v; want %q", test.record, got, err, test.want)
		}
		position, seekErr := file.stream.Seek(0, io.SeekCurrent)
		if seekErr != nil || position != test.cursor {
			t.Fatalf("stream position after Get record %d = %d, %v; want %d", test.record, position, seekErr, test.cursor)
		}
	}
}



func TestRandomGetPartialRecordReadLeavesCursorAtActualEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-partial-cursor.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABB")}
	if err := ctx.OpenFileNumber(74, path, VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(74, 4); err != nil {
		t.Fatal(err)
	}

	// Establish record 1 as the last successfully completed Random transfer.
	// The subsequent partial read of record 2 must not replace that Loc.
	if got, err := ctx.GetFileRecord(74, 1); err != nil || !bytes.Equal(got, []byte("AAAA")) {
		t.Fatalf("GetFileRecord record 1 = %q, %v; want AAAA", got, err)
	}

	partial, err := ctx.GetFileRecord(74, 2)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("GetFileRecord error = %v, want io.ErrUnexpectedEOF", err)
	}
	if !bytes.Equal(partial, []byte("BB")) {
		t.Fatalf("partial record = %q, want %q", partial, "BB")
	}
	position, seekErr := fs.files[path].Seek(0, io.SeekCurrent)
	if seekErr != nil || position != 6 {
		t.Fatalf("stream position after partial Get record 2 = %d, %v; want actual EOF 6", position, seekErr)
	}
	if got, err := ctx.Loc(74); err != nil || got != 1 {
		t.Fatalf("Loc after partial second-record Get = %d, %v; want last complete record 1", got, err)
	}
	if got, err := ctx.SeekFileNumber(74, nil); err != nil || got != 2 {
		t.Fatalf("Seek after partial second-record Get = %d, %v; want current record 2", got, err)
	}
}


func TestRandomPutAfterSeekBeyondEOFExtendsWithZeroFilledGap(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-sparse-extension.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{11, 0, 0, 0}}
	if err := ctx.OpenFileNumber(75, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(75, 4); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("value", runtime.Long(44), false); err != nil {
		t.Fatal(err)
	}
	executeFileSource(t, ctx, "Seek #75, 4\nPut #75,, value")
	want := []byte{
		11, 0, 0, 0,
		0, 0, 0, 0,
		0, 0, 0, 0,
		44, 0, 0, 0,
	}
	if got := fs.files[path].data; !bytes.Equal(got, want) {
		t.Fatalf("extended Random file = %v, want %v", got, want)
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 16 {
		t.Fatalf("stream position after sparse Put = %d, %v; want 16", position, err)
	}

	if _, err := ctx.GetFileRecord(75, 5); !errors.Is(err, io.EOF) {
		t.Fatalf("Get record immediately after EOF = %v, want io.EOF", err)
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 16 {
		t.Fatalf("stream position after EOF Get = %d, %v; want 16", position, err)
	}
}


func TestRandomGetPutRespectOpenAccessMode(t *testing.T) {
	t.Run("Get rejects write-only access", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(76, "random-write-only.dat", VBAFileRandom, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(76, 4); err != nil {
			t.Fatal(err)
		}
		if _, err := ctx.GetFileRecord(76, 1); !errors.Is(err, ErrBadFileMode) {
			t.Fatalf("GetFileRecord error = %v, want ErrBadFileMode", err)
		}
	})

	t.Run("Put rejects read-only access", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(77, "random-read-only.dat", VBAFileRandom, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(77, 4); err != nil {
			t.Fatal(err)
		}
		if err := ctx.PutFileRecord(77, 1, []byte{1, 2, 3, 4}); !errors.Is(err, ErrBadFileMode) {
			t.Fatalf("PutFileRecord error = %v, want ErrBadFileMode", err)
		}
	})
}


func TestSetRandomRecordLengthEnforcesProtocolBounds(t *testing.T) {
	for _, test := range []struct {
		name    string
		length  int
		wantErr bool
	}{
		{name: "zero below minimum", length: 0, wantErr: true},
		{name: "negative below minimum", length: -1, wantErr: true},
		{name: "minimum", length: 1},
		{name: "maximum signed 16-bit length", length: math.MaxInt16},
		{name: "above maximum", length: math.MaxInt16 + 1, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := ctx.OpenFileNumber(78, "record-length-boundary.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			err := ctx.SetRandomRecordLength(78, test.length)
			if test.wantErr {
				if err == nil {
					t.Fatalf("SetRandomRecordLength(%d) succeeded; want range error", test.length)
				}
				return
			}
			if err != nil {
				t.Fatalf("SetRandomRecordLength(%d): %v", test.length, err)
			}
			if got := ctx.openFiles[78].recordLen; got != int64(test.length) {
				t.Fatalf("record length = %d, want %d", got, test.length)
			}
		})
	}
}


func TestRandomGetDistinguishesRecordAtEOFFromTruncatedRecord(t *testing.T) {
	for _, test := range []struct {
		name    string
		data    []byte
		wantErr error
		wantN   int
		wantPos int64
	}{
		{name: "empty file", data: nil, wantErr: io.EOF, wantN: 0, wantPos: 0},
		{name: "record starts exactly at EOF", data: []byte{1, 2, 3, 4}, wantErr: io.EOF, wantN: 0, wantPos: 4},
		{name: "record has a truncated suffix", data: []byte{1, 2, 3, 4, 5, 6}, wantErr: io.ErrUnexpectedEOF, wantN: 2, wantPos: 6},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-eof-distinction.dat"
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), test.data...)}
			if err := ctx.OpenFileNumber(79, path, VBAFileRandom, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(79, 4); err != nil {
				t.Fatal(err)
			}

			got, err := ctx.GetFileRecord(79, 2)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("GetFileRecord error = %v, want %v", err, test.wantErr)
			}
			if len(got) != test.wantN {
				t.Fatalf("partial record length = %d, want %d (bytes %v)", len(got), test.wantN, got)
			}
			position, seekErr := fs.files[path].Seek(0, io.SeekCurrent)
			if seekErr != nil || position != test.wantPos {
				t.Fatalf("stream position = %d, %v; want %d", position, seekErr, test.wantPos)
			}
		})
	}
}


func TestBinaryAndRandomGetShareEOFErrorMapping(t *testing.T) {
	for _, test := range []struct {
		name string
		mode VBAFileMode
		read func(*EvaluationContext) error
	}{
		{
			name: "Binary",
			mode: VBAFileBinary,
			read: func(ctx *EvaluationContext) error {
				_, err := ctx.GetFileBytes(80, nil, 4)
				return err
			},
		},
		{
			name: "Random",
			mode: VBAFileRandom,
			read: func(ctx *EvaluationContext) error {
				_, err := ctx.GetFileRecord(80, 1)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, data := range [][]byte{nil, []byte{1, 2}} {
				ctx, fs := newFileIOContext()
				path := "mode-get-eof-mapping.dat"
				fs.files[path] = &memoryVBAStream{data: append([]byte(nil), data...)}
				if err := ctx.OpenFileNumber(80, path, test.mode, VBAFileRead); err != nil {
					t.Fatal(err)
				}
				if test.mode == VBAFileRandom {
					if err := ctx.SetRandomRecordLength(80, 4); err != nil {
						t.Fatal(err)
					}
				}

				err := test.read(ctx)
				wantErr := io.EOF
				if len(data) > 0 {
					wantErr = io.ErrUnexpectedEOF
				}
				if !errors.Is(err, wantErr) {
					t.Fatalf("Get error = %v, want %v", err, wantErr)
				}
				if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 62 {
					t.Fatalf("Get error %v mapped to %#v; want VBA 62", err, mapped)
				}
			}
		})
	}
}

func TestBinaryAndRandomPutShareShortWriteErrorMapping(t *testing.T) {
	for _, test := range []struct {
		name string
		mode VBAFileMode
		put  func(*EvaluationContext) error
	}{
		{
			name: "Binary",
			mode: VBAFileBinary,
			put: func(ctx *EvaluationContext) error {
				return ctx.PutFileBytes(81, nil, []byte{1, 2, 3})
			},
		},
		{
			name: "Random",
			mode: VBAFileRandom,
			put: func(ctx *EvaluationContext) error {
				return ctx.PutFileRecord(81, 1, []byte{1, 2, 3})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := ctx.OpenFileNumber(81, "mode-put-short-write.dat", test.mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if test.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(81, 4); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[81]
			file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

			err := test.put(ctx)
			if !errors.Is(err, io.ErrShortWrite) {
				t.Fatalf("Put error = %v, want io.ErrShortWrite", err)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
				t.Fatalf("Put error %v mapped to %#v; want VBA 61", err, mapped)
			}
		})
	}
}


func TestRandomPutShortPayloadPreservesRecordRemainderAcrossFileBoundaries(t *testing.T) {
	for _, test := range []struct {
		name       string
		initial    []byte
		record     int64
		payload    []byte
		want       []byte
		wantCursor int64
	}{
		{
			name:       "overwrite existing record preserves its remainder and following records",
			initial:    []byte("AAAABBBBCCCC"),
			record:     2,
			payload:    []byte{9, 10},
			want:       []byte{'A', 'A', 'A', 'A', 9, 10, 'B', 'B', 'C', 'C', 'C', 'C'},
			wantCursor: 8,
		},
		{
			name:       "write at EOF extends to full record and retains record-boundary cursor",
			initial:    []byte("AAAABBBB"),
			record:     3,
			payload:    []byte{9, 10},
			want:       []byte{'A', 'A', 'A', 'A', 'B', 'B', 'B', 'B', 9, 10, 0, 0},
			wantCursor: 12,
		},
		{
			name:       "sparse write beyond EOF leaves gap and extends to full record",
			initial:    []byte("AAAA"),
			record:     3,
			payload:    []byte{9, 10},
			want:       []byte{'A', 'A', 'A', 'A', 0, 0, 0, 0, 9, 10, 0, 0},
			wantCursor: 12,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-short-payload-boundaries.dat"
			fs.files[path] = &memoryVBAStream{data: append([]byte(nil), test.initial...)}
			if err := ctx.OpenFileNumber(82, path, VBAFileRandom, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(82, 4); err != nil {
				t.Fatal(err)
			}
			if err := ctx.PutFileRecord(82, test.record, test.payload); err != nil {
				t.Fatalf("PutFileRecord(%d): %v", test.record, err)
			}
			if got := fs.files[path].data; !bytes.Equal(got, test.want) {
				t.Fatalf("file bytes = %v, want %v", got, test.want)
			}
			position, err := fs.files[path].Seek(0, io.SeekCurrent)
			if err != nil || position != test.wantCursor {
				t.Fatalf("stream position = %d, %v; want %d", position, err, test.wantCursor)
			}
		})
	}
}


func TestRandomPutRecordLengthMismatchMatrix(t *testing.T) {
	for _, test := range []struct {
		name       string
		payload    []byte
		want       []byte
		wantErr    bool
		wantCursor int64
	}{
		{
			name:       "short payload preserves the existing remainder",
			payload:    []byte("xy"),
			want:       []byte("abcdxygh"),
			wantCursor: 8,
		},
		{
			name:       "exact payload fills the configured record",
			payload:    []byte("WXYZ"),
			want:       []byte("abcdWXYZ"),
			wantCursor: 8,
		},
		{
			name:       "overlong payload is rejected without seeking or mutation",
			payload:    []byte("12345"),
			want:       []byte("abcdefgh"),
			wantErr:    true,
			wantCursor: 2,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-record-length-mismatch.dat"
			fs.files[path] = &memoryVBAStream{data: []byte("abcdefgh")}
			if err := ctx.OpenFileNumber(84, path, VBAFileRandom, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(84, 4); err != nil {
				t.Fatal(err)
			}
			if test.wantErr {
				if _, err := fs.files[path].Seek(2, io.SeekStart); err != nil {
					t.Fatal(err)
				}
			}

			err := ctx.PutFileRecord(84, 2, test.payload)
			if test.wantErr {
				if !errors.Is(err, ErrBadRecordLength) {
					t.Fatalf("PutFileRecord error = %v, want ErrBadRecordLength", err)
				}
				if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 59 {
					t.Fatalf("PutFileRecord mapped error = %#v, want VBA 59", mapped)
				}
			} else if err != nil {
				t.Fatalf("PutFileRecord: %v", err)
			}
			if got := fs.files[path].data; !bytes.Equal(got, test.want) {
				t.Fatalf("file bytes = %q, want %q", got, test.want)
			}
			position, seekErr := fs.files[path].Seek(0, io.SeekCurrent)
			if seekErr != nil || position != test.wantCursor {
				t.Fatalf("stream position = %d, %v; want %d", position, seekErr, test.wantCursor)
			}
		})
	}
}


func TestRandomLocAndSeekUseDocumentedRecordPositions(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-loc-seek-record-position.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
	if err := ctx.OpenFileNumber(85, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(85, 4); err != nil {
		t.Fatal(err)
	}

	if got, err := ctx.Loc(85); err != nil || got != 0 {
		t.Fatalf("initial Loc = %d, %v; want 0", got, err)
	}
	if got, err := ctx.SeekFileNumber(85, nil); err != nil || got != 1 {
		t.Fatalf("initial Seek = %d, %v; want next record 1", got, err)
	}

	if got, err := ctx.SeekFileRecord(85, 2); err != nil || got != 2 {
		t.Fatalf("SeekFileRecord(2) = %d, %v; want 2", got, err)
	}
	if got, err := ctx.Loc(85); err != nil || got != 0 {
		t.Fatalf("Loc after Seek to record 2 = %d, %v; want unchanged 0 before any successful Get/Put", got, err)
	}
	if got, err := ctx.SeekFileNumber(85, nil); err != nil || got != 2 {
		t.Fatalf("Seek at start of record 2 = %d, %v; want next record 2", got, err)
	}

	data, err := ctx.GetFileRecord(85, 2)
	if err != nil || !bytes.Equal(data, []byte("BBBB")) {
		t.Fatalf("GetFileRecord(2) = %q, %v; want BBBB", data, err)
	}
	if got, err := ctx.Loc(85); err != nil || got != 2 {
		t.Fatalf("Loc after reading record 2 = %d, %v; want last completed record 2", got, err)
	}
	if got, err := ctx.SeekFileNumber(85, nil); err != nil || got != 3 {
		t.Fatalf("Seek after reading record 2 = %d, %v; want next record 3", got, err)
	}
}


// mismatchedSuccessfulSeekVBAStream moves the cursor but reports an incorrect
// successful absolute-seek position.
type mismatchedSuccessfulSeekVBAStream struct {
	VBAFileStream
}

func (s mismatchedSuccessfulSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	position, err := s.VBAFileStream.Seek(offset, whence)
	if err == nil && whence == io.SeekStart {
		return position + 1, nil
	}
	return position, err
}

func TestRandomOperationsRejectMismatchedSuccessfulAbsoluteSeek(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*EvaluationContext) error
	}{
		{
			name: "Seek",
			run: func(ctx *EvaluationContext) error {
				_, err := ctx.SeekFileRecord(86, 2)
				return err
			},
		},
		{
			name: "Get",
			run: func(ctx *EvaluationContext) error {
				_, err := ctx.GetFileRecord(86, 2)
				return err
			},
		},
		{
			name: "Put",
			run: func(ctx *EvaluationContext) error {
				return ctx.PutFileRecord(86, 2, []byte("WXYZ"))
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "random-mismatched-successful-seek.dat"
			fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
			if err := ctx.OpenFileNumber(86, path, VBAFileRandom, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if err := ctx.SetRandomRecordLength(86, 4); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[86]
			file.stream = mismatchedSuccessfulSeekVBAStream{VBAFileStream: file.stream}

			err := test.run(ctx)
			if err == nil || !strings.Contains(err.Error(), "invalid seek position") {
				t.Fatalf("operation error = %v, want mismatched successful-seek error", err)
			}
			position, seekErr := fs.files[path].Seek(0, io.SeekCurrent)
			if seekErr != nil || position != 0 {
				t.Fatalf("underlying stream position = %d, %v; want unchanged position 0", position, seekErr)
			}
			if got, want := fs.files[path].data, []byte("AAAABBBB"); !bytes.Equal(got, want) {
				t.Fatalf("file bytes = %q, want unchanged %q", got, want)
			}
		})
	}
}


type failRestoreAbsoluteSeekVBAStream struct {
	VBAFileStream
	absoluteCalls int
}

func (s *failRestoreAbsoluteSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart {
		s.absoluteCalls++
		if s.absoluteCalls == 1 {
			position, err := s.VBAFileStream.Seek(offset, whence)
			if err != nil {
				return position, err
			}
			return position + 1, nil
		}
		return 0, errInjectedSeekFailure
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestAbsoluteSeekReportsRollbackFailure(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "absolute-seek-rollback-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
	if err := ctx.OpenFileNumber(88, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(88, 4); err != nil {
		t.Fatal(err)
	}
	stream := &failRestoreAbsoluteSeekVBAStream{VBAFileStream: ctx.openFiles[88].stream}
	ctx.openFiles[88].stream = stream

	_, err := ctx.SeekFileRecord(88, 2)
	if err == nil || !strings.Contains(err.Error(), "failed to restore stream position") {
		t.Fatalf("SeekFileRecord error = %v; want explicit rollback failure", err)
	}
	if !errors.Is(err, errInjectedSeekFailure) {
		t.Fatalf("SeekFileRecord error = %v; want original provider failure preserved", err)
	}
	if stream.absoluteCalls != 2 {
		t.Fatalf("absolute seek calls = %d; want attempted operation and rollback", stream.absoluteCalls)
	}
	position, seekErr := fs.files[path].Seek(0, io.SeekCurrent)
	if seekErr != nil || position != 4 {
		t.Fatalf("underlying cursor after failed rollback = %d, %v; want observed displaced position 4", position, seekErr)
	}
}

type failCurrentPositionVBAStream struct {
	VBAFileStream
	err error
}

func (s failCurrentPositionVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekCurrent {
		return 0, s.err
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestAbsoluteSeekDoesNotMoveWhenOriginalPositionCannotBeRead(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "absolute-seek-current-position-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
	if err := ctx.OpenFileNumber(89, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(89, 4); err != nil {
		t.Fatal(err)
	}
	stream := fs.files[path]
	if _, err := stream.Seek(2, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	ctx.openFiles[89].stream = failCurrentPositionVBAStream{VBAFileStream: ctx.openFiles[89].stream, err: errInjectedSeekFailure}

	_, err := ctx.SeekFileRecord(89, 2)
	if !errors.Is(err, errInjectedSeekFailure) {
		t.Fatalf("SeekFileRecord error = %v; want current-position provider error", err)
	}
	position, seekErr := stream.Seek(0, io.SeekCurrent)
	if seekErr != nil || position != 2 {
		t.Fatalf("underlying cursor = %d, %v; want unchanged position 2", position, seekErr)
	}
}


func TestBinaryPutPartialWriteAtExplicitPositionPreservesPrefixAndCursor(t *testing.T) {
	providerErr := errors.New("partial positioned binary write")
	ctx, fs := newFileIOContext()
	path := "partial-positioned-prefix.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0x10, 0x20, 0x30, 0x40, 0x50}}
	if err := ctx.OpenFileNumber(90, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[90]
	file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}
	position := int64(3)

	err := ctx.PutFileBytes(90, &position, []byte{0xaa, 0xbb, 0xcc})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileBytes error = %v, want provider error", err)
	}
	if got, want := fs.files[path].data, []byte{0x10, 0x20, 0xaa, 0xbb, 0x50}; !bytes.Equal(got, want) {
		t.Fatalf("file bytes after partial positioned Put = %v, want %v", got, want)
	}
	if cursor, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || cursor != 4 {
		t.Fatalf("cursor after partial positioned Put = %d, %v; want 4", cursor, seekErr)
	}
}


func TestBinaryAndRandomPutPartialProviderErrorsMapToDiskFull(t *testing.T) {
	providerErr := errors.New("provider accepted prefix then failed")
	for _, test := range []struct {
		name string
		mode VBAFileMode
		put func(*EvaluationContext) error
	}{
		{
			name: "Binary",
			mode: VBAFileBinary,
			put: func(ctx *EvaluationContext) error {
				return ctx.PutFileBytes(91, nil, []byte{1, 2, 3})
			},
		},
		{
			name: "Random",
			mode: VBAFileRandom,
			put: func(ctx *EvaluationContext) error {
				return ctx.PutFileRecord(91, 1, []byte{1, 2, 3})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := ctx.OpenFileNumber(91, "partial-provider-error-map.dat", test.mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if test.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(91, 4); err != nil {
					t.Fatal(err)
				}
			}
			file := ctx.openFiles[91]
			file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

			err := test.put(ctx)
			if !errors.Is(err, providerErr) {
				t.Fatalf("Put error = %v, want original provider error", err)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 61 {
				t.Fatalf("Put error %v mapped to %#v; want VBA error 61", err, mapped)
			}
		})
	}
}


type failOneAbsoluteSeekVBAStream struct {
	VBAFileStream
	offset int64
	failed bool
	err error
}

func (s *failOneAbsoluteSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == s.offset && !s.failed {
		s.failed = true
		return 0, s.err
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func TestRandomPutAdvanceFailureKeepsWrittenPayloadAndRestoresPostWriteCursor(t *testing.T) {
	providerErr := errors.New("record-boundary advance failed")
	ctx, fs := newFileIOContext()
	path := "random-put-advance-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
	if err := ctx.OpenFileNumber(92, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(92, 4); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[92]
	file.stream = &failOneAbsoluteSeekVBAStream{
		VBAFileStream: file.stream,
		offset: 4,
		err: providerErr,
	}

	err := ctx.PutFileRecord(92, 1, []byte{0xaa, 0xbb})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileRecord error = %v, want record-boundary seek error", err)
	}
	if !strings.Contains(err.Error(), "Put: advance past record 1") {
		t.Fatalf("PutFileRecord error = %v, want advance context", err)
	}
	if got, want := fs.files[path].data, []byte{0xaa, 0xbb, 'A', 'A', 'B', 'B', 'B', 'B'}; !bytes.Equal(got, want) {
		t.Fatalf("file bytes = %v, want committed payload without rollback: %v", got, want)
	}
	if cursor, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || cursor != 2 {
		t.Fatalf("cursor after failed boundary advance = %d, %v; want restored post-write cursor 2", cursor, seekErr)
	}
}


type mismatchOneAbsoluteSeekVBAStream struct {
	VBAFileStream
	offset int64
	mismatched bool
}

func (s *mismatchOneAbsoluteSeekVBAStream) Seek(offset int64, whence int) (int64, error) {
	position, err := s.VBAFileStream.Seek(offset, whence)
	if err == nil && whence == io.SeekStart && offset == s.offset && !s.mismatched {
		s.mismatched = true
		return position + 1, nil
	}
	return position, err
}

func TestRandomPutMismatchedBoundaryAdvanceRestoresPostWriteCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-mismatched-boundary-advance.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("AAAABBBB")}
	if err := ctx.OpenFileNumber(93, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(93, 4); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[93]
	file.stream = &mismatchOneAbsoluteSeekVBAStream{VBAFileStream: file.stream, offset: 4}

	err := ctx.PutFileRecord(93, 1, []byte{0xaa, 0xbb})
	if err == nil || !strings.Contains(err.Error(), "advance past record 1") ||
		!strings.Contains(err.Error(), "invalid seek position") {
		t.Fatalf("PutFileRecord error = %v, want mismatched boundary-advance error", err)
	}
	if got, want := fs.files[path].data, []byte{0xaa, 0xbb, 'A', 'A', 'B', 'B', 'B', 'B'}; !bytes.Equal(got, want) {
		t.Fatalf("file bytes = %v, want committed payload: %v", got, want)
	}
	if cursor, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || cursor != 2 {
		t.Fatalf("cursor after mismatched boundary advance = %d, %v; want restored post-write cursor 2", cursor, seekErr)
	}
}


func TestRandomSeekBeyondEOFRespectsFileAccess(t *testing.T) {
	t.Run("writable Seek extends through the target record", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-seek-writable-extension.dat"
		fs.files[path] = &memoryVBAStream{data: []byte("DATA")}
		if err := ctx.OpenFileNumber(150, path, VBAFileRandom, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(150, 4); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.SeekFileRecord(150, 3); err != nil || got != 3 {
			t.Fatalf("SeekFileRecord(3) = %d, %v; want record 3", got, err)
		}
		if got := len(fs.files[path].data); got != 12 {
			t.Fatalf("writable Random Seek file size = %d, want full target-record extent 12", got)
		}
		if got, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || got != 8 {
			t.Fatalf("writable Random Seek cursor = %d, %v; want record 3 offset 8", got, err)
		}
		if got, err := ctx.SeekFileNumber(150, nil); err != nil || got != 3 {
			t.Fatalf("implicit Random Seek position = %d, %v; want record 3", got, err)
		}
	})

	t.Run("read-only Seek moves without extending", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-seek-readonly-no-extension.dat"
		fs.files[path] = &memoryVBAStream{data: []byte("DATA")}
		if err := ctx.OpenFileNumber(151, path, VBAFileRandom, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(151, 4); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.SeekFileRecord(151, 3); err != nil || got != 3 {
			t.Fatalf("SeekFileRecord(3) = %d, %v; want record 3", got, err)
		}
		if got := len(fs.files[path].data); got != 4 {
			t.Fatalf("read-only Random Seek changed file size to %d, want 4", got)
		}
		if got, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || got != 8 {
			t.Fatalf("read-only Random Seek cursor = %d, %v; want record 3 offset 8", got, err)
		}
		if got, err := ctx.SeekFileNumber(151, nil); err != nil || got != 3 {
			t.Fatalf("read-only Random Seek current position = %d, %v; want record 3", got, err)
		}
		if got, err := ctx.Loc(151); err != nil || got != 0 {
			t.Fatalf("Loc after positioning-only Random Seek = %d, %v; want unchanged 0", got, err)
		}
		if _, err := ctx.GetFileRecord(151, 3); !errors.Is(err, io.EOF) {
			t.Fatalf("Get record beyond read-only EOF = %v, want io.EOF", err)
		}
		if got := len(fs.files[path].data); got != 4 {
			t.Fatalf("read-only Get beyond EOF changed file size to %d, want 4", got)
		}
	})
}


type fullWriteErrorVBAStream struct {
	VBAFileStream
	writeErr error
}

func (s fullWriteErrorVBAStream) Write(data []byte) (int, error) {
	n, err := s.VBAFileStream.Write(data)
	if err != nil {
		return n, err
	}
	return n, s.writeErr
}

func TestPutFullWriteWithProviderErrorStillPublishesLoc(t *testing.T) {
	providerErr := errors.New("provider reported an error after accepting all bytes")
	t.Run("Binary", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-full-write-with-error.bin"
		fs.files[path] = &memoryVBAStream{data: []byte{0, 0, 0, 0}}
		if err := ctx.OpenFileNumber(152, path, VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[152]
		file.stream = fullWriteErrorVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

		err := ctx.PutFileBytes(152, nil, []byte{1, 2, 3, 4})
		if !errors.Is(err, providerErr) {
			t.Fatalf("PutFileBytes error = %v, want provider error", err)
		}
		if got, locErr := ctx.Loc(152); locErr != nil || got != 4 {
			t.Fatalf("Binary Loc after full write plus error = %d, %v; want 4", got, locErr)
		}
		if got, want := fs.files[path].data, []byte{1, 2, 3, 4}; !bytes.Equal(got, want) {
			t.Fatalf("Binary data = %v, want %v", got, want)
		}
	})

	t.Run("Random", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-full-write-with-error.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{0, 0, 0, 0}}
		if err := ctx.OpenFileNumber(153, path, VBAFileRandom, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(153, 4); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[153]
		file.stream = fullWriteErrorVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

		err := ctx.PutFileRecord(153, 1, []byte{5, 6, 7, 8})
		if !errors.Is(err, providerErr) {
			t.Fatalf("PutFileRecord error = %v, want provider error", err)
		}
		if got, locErr := ctx.Loc(153); locErr != nil || got != 1 {
			t.Fatalf("Random Loc after full record write plus error = %d, %v; want 1", got, locErr)
		}
		if got, want := fs.files[path].data, []byte{5, 6, 7, 8}; !bytes.Equal(got, want) {
			t.Fatalf("Random data = %v, want %v", got, want)
		}
	})
}


func TestBinaryZeroByteGetClearsPriorIncompleteEOFWithoutMovingLoc(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-zero-byte-get-eof.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{0x2a}}
	if err := ctx.OpenFileNumber(154, path, VBAFileBinary, VBAFileRead); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.GetFileBytes(154, nil, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("initial incomplete Get error = %v, want io.ErrUnexpectedEOF", err)
	}
	if eof, err := ctx.EOF(154); err != nil || !eof {
		t.Fatalf("EOF after incomplete Get = %v, %v; want true", eof, err)
	}
	if got, err := ctx.Loc(154); err != nil || got != 1 {
		t.Fatalf("Loc after incomplete Get = %d, %v; want 1", got, err)
	}

	got, err := ctx.GetFileBytes(154, nil, 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("zero-byte Get = %v, %v; want empty successful read", got, err)
	}
	if eof, err := ctx.EOF(154); err != nil || eof {
		t.Fatalf("EOF after zero-byte Get = %v, %v; want false", eof, err)
	}
	if got, err := ctx.Loc(154); err != nil || got != 1 {
		t.Fatalf("Loc after zero-byte Get = %d, %v; want unchanged value 1", got, err)
	}
	if got, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || got != 1 {
		t.Fatalf("stream cursor after zero-byte Get = %d, %v; want unchanged EOF position 1", got, err)
	}
}


func TestPeekFileBytesRestoresCursorAndCommitAdvancesByConsumedWidth(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["peek.dat"] = &memoryVBAStream{data: []byte{10, 20, 30, 40, 50}}
	if err := ctx.OpenFileNumber(30, "peek.dat", VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if _, err := fs.files["peek.dat"].Seek(2, io.SeekStart); err != nil { t.Fatal(err) }
	data, start, err := ctx.PeekFileBytes(30, nil)
	if err != nil { t.Fatal(err) }
	if start != 2 || !bytes.Equal(data, []byte{30, 40, 50}) { t.Fatalf("peek = %v at %d", data, start) }
	if position, _ := fs.files["peek.dat"].Seek(0, io.SeekCurrent); position != 2 { t.Fatalf("peek moved cursor to %d", position) }
	if err := ctx.CommitPeekedFileBytes(30, start, 2); err != nil { t.Fatal(err) }
	if position, _ := fs.files["peek.dat"].Seek(0, io.SeekCurrent); position != 4 { t.Fatalf("commit cursor = %d, want 4", position) }
}

func TestPeekFileBytesExplicitPositionDoesNotChangeOriginalCursor(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["peek-position.dat"] = &memoryVBAStream{data: []byte{1, 2, 3, 4}}
	if err := ctx.OpenFileNumber(31, "peek-position.dat", VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
	if _, err := fs.files["peek-position.dat"].Seek(1, io.SeekStart); err != nil { t.Fatal(err) }
	position := int64(3)
	data, start, err := ctx.PeekFileBytes(31, &position)
	if err != nil { t.Fatal(err) }
	if start != 2 || !bytes.Equal(data, []byte{3, 4}) { t.Fatalf("explicit peek = %v at %d", data, start) }
	if current, _ := fs.files["peek-position.dat"].Seek(0, io.SeekCurrent); current != 1 { t.Fatalf("explicit peek changed original cursor to %d", current) }
	if err := ctx.CommitPeekedFileBytes(31, start, 1); err != nil { t.Fatal(err) }
	if current, _ := fs.files["peek-position.dat"].Seek(0, io.SeekCurrent); current != 3 { t.Fatalf("explicit commit cursor = %d, want 3", current) }
}

func TestCommitPeekedFileBytesRejectsInvalidOffsets(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(32, "peek-invalid.dat", VBAFileBinary, VBAFileReadWrite); err != nil { t.Fatal(err) }
	for _, tc := range []struct{ start int64; count int }{{-1, 0}, {0, -1}, {math.MaxInt64, 1}} {
		if err := ctx.CommitPeekedFileBytes(32, tc.start, tc.count); err == nil { t.Errorf("commit (%d, %d) unexpectedly succeeded", tc.start, tc.count) }
	}
}


func TestRejectedRandomPutPreservesLastGetStateAndStreamPosition(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-rejected-put-preserves-get-state.dat"
	original := []byte{1, 2, 3, 4, 5, 6}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
	if err := ctx.OpenFileNumber(155, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(155, 4); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.GetFileRecord(155, 1); err != nil {
		t.Fatalf("complete first Get = %v", err)
	}
	if _, err := ctx.GetFileRecord(155, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete second Get = %v, want io.ErrUnexpectedEOF", err)
	}
	file := ctx.openFiles[155]
	if !file.lastGetIncomplete {
		t.Fatal("fixture must begin with an incomplete last Get")
	}
	if file.lastLoc != 1 {
		t.Fatalf("Loc after incomplete second Get = %d, want prior completed record 1", file.lastLoc)
	}
	if cursor, err := file.stream.Seek(0, io.SeekCurrent); err != nil || cursor != int64(len(original)) {
		t.Fatalf("cursor after incomplete Get = %d, %v; want %d", cursor, err, len(original))
	}

	rejected := []struct {
		name   string
		record int64
		data   []byte
	}{
		{name: "zero record number", record: 0, data: []byte{9}},
		{name: "record number beyond VBA Long", record: int64(math.MaxInt32) + 1, data: []byte{9}},
		{name: "payload exceeds record length", record: 1, data: []byte{9, 8, 7, 6, 5}},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			if err := ctx.PutFileRecord(155, tc.record, tc.data); err == nil {
				t.Fatal("PutFileRecord unexpectedly accepted invalid request")
			}
			if !file.lastGetIncomplete {
				t.Fatal("rejected Put changed EOF state from the last incomplete Get")
			}
			if file.lastLoc != 1 {
				t.Fatalf("Loc after rejected Put = %d, want 1", file.lastLoc)
			}
			if cursor, err := file.stream.Seek(0, io.SeekCurrent); err != nil || cursor != int64(len(original)) {
				t.Fatalf("cursor after rejected Put = %d, %v; want %d", cursor, err, len(original))
			}
			if got := fs.files[path].data; !bytes.Equal(got, original) {
				t.Fatalf("rejected Put changed file bytes: %v, want %v", got, original)
			}
		})
	}
}


func TestRandomGetValidationPreservesPriorEOFStateAndSuccessfulGetClearsIt(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-get-validation-preserves-eof.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6}}
	if err := ctx.OpenFileNumber(156, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(156, 4); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.GetFileRecord(156, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Get record 2 = %v, want io.ErrUnexpectedEOF", err)
	}
	file := ctx.openFiles[156]
	if !file.lastGetIncomplete {
		t.Fatal("incomplete Get must establish EOF state")
	}
	if got, err := ctx.EOF(156); err != nil || !got {
		t.Fatalf("EOF after incomplete Get = %v, %v; want true", got, err)
	}
	if got, err := ctx.Loc(156); err != nil || got != 0 {
		t.Fatalf("Loc after incomplete first completed-record read = %d, %v; want 0", got, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after incomplete Get = %d, %v; want EOF position 6", cursor, err)
	}

	for _, record := range []int64{0, -1, int64(math.MaxInt32) + 1} {
		if _, err := ctx.GetFileRecord(156, record); err == nil {
			t.Errorf("GetFileRecord(%d) unexpectedly succeeded", record)
		}
		if !file.lastGetIncomplete {
			t.Errorf("rejected GetFileRecord(%d) cleared prior incomplete-Get state", record)
		}
		if got, err := ctx.EOF(156); err != nil || !got {
			t.Errorf("EOF after rejected GetFileRecord(%d) = %v, %v; want true", record, got, err)
		}
		if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
			t.Errorf("rejected GetFileRecord(%d) changed cursor to %d, %v; want 6", record, cursor, err)
		}
	}

	// Seek changes the next file position but is not a Get statement.
	// EOF therefore continues to describe the preceding incomplete Get.
	if got, err := ctx.SeekFileRecord(156, 1); err != nil || got != 1 {
		t.Fatalf("SeekFileRecord(1) after incomplete Get = %d, %v; want 1", got, err)
	}
	if got, err := ctx.EOF(156); err != nil || !got {
		t.Fatalf("EOF after successful Seek = %v, %v; want prior incomplete-Get state true", got, err)
	}
	if got, err := ctx.Loc(156); err != nil || got != 0 {
		t.Fatalf("Loc after Seek without a completed Get = %d, %v; want 0", got, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 0 {
		t.Fatalf("cursor after SeekFileRecord(1) = %d, %v; want 0", cursor, err)
	}

	if got, err := ctx.GetFileRecord(156, 1); err != nil || !bytes.Equal(got, []byte{1, 2, 3, 4}) {
		t.Fatalf("subsequent complete Get = %v, %v; want first complete record", got, err)
	}
	if file.lastGetIncomplete {
		t.Fatal("successful complete Get did not clear prior incomplete-Get state")
	}
	if got, err := ctx.EOF(156); err != nil || got {
		t.Fatalf("EOF after successful Get = %v, %v; want false", got, err)
	}
	if got, err := ctx.Loc(156); err != nil || got != 1 {
		t.Fatalf("Loc after successful Get = %d, %v; want record 1", got, err)
	}
}

// TestSuccessfulPutPreservesEOFFromLastGet verifies that EOF describes the
// most recent Get, not the most recent file operation. Successful Binary and
// Random Put operations may update Loc/cursor but must not clear that state.
func TestSuccessfulPutPreservesEOFFromLastGet(t *testing.T) {
	t.Run("Binary", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-successful-put-preserves-get-eof.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{0x2a}}
		if err := ctx.OpenFileNumber(157, path, VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if _, err := ctx.GetFileBytes(157, nil, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("incomplete Get = %v, want io.ErrUnexpectedEOF", err)
		}
		if eof, err := ctx.EOF(157); err != nil || !eof {
			t.Fatalf("EOF after incomplete Get = %v, %v; want true", eof, err)
		}

		if err := ctx.PutFileBytes(157, nil, []byte{0xaa, 0xbb}); err != nil {
			t.Fatalf("successful Put = %v", err)
		}
		if eof, err := ctx.EOF(157); err != nil || !eof {
			t.Fatalf("EOF after successful Binary Put = %v, %v; want prior Get state true", eof, err)
		}
		if loc, err := ctx.Loc(157); err != nil || loc != 3 {
			t.Fatalf("Loc after successful Binary Put = %d, %v; want byte position 3", loc, err)
		}
		if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 3 {
			t.Fatalf("cursor after successful Binary Put = %d, %v; want 3", cursor, err)
		}
	})

	t.Run("Random", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-successful-put-preserves-get-eof.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6}}
		if err := ctx.OpenFileNumber(158, path, VBAFileRandom, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(158, 4); err != nil {
			t.Fatal(err)
		}
		if _, err := ctx.GetFileRecord(158, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("incomplete Get record 2 = %v, want io.ErrUnexpectedEOF", err)
		}
		if eof, err := ctx.EOF(158); err != nil || !eof {
			t.Fatalf("EOF after incomplete Get = %v, %v; want true", eof, err)
		}

		if err := ctx.PutFileRecord(158, 1, []byte{0xaa, 0xbb}); err != nil {
			t.Fatalf("successful Put record 1 = %v", err)
		}
		if eof, err := ctx.EOF(158); err != nil || !eof {
			t.Fatalf("EOF after successful Random Put = %v, %v; want prior Get state true", eof, err)
		}
		if loc, err := ctx.Loc(158); err != nil || loc != 1 {
			t.Fatalf("Loc after successful Random Put = %d, %v; want record 1", loc, err)
		}
		if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 4 {
			t.Fatalf("cursor after successful Random Put = %d, %v; want next record boundary 4", cursor, err)
		}
	})
}

// TestPartialPutFailurePreservesLastGetEOF verifies that a failed partial
// write does not replace EOF's last-Get result, while Loc/cursor continue to
// describe bytes actually accepted by the stream provider.
func TestPartialPutFailurePreservesLastGetEOF(t *testing.T) {
	providerErr := errors.New("provider failed after accepting a write prefix")
	t.Run("Binary", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "binary-partial-put-preserves-get-eof.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{0x2a}}
		if err := ctx.OpenFileNumber(159, path, VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if _, err := ctx.GetFileBytes(159, nil, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("incomplete Get = %v, want io.ErrUnexpectedEOF", err)
		}
		file := ctx.openFiles[159]
		file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

		err := ctx.PutFileBytes(159, nil, []byte{0xaa, 0xbb, 0xcc})
		if !errors.Is(err, providerErr) {
			t.Fatalf("partial Put error = %v, want provider error", err)
		}
		if eof, eofErr := ctx.EOF(159); eofErr != nil || !eof {
			t.Fatalf("EOF after partial Binary Put = %v, %v; want prior Get state true", eof, eofErr)
		}
		if loc, locErr := ctx.Loc(159); locErr != nil || loc != 3 {
			t.Fatalf("Loc after partial Binary Put = %d, %v; want byte position 3", loc, locErr)
		}
		if cursor, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || cursor != 3 {
			t.Fatalf("cursor after partial Binary Put = %d, %v; want 3", cursor, seekErr)
		}
		if got, want := fs.files[path].data, []byte{0x2a, 0xaa, 0xbb}; !bytes.Equal(got, want) {
			t.Fatalf("bytes after partial Binary Put = %v, want committed prefix %v", got, want)
		}
	})

	t.Run("Random", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		path := "random-partial-put-preserves-get-eof.dat"
		fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6}}
		if err := ctx.OpenFileNumber(160, path, VBAFileRandom, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(160, 4); err != nil {
			t.Fatal(err)
		}
		if _, err := ctx.GetFileRecord(160, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("incomplete Get record 2 = %v, want io.ErrUnexpectedEOF", err)
		}
		file := ctx.openFiles[160]
		file.stream = prefixWriteVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

		err := ctx.PutFileRecord(160, 1, []byte{0xaa, 0xbb, 0xcc})
		if !errors.Is(err, providerErr) {
			t.Fatalf("partial Put record 1 error = %v, want provider error", err)
		}
		if eof, eofErr := ctx.EOF(160); eofErr != nil || !eof {
			t.Fatalf("EOF after partial Random Put = %v, %v; want prior Get state true", eof, eofErr)
		}
		if loc, locErr := ctx.Loc(160); locErr != nil || loc != 0 {
			t.Fatalf("Loc after partial Random Put = %d, %v; want unchanged 0 because no complete record was written", loc, locErr)
		}
		if cursor, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || cursor != 2 {
			t.Fatalf("cursor after partial Random Put = %d, %v; want accepted-prefix position 2", cursor, seekErr)
		}
		if got, want := fs.files[path].data, []byte{0xaa, 0xbb, 3, 4, 5, 6}; !bytes.Equal(got, want) {
			t.Fatalf("bytes after partial Random Put = %v, want committed prefix %v", got, want)
		}
	})
}


// failingTruncateVBAFileStream injects a provider failure while a writable
// Seek attempts to extend the underlying file.
type failingTruncateVBAFileStream struct {
	VBAFileStream
	truncateErr error
}

func (s failingTruncateVBAFileStream) Truncate(int64) error {
	return s.truncateErr
}

// TestFailedSeekExtensionPreservesLastGetState verifies that a provider
// failure during the file-extension phase does not publish a new position or
// replace EOF/Loc state from the preceding Get.
func TestFailedSeekExtensionPreservesLastGetState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-seek-extension-provider-failure.dat"
	original := []byte{0x10, 0x20}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
	if err := ctx.OpenFileNumber(161, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}

	if _, err := ctx.GetFileBytes(161, nil, 4); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Get = %v, want io.ErrUnexpectedEOF", err)
	}
	file := ctx.openFiles[161]
	providerErr := errors.New("provider refused file extension")
	file.stream = failingTruncateVBAFileStream{VBAFileStream: file.stream, truncateErr: providerErr}

	position := int64(9)
	if _, err := ctx.SeekFileNumber(161, &position); !errors.Is(err, providerErr) {
		t.Fatalf("Seek extension error = %v, want provider error", err)
	}
	if eof, err := ctx.EOF(161); err != nil || !eof {
		t.Fatalf("EOF after failed Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(161); err != nil || loc != 2 {
		t.Fatalf("Loc after failed Seek = %d, %v; want last consumed Get byte 2", loc, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 2 {
		t.Fatalf("cursor after failed Seek = %d, %v; want unchanged 2", cursor, err)
	}
	if got := fs.files[path].data; !bytes.Equal(got, original) {
		t.Fatalf("failed Seek extension changed file bytes: %v, want %v", got, original)
	}
}


// TestFailedRandomSeekExtensionPreservesLastGetState verifies that a failed
// Random record extension does not replace EOF/Loc state from the last Get or
// move the stream cursor away from the incomplete read position.
func TestFailedRandomSeekExtensionPreservesLastGetState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-extension-provider-failure.dat"
	original := []byte{1, 2, 3, 4, 5, 6}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
	if err := ctx.OpenFileNumber(162, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(162, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileRecord(162, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
	}
	file := ctx.openFiles[162]
	providerErr := errors.New("provider refused Random record extension")
	file.stream = failingTruncateVBAFileStream{VBAFileStream: file.stream, truncateErr: providerErr}

	if _, err := ctx.SeekFileRecord(162, 3); !errors.Is(err, providerErr) {
		t.Fatalf("Random Seek extension error = %v, want provider error", err)
	}
	if eof, err := ctx.EOF(162); err != nil || !eof {
		t.Fatalf("EOF after failed Random Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(162); err != nil || loc != 0 {
		t.Fatalf("Loc after failed Random Seek = %d, %v; want unchanged 0", loc, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after failed Random Seek = %d, %v; want unchanged 6", cursor, err)
	}
	if got := fs.files[path].data; !bytes.Equal(got, original) {
		t.Fatalf("failed Random Seek extension changed file bytes: %v, want %v", got, original)
	}
}


// failOnceAbsoluteSeekVBAFileStream injects one absolute-position failure,
// then permits seekVBAStreamStart to restore and verify the original cursor.
type failOnceAbsoluteSeekVBAFileStream struct {
	VBAFileStream
	target int64
	seekErr error
	failed bool
}

func (s *failOnceAbsoluteSeekVBAFileStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == s.target && !s.failed {
		s.failed = true
		return 0, s.seekErr
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func (s *failOnceAbsoluteSeekVBAFileStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return errors.New("underlying stream does not support truncation")
	}
	return resizer.Truncate(size)
}

// TestRandomPutRecordAdvanceFailureKeepsCommittedRecordState verifies that a
// fully written Random record remains committed when positioning at the next
// implicit record boundary fails.
func TestRandomPutRecordAdvanceFailureKeepsCommittedRecordState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-record-advance-provider-failure.dat"
	original := []byte{1, 2, 3, 4, 5, 6}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
	if err := ctx.OpenFileNumber(163, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(163, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileRecord(163, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
	}
	file := ctx.openFiles[163]
	providerErr := errors.New("provider refused next-record positioning")
	stream := &failOnceAbsoluteSeekVBAFileStream{VBAFileStream: file.stream, target: 4, seekErr: providerErr}
	file.stream = stream

	if err := ctx.PutFileRecord(163, 1, []byte{0xaa, 0xbb, 0xcc, 0xdd}); !errors.Is(err, providerErr) {
		t.Fatalf("Random Put advance error = %v, want provider error", err)
	}
	if !stream.failed {
		t.Fatal("provider did not reject the post-write record advance")
	}
	if eof, err := ctx.EOF(163); err != nil || !eof {
		t.Fatalf("EOF after failed post-write advance = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(163); err != nil || loc != 1 {
		t.Fatalf("Loc after fully committed Put = %d, %v; want record 1", loc, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 4 {
		t.Fatalf("cursor after failed post-write advance = %d, %v; want committed record boundary 4", cursor, err)
	}
	if got, want := fs.files[path].data, []byte{0xaa, 0xbb, 0xcc, 0xdd, 5, 6}; !bytes.Equal(got, want) {
		t.Fatalf("bytes after failed post-write advance = %v, want committed record %v", got, want)
	}
}


// TestRandomSeekPositionFailureAfterExtensionRestoresCursorAndLastGetState
// distinguishes a provider failure at the final positioning step from a
// failure to extend the file. The extension is already committed, but the
// failed Seek must restore the pre-operation cursor and preserve last-Get
// EOF/Loc state.
func TestRandomSeekPositionFailureAfterExtensionRestoresCursorAndLastGetState(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-position-provider-failure-after-extension.dat"
	original := []byte{1, 2, 3, 4, 5, 6}
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
	if err := ctx.OpenFileNumber(164, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(164, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileRecord(164, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
	}

	file := ctx.openFiles[164]
	providerErr := errors.New("provider rejected final Random Seek position")
	stream := &failOnceAbsoluteSeekVBAFileStream{
		VBAFileStream: file.stream,
		target:        8,
		seekErr:       providerErr,
	}
	file.stream = stream

	if _, err := ctx.SeekFileRecord(164, 3); !errors.Is(err, providerErr) {
		t.Fatalf("Random Seek positioning error = %v, want provider error", err)
	}
	if !stream.failed {
		t.Fatal("provider did not reject the final Random Seek position")
	}
	if eof, err := ctx.EOF(164); err != nil || !eof {
		t.Fatalf("EOF after failed Random Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(164); err != nil || loc != 0 {
		t.Fatalf("Loc after failed Random Seek = %d, %v; want unchanged 0", loc, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after failed Random Seek = %d, %v; want restored position 6", cursor, err)
	}
	want := append(append([]byte(nil), original...), make([]byte, 6)...)
	if got := fs.files[path].data; !bytes.Equal(got, want) {
		t.Fatalf("file after failed final positioning = %v, want committed extension %v", got, want)
	}
}


// failedSeekAndRestoreVBAFileStream simulates a provider that moves to the
// requested position before returning an error, then refuses cursor recovery.
type failedSeekAndRestoreVBAFileStream struct {
	VBAFileStream
	target       int64
	original     int64
	seekErr      error
	restoreErr   error
	targetFailed bool
	restoreFailed bool
}

func (s *failedSeekAndRestoreVBAFileStream) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == s.target && !s.targetFailed {
		s.targetFailed = true
		position, err := s.VBAFileStream.Seek(offset, whence)
		if err != nil {
			return position, err
		}
		return position, s.seekErr
	}
	if whence == io.SeekStart && offset == s.original && s.targetFailed && !s.restoreFailed {
		s.restoreFailed = true
		return 0, s.restoreErr
	}
	return s.VBAFileStream.Seek(offset, whence)
}

func (s *failedSeekAndRestoreVBAFileStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return errors.New("underlying stream does not support truncation")
	}
	return resizer.Truncate(size)
}

// TestRandomSeekReportsBothPositionAndRestoreFailures ensures a provider
// error during the target seek remains distinguishable from a second error
// while restoring the original cursor.
func TestRandomSeekReportsBothPositionAndRestoreFailures(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-target-and-restore-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6}}
	if err := ctx.OpenFileNumber(165, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(165, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileRecord(165, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
	}

	file := ctx.openFiles[165]
	seekErr := errors.New("provider failed after moving to target")
	restoreErr := errors.New("provider refused cursor restoration")
	stream := &failedSeekAndRestoreVBAFileStream{
		VBAFileStream: file.stream,
		target:        8,
		original:      6,
		seekErr:       seekErr,
		restoreErr:    restoreErr,
	}
	file.stream = stream

	if _, err := ctx.SeekFileRecord(165, 3); !errors.Is(err, seekErr) || !errors.Is(err, restoreErr) {
		t.Fatalf("Random Seek error = %v; want both target %v and restore %v", err, seekErr, restoreErr)
	}
	if !stream.targetFailed || !stream.restoreFailed {
		t.Fatalf("provider failure injection not fully exercised: target=%v restore=%v", stream.targetFailed, stream.restoreFailed)
	}
	if eof, err := ctx.EOF(165); err != nil || !eof {
		t.Fatalf("EOF after failed Random Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(165); err != nil || loc != 0 {
		t.Fatalf("Loc after failed Random Seek = %d, %v; want unchanged 0", loc, err)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("cursor after failed restoration = %d, %v; want provider's actual position 8", cursor, err)
	}
}


type failVerificationSizeVBAFileStream struct {
	VBAFileStream
	calls int
	err   error
}

func (s *failVerificationSizeVBAFileStream) Size() (int64, error) {
	s.calls++
	if s.calls == 2 {
		return 0, s.err
	}
	return s.VBAFileStream.Size()
}

// Preserve writable-provider capabilities while injecting the post-extension
// Size failure; otherwise Seek fails before reaching the verification call.
func (s *failVerificationSizeVBAFileStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("backing stream does not support truncate")
	}
	return resizer.Truncate(size)
}

// TestBinarySeekReportsSizeVerificationFailureAfterExtension covers the
// provider failure after Truncate has succeeded but the extension size cannot
// be verified. The failure must remain observable without publishing a new
// file-pointer state or clearing the last-Get EOF result.
func TestBinarySeekReportsSizeVerificationFailureAfterExtension(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-seek-size-verification-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3}}
	if err := ctx.OpenFileNumber(166, path, VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileBytes(166, nil, 8); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Binary Get = %v, want io.ErrUnexpectedEOF", err)
	}

	file := ctx.openFiles[166]
	providerErr := errors.New("provider failed to report extended file size")
	stream := &failVerificationSizeVBAFileStream{VBAFileStream: file.stream, err: providerErr}
	file.stream = stream

	position := int64(7)
	if _, err := ctx.SeekFileNumber(166, &position); !errors.Is(err, providerErr) {
		t.Fatalf("Binary Seek size-verification error = %v, want provider error", err)
	}
	if stream.calls != 2 {
		t.Fatalf("Size calls = %d, want initial size and post-extension verification", stream.calls)
	}
	if got, want := fs.files[path].data, []byte{1, 2, 3, 0, 0, 0, 0}; !bytes.Equal(got, want) {
		t.Fatalf("file bytes after failed verification = %v, want committed extension %v", got, want)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 3 {
		t.Fatalf("cursor after failed size verification = %d, %v; want original EOF position 3", cursor, err)
	}
	if eof, err := ctx.EOF(166); err != nil || !eof {
		t.Fatalf("EOF after failed Binary Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(166); err != nil || loc != 3 {
		t.Fatalf("Loc after failed Binary Seek = %d, %v; want unchanged 3", loc, err)
	}
}


// TestRandomSeekReportsSizeVerificationFailureAfterExtension mirrors the
// Binary-mode regression while asserting Random record/EOF state. A successful
// Truncate followed by a failed Size verification is not a successful Seek.
func TestRandomSeekReportsSizeVerificationFailureAfterExtension(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-seek-size-verification-failure.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{1, 2, 3, 4, 5, 6}}
	if err := ctx.OpenFileNumber(167, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(167, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.GetFileRecord(167, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
	}

	file := ctx.openFiles[167]
	providerErr := errors.New("provider failed to verify Random extension")
	stream := &failVerificationSizeVBAFileStream{VBAFileStream: file.stream, err: providerErr}
	file.stream = stream

	if _, err := ctx.SeekFileRecord(167, 3); !errors.Is(err, providerErr) {
		t.Fatalf("Random Seek size-verification error = %v, want provider error", err)
	}
	if stream.calls != 2 {
		t.Fatalf("Size calls = %d, want initial size and post-extension verification", stream.calls)
	}
	if got, want := fs.files[path].data, []byte{1, 2, 3, 4, 5, 6, 0, 0, 0, 0, 0, 0}; !bytes.Equal(got, want) {
		t.Fatalf("file bytes after failed verification = %v, want committed extension %v", got, want)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 6 {
		t.Fatalf("cursor after failed size verification = %d, %v; want original cursor 6", cursor, err)
	}
	if eof, err := ctx.EOF(167); err != nil || !eof {
		t.Fatalf("EOF after failed Random Seek = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(167); err != nil || loc != 0 {
		t.Fatalf("Loc after failed Random Seek = %d, %v; want unchanged 0", loc, err)
	}
}


// TestBinarySeekBeyondEOFReadOnlyDoesNotExtend checks the Binary-mode branch
// of MS-VBAL §5.4.5.3: Read access suppresses file growth, but Seek still
// updates the logical file-pointer-position beyond the current end.
func TestBinarySeekBeyondEOFReadOnlyDoesNotExtend(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "binary-seek-readonly-no-extension.dat"
	original := []byte("DATA")
	fs.files[path] = &memoryVBAStream{data: append([]byte(nil), original...)}
	if err := ctx.OpenFileNumber(168, path, VBAFileBinary, VBAFileRead); err != nil {
		t.Fatal(err)
	}

	position := int64(9)
	if got, err := ctx.SeekFileNumber(168, &position); err != nil || got != 9 {
		t.Fatalf("read-only Binary Seek(9) = %d, %v; want position 9", got, err)
	}
	if got, want := fs.files[path].data, original; !bytes.Equal(got, want) {
		t.Fatalf("read-only Binary Seek changed file bytes: %v, want %v", got, want)
	}
	if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != 8 {
		t.Fatalf("read-only Binary Seek cursor = %d, %v; want byte offset 8", cursor, err)
	}
	if got, err := ctx.SeekFileNumber(168, nil); err != nil || got != 9 {
		t.Fatalf("read-only Binary Seek current position = %d, %v; want byte position 9", got, err)
	}
	if got, err := ctx.Loc(168); err != nil || got != 0 {
		t.Fatalf("Loc after positioning-only Binary Seek = %d, %v; want unchanged 0", got, err)
	}
	if _, err := ctx.GetFileBytes(168, nil, 1); !errors.Is(err, io.EOF) {
		t.Fatalf("Binary Get beyond read-only EOF = %v, want io.EOF", err)
	}
	if got, want := fs.files[path].data, original; !bytes.Equal(got, want) {
		t.Fatalf("read-only Binary Get changed file bytes: %v, want %v", got, want)
	}
}


// TestRandomOpenDefaultsRecordLengthTo128 verifies the Open-statement default
// from MS-VBAL §5.4.5.1 when no Len clause is supplied.
func TestRandomOpenDefaultsRecordLengthTo128(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-default-record-length.dat"
	fs.files[path] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(169, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}

	if got := ctx.openFiles[169].recordLen; got != 128 {
		t.Fatalf("default Random record length = %d, want 128", got)
	}
	if got, err := ctx.SeekFileNumber(169, nil); err != nil || got != 1 {
		t.Fatalf("initial Random Seek() = %d, %v; want first record 1", got, err)
	}
	record := int64(2)
	if got, err := ctx.SeekFileNumber(169, &record); err != nil || got != 2 {
		t.Fatalf("Random Seek(2) with default Len = %d, %v; want record 2", got, err)
	}
	if got := len(fs.files[path].data); got != 256 {
		t.Fatalf("file size after seeking to default-length record 2 = %d, want 256", got)
	}
	if got, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || got != 128 {
		t.Fatalf("cursor at default-length record 2 = %d, %v; want byte offset 128", got, err)
	}
}


func TestRandomPutShortPayloadExtendsFileToRecordBoundary(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "short-random-record.dat"
	fs.files[path] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(170, path, VBAFileRandom, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(170, 4); err != nil {
		t.Fatal(err)
	}

	if err := ctx.PutFileRecord(170, 1, []byte{0x11, 0x22}); err != nil {
		t.Fatalf("PutFileRecord short payload: %v", err)
	}
	if got := len(fs.files[path].data); got != 4 {
		t.Fatalf("file size after short Random Put = %d, want complete 4-byte record", got)
	}
	if position, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || position != 4 {
		t.Fatalf("position after short Random Put = %d, %v; want next record boundary 4", position, err)
	}
	if got, err := ctx.Loc(170); err != nil || got != 1 {
		t.Fatalf("Loc after short Random Put = %d, %v; want record 1", got, err)
	}
}


// TestRandomPutDoesNotClearLastGetEOF verifies that EOF reports the outcome
// of the last Get, not the most recent file-pointer or write operation.
func TestRandomPutDoesNotClearLastGetEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-preserves-last-get-eof.dat"
	fs.files[path] = &memoryVBAStream{data: []byte{0x01, 0x02, 0x03, 0x04, 0xaa, 0xbb}}
	if err := ctx.OpenFileNumber(222, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(222, 4); err != nil {
		t.Fatal(err)
	}

	if got, err := ctx.GetFileRecord(222, 2); !errors.Is(err, io.ErrUnexpectedEOF) || !bytes.Equal(got, []byte{0xaa, 0xbb}) {
		t.Fatalf("incomplete Random Get = %x, %v; want a two-byte prefix and unexpected EOF", got, err)
	}
	if eof, err := ctx.EOF(222); err != nil || !eof {
		t.Fatalf("EOF after incomplete Random Get = %v, %v; want true", eof, err)
	}

	if err := ctx.PutFileRecord(222, 1, []byte{0x10, 0x20, 0x30, 0x40}); err != nil {
		t.Fatalf("complete Random Put after incomplete Get: %v", err)
	}
	if eof, err := ctx.EOF(222); err != nil || !eof {
		t.Fatalf("EOF after Random Put = %v, %v; want prior incomplete-Get state true", eof, err)
	}
	if loc, err := ctx.Loc(222); err != nil || loc != 1 {
		t.Fatalf("Loc after Random Put = %d, %v; want written record 1", loc, err)
	}

	if got, err := ctx.GetFileRecord(222, 1); err != nil || !bytes.Equal(got, []byte{0x10, 0x20, 0x30, 0x40}) {
		t.Fatalf("subsequent complete Random Get = %x, %v; want newly written record", got, err)
	}
	if eof, err := ctx.EOF(222); err != nil || eof {
		t.Fatalf("EOF after subsequent complete Random Get = %v, %v; want false", eof, err)
	}
	if loc, err := ctx.Loc(222); err != nil || loc != 1 {
		t.Fatalf("Loc after subsequent complete Random Get = %d, %v; want record 1", loc, err)
	}
}


// TestFileLocksDoNotReplaceLastGetEOF verifies that Lock and Unlock are not
// Get operations and therefore cannot replace the EOF result established by
// the most recent incomplete Binary/Random Get (MS-VBAL §6.1.2.5.1.3).
func TestFileLocksDoNotReplaceLastGetEOF(t *testing.T) {
	tests := []struct {
		name string
		mode VBAFileMode
	}{
		{name: "Binary", mode: VBAFileBinary},
		{name: "Random", mode: VBAFileRandom},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "lock-preserves-last-get-eof-" + strings.ToLower(test.name) + ".dat"
			fs.files[path] = &memoryVBAStream{data: []byte{0x11}}
			const number = 223
			if err := ctx.OpenFileNumber(number, path, test.mode, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			if test.mode == VBAFileRandom {
				if err := ctx.SetRandomRecordLength(number, 4); err != nil {
					t.Fatal(err)
				}
				if _, err := ctx.GetFileRecord(number, 1); !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("incomplete Random Get = %v, want io.ErrUnexpectedEOF", err)
				}
			} else {
				if _, err := ctx.GetFileBytes(number, nil, 4); !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatalf("incomplete Binary Get = %v, want io.ErrUnexpectedEOF", err)
				}
			}
			if eof, err := ctx.EOF(number); err != nil || !eof {
				t.Fatalf("EOF after incomplete Get = %v, %v; want true", eof, err)
			}
			beforeLoc, err := ctx.Loc(number)
			if err != nil {
				t.Fatal(err)
			}
			beforeCursor, err := fs.files[path].Seek(0, io.SeekCurrent)
			if err != nil {
				t.Fatal(err)
			}

			start, end := int64(1), int64(1)
			if err := ctx.LockFileNumber(number, &start, &end); err != nil {
				t.Fatalf("Lock: %v", err)
			}
			if eof, err := ctx.EOF(number); err != nil || !eof {
				t.Fatalf("EOF after Lock = %v, %v; want last-Get state true", eof, err)
			}
			if err := ctx.UnlockFileNumber(number, &start, &end); err != nil {
				t.Fatalf("Unlock: %v", err)
			}
			if eof, err := ctx.EOF(number); err != nil || !eof {
				t.Fatalf("EOF after Unlock = %v, %v; want last-Get state true", eof, err)
			}
			if loc, err := ctx.Loc(number); err != nil || loc != beforeLoc {
				t.Fatalf("Loc after Lock/Unlock = %d, %v; want unchanged %d", loc, err, beforeLoc)
			}
			if cursor, err := fs.files[path].Seek(0, io.SeekCurrent); err != nil || cursor != beforeCursor {
				t.Fatalf("cursor after Lock/Unlock = %d, %v; want unchanged %d", cursor, err, beforeCursor)
			}
			if err := ctx.CloseFileNumber(number); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Source: internal/interpreter/builtin_file_io_err_integration_test.go
func TestFileIOQueryBuiltinsMapHandleFailuresToErrNumber(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{name: "EOF invalid number", source: "result = EOF(0)"},
		{name: "EOF unopened number", source: "result = EOF(1)"},
		{name: "LOF unopened number", source: "result = LOF(1)"},
		{name: "Loc unopened number", source: "result = Loc(1)"},
		{name: "Seek unopened number", source: "result = Seek(1)"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			if err := executeFileSourceResultForTest(ctx, "On Error Resume Next\n"+test.source); err != nil {
				t.Fatalf("execute %q: %v", test.source, err)
			}

			value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil {
				t.Fatalf("convert Err.Number: %v", err)
			}
			if got != 52 {
				t.Fatalf("Err.Number = %d, want 52 (Bad file name or number)", got)
			}
		})
	}
}

func TestFileIOStatementsMapHandleFailuresToErrNumber(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   int64
	}{
		{name: "Print unopened number", source: `Print #1, "value"`, want: 52},
		{name: "Write unopened number", source: `Write #1, "value"`, want: 52},
		{name: "Close unopened number", source: `Close #1`, want: 0},
		{name: "Line Input unopened number", source: `Line Input #1, value`, want: 52},
		{name: "Input unopened number", source: `Input #1, value`, want: 52},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			source := "Dim value As String\nOn Error Resume Next\n" + test.source
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("execute %q: %v", test.source, err)
			}

			value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil {
				t.Fatalf("convert Err.Number: %v", err)
			}
			if got != test.want {
				t.Fatalf("Err.Number = %d, want %d", got, test.want)
			}
		})
	}
}

func TestGetPutStatementsMapShortReadAndAccessErrors(t *testing.T) {
	t.Run("Get short read maps to input past end", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["short.bin"] = &memoryVBAStream{data: []byte{0x01}}
		source := `Dim value As Long
On Error Resume Next
Open "short.bin" For Binary Access Read As #1
Get #1,, value`
		if err := executeFileSourceResultForTest(ctx, source); err != nil {
			t.Fatalf("execute Get: %v", err)
		}
		value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != 62 {
			t.Fatalf("Err.Number = %d, %v; want 62", got, err)
		}
	})

	t.Run("Put on read-only file maps to bad file mode", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["readonly.bin"] = &memoryVBAStream{}
		source := `Dim value As Long
value = 7
On Error Resume Next
Open "readonly.bin" For Binary Access Read As #1
Put #1,, value`
		if err := executeFileSourceResultForTest(ctx, source); err != nil {
			t.Fatalf("execute Put: %v", err)
		}
		value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil || got != 54 {
			t.Fatalf("Err.Number = %d, %v; want 54", got, err)
		}
	})
}


func TestGetPutShortWriteErrorsReachVBAErrNumber(t *testing.T) {
	tests := []struct {
		name string
		open string
		put  string
	}{
		{
			name: "Binary Put short write",
			open: `Open "short.bin" For Binary Access Write As #1`,
			put:  `Put #1,, value`,
		},
		{
			name: "Random Put short write",
			open: `Open "short.dat" For Random Access Write As #1 Len = 4`,
			put:  `Put #1, 1, value`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := executeFileSourceResultForTest(ctx, "Dim value As Long\nvalue = 7\n"+test.open); err != nil {
				t.Fatalf("open file: %v", err)
			}
			file := ctx.openFiles[1]
			file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

			if err := executeFileSourceResultForTest(ctx, "On Error Resume Next\n"+test.put); err != nil {
				t.Fatalf("execute Put: %v", err)
			}
			value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil || got != 61 {
				t.Fatalf("Err.Number = %d, %v; want 61 (Disk full)", got, err)
			}
		})
	}
}


func TestSequentialPrintWriteShortWritesReachVBAErrNumber(t *testing.T) {
	tests := []struct {
		name      string
		statement string
	}{
		{name: "Print short write", statement: `Print #1, "value"`},
		{name: "Write short write", statement: `Write #1, "value"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			if err := executeFileSourceResultForTest(ctx, `Open "sequential-short-write.txt" For Output As #1`); err != nil {
				t.Fatalf("open file: %v", err)
			}
			file := ctx.openFiles[1]
			file.stream = shortWriteVBAStream{VBAFileStream: file.stream}

			source := "On Error Resume Next\n" + test.statement
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("execute %s: %v", test.name, err)
			}
			value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil || got != 61 {
				t.Fatalf("Err.Number = %d, %v; want 61 (Disk full)", got, err)
			}
		})
	}
}


func TestRandomPutOversizedRecordReachesVBAErrNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Dim value As String
value = "abc"
Open "oversized-record.dat" For Random Access Write As #1 Len = 4
On Error Resume Next
Put #1, 1, value`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute oversized Random Put: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 59 {
		t.Fatalf("Err.Number = %d, %v; want 59 (Bad record length)", got, err)
	}
}


func TestRandomPutOversizedVariantStringReachesVBAErrNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Dim value As Variant
value = "abc"
Open "oversized-variant-record.dat" For Random Access Write As #1 Len = 6
On Error Resume Next
Put #1, 1, value`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute oversized Random Variant Put: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 59 {
		t.Fatalf("Err.Number = %d, %v; want 59 (Bad record length)", got, err)
	}
}


func TestRandomPutOversizedDynamicArrayReachesVBAErrNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Dim matrix() As Integer
ReDim matrix(1 To 2, -1 To 0)
matrix(1, -1) = 11
matrix(1, 0) = 12
matrix(2, -1) = 21
matrix(2, 0) = 22
Open "oversized-dynamic-array.dat" For Random Access Write As #1 Len = 25
On Error Resume Next
Put #1, 1, matrix`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute oversized Random dynamic-array Put: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 59 {
		t.Fatalf("Err.Number = %d, %v; want 59 (Bad record length)", got, err)
	}
}

// Source: internal/interpreter/builtin_file_io_functions_test.go
func parseFileIOBuiltinExpr(t *testing.T, source string) ast.Expression {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lex %q: %v", source, lexDiagnostics)
	}
	expression, parseDiagnostics := parser.New(tokens).ParseExpression()
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parse %q: %v", source, parseDiagnostics)
	}
	return expression
}

func evalFileIOBuiltin(t *testing.T, ctx *EvaluationContext, source string) runtime.Variant {
	t.Helper()
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source))
	if err != nil {
		t.Fatalf("evaluate %q: %v", source, err)
	}
	return value
}

func TestFileIOBuiltins(t *testing.T) {
	ctx, _ := newFileIOContext()
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile()").Int64(); err != nil || got != 1 {
		t.Fatalf("FreeFile() = %d, %v", got, err)
	}
	if err := ctx.OpenFileNumber(1, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(1)").Int64(); err != nil || got != 256 {
		t.Fatalf("FreeFile(1) = %d, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "EOF(1)").Bool(); err != nil || got {
		t.Fatalf("EOF initial = %v, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "LOF(1)").Int64(); err != nil || got != 18 {
		t.Fatalf("LOF = %d, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "Loc(1)").Int64(); err != nil || got != 0 {
		t.Fatalf("Loc = %d, %v", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "Seek(1)").Int64(); err != nil || got != 1 {
		t.Fatalf("Seek = %d, %v", got, err)
	}
	if _, err := ctx.ReadLineFileNumber(1); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "Loc(1)").Int64(); err != nil || got != 0 {
		t.Fatalf("Loc after line = %d, %v; want sequential byte position / 128", got, err)
	}
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"EOF(0)", "LOF(1, 2)", "FreeFile(2)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Fatalf("%s should fail", source)
		}
	}
}

func TestFileIOBuiltinsRequireOpenHandle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, source := range []string{"EOF(1)", "LOF(1)", "Loc(1)", "Seek(1)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Fatalf("%s should fail without an open file", source)
		}
	}
}


// TestFreeFileSearchesEachProtocolRangeIndependently verifies that FreeFile
// returns the lowest free number in the selected range and reports exhaustion
// without crossing into the other range.
func TestFreeFileSearchesEachProtocolRangeIndependently(t *testing.T) {
	ctx, _ := newFileIOContext()

	for number := 1; number <= 255; number++ {
		if err := ctx.OpenFileNumber(number, "input.txt", VBAFileInput, VBAFileRead); err != nil {
			t.Fatalf("open low-range file %d: %v", number, err)
		}
	}
	for number := 256; number <= 511; number++ {
		if err := ctx.OpenFileNumber(number, "input.txt", VBAFileInput, VBAFileRead); err != nil {
			t.Fatalf("open high-range file %d: %v", number, err)
		}
	}

	for _, source := range []string{"FreeFile()", "FreeFile(0)", "FreeFile(1)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s with its range exhausted: expected an error", source)
		}
	}

	if err := ctx.CloseFileNumber(17); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile()").Int64(); err != nil || got != 17 {
		t.Errorf("FreeFile() after freeing 17 = %d, %v; want 17", got, err)
	}
	if err := ctx.CloseFileNumber(300); err != nil {
		t.Fatal(err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(1)").Int64(); err != nil || got != 300 {
		t.Errorf("FreeFile(1) after freeing 300 = %d, %v; want 300", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(0)").Int64(); err != nil || got != 17 {
		t.Errorf("FreeFile(0) = %d, %v; want 17", got, err)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("close remaining files: %v", err)
	}
}

// TestFreeFileArgumentCoercionAndValidation covers omitted, valid, and
// out-of-domain range arguments through the public built-in expression path.
func TestFreeFileArgumentCoercionAndValidation(t *testing.T) {
	ctx, _ := newFileIOContext()
	for _, source := range []string{"FreeFile(2)", "FreeFile(-1)", "FreeFile(Null)", "FreeFile(0, 1)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s: expected an error", source)
		}
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(0.4)").Int64(); err != nil || got != 1 {
		t.Errorf("FreeFile(0.4) = %d, %v; want VBA Integer coercion to range 0", got, err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(0.6)").Int64(); err != nil || got != 256 {
		t.Errorf("FreeFile(0.6) = %d, %v; want VBA Integer coercion to range 1", got, err)
	}
	for _, source := range []string{"FreeFile(1.5)", "FreeFile(-1.5)"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s: midpoint-to-even Integer coercion should produce an invalid range", source)
		}
	}
	for _, source := range []string{"FreeFile(0.5)", "FreeFile(-0.5)"} {
		if got, err := evalFileIOBuiltin(t, ctx, source).Int64(); err != nil || got != 1 {
			t.Errorf("%s = %d, %v; want midpoint-to-even coercion to range 0", source, got, err)
		}
	}

	for _, test := range []struct {
		source string
		want   int64
	}{
		{source: "FreeFile(False)", want: 1},
		{source: "FreeFile(\"0\")", want: 1},
		{source: "FreeFile(\"1\")", want: 256},
	} {
		if got, err := evalFileIOBuiltin(t, ctx, test.source).Int64(); err != nil || got != test.want {
			t.Errorf("%s = %d, %v; want %d after Integer Let coercion", test.source, got, err, test.want)
		}
	}
	for _, source := range []string{"FreeFile(True)", "FreeFile(\"not-a-number\")"} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s: expected Integer Let-coercion or range validation error", source)
		}
	}
	if err := executeFileSourceResultForTest(ctx, "Dim emptyRange"); err != nil {
		t.Fatalf("declare Empty FreeFile argument: %v", err)
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(emptyRange)").Int64(); err != nil || got != 1 {
		t.Errorf("FreeFile(Empty) = %d, %v; want 1 after Empty-to-Integer coercion", got, err)
	}
}


func TestFileAttrReturnsVBAFileModeValues(t *testing.T) {
	ctx, fs := newFileIOContext()
	// Input mode opens an existing file; unlike Output/Random/Binary, it
	// must not rely on the provider creating a missing path.
	fs.files["Input.dat"] = &memoryVBAStream{data: []byte("input")}
	for _, test := range []struct {
		name   string
		number int
		mode   VBAFileMode
		access VBAFileAccess
		want   int64
	}{
		{name: "Input", number: 101, mode: VBAFileInput, access: VBAFileRead, want: 1},
		{name: "Output", number: 102, mode: VBAFileOutput, access: VBAFileWrite, want: 2},
		{name: "Random", number: 103, mode: VBAFileRandom, access: VBAFileReadWrite, want: 4},
		{name: "Append", number: 104, mode: VBAFileAppend, access: VBAFileWrite, want: 8},
		{name: "Binary", number: 105, mode: VBAFileBinary, access: VBAFileReadWrite, want: 32},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := ctx.OpenFileNumber(test.number, test.name+".dat", test.mode, test.access); err != nil {
				t.Fatal(err)
			}
			for _, source := range []string{
				fmt.Sprintf("FileAttr(%d)", test.number),
				fmt.Sprintf("FileAttr(%d, 1)", test.number),
			} {
				got, err := evalFileIOBuiltin(t, ctx, source).Int64()
				if err != nil || got != test.want {
					t.Fatalf("%s = %d, %v; want %d", source, got, err, test.want)
				}
			}
		})
	}
}

func TestBuiltinFileNumberCoercionFailuresMapToBadFileNumber(t *testing.T) {
	ctx, _ := newFileIOContext()
	for _, source := range []string{
		"EOF(Null)",
		"LOF(\"not-a-number\")",
		"Loc(32768)",
		"Seek(32768)",
		"FileAttr(32768)",
	} {
		_, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source))
		if err == nil {
			t.Errorf("%s: expected invalid Integer file-number coercion", source)
			continue
		}
		if !errors.Is(err, ErrBadFileNumber) {
			t.Errorf("%s error = %v; want ErrBadFileNumber (MS-VBAL error 52)", source, err)
		}
		if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 52 {
			t.Errorf("%s mapped error = %#v; want VBA error 52", source, mapped)
		}
	}
}

func TestFileStatementNumberCoercionUsesIntegerAndMapsError52(t *testing.T) {
	for _, source := range []string{
		`Open "statement-number.dat" For Binary As #32768`,
		`Close #32768`,
		`Seek #32768, 1`,
		`Lock #32768`,
		`Unlock #32768`,
		`Get #32768, 1`,
		`Put #32768, 1`,
		`Print #32768, "x"`,
		`Write #32768, "x"`,
		`Input #32768, value`,
		`Line Input #32768, value`,
		`Width #32768, 80`,
	} {
		t.Run(source, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			err := executeFileSourceResultForTest(ctx, source)
			if err == nil {
				t.Fatal("expected file-number Integer coercion failure")
			}
			if !errors.Is(err, ErrBadFileNumber) {
				t.Fatalf("error = %v; want ErrBadFileNumber", err)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 52 {
				t.Fatalf("mapped error = %#v; want VBA error 52", mapped)
			}
		})
	}
}

func TestFileAttrValidatesArgumentsAndUnsupportedReturnTypes(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["fileattr-input.dat"] = &memoryVBAStream{data: []byte("input")}
	if err := ctx.OpenFileNumber(106, "fileattr-input.dat", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		"FileAttr()",
		"FileAttr(106, 1, 2)",
		"FileAttr(0)",
		"FileAttr(106, 2)",
		"FileAttr(106, Null)",
	} {
		if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, source)); err == nil {
			t.Errorf("%s should fail", source)
		}
	}
	if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "FileAttr(107)")); err == nil {
		t.Fatal("FileAttr on a closed file number should fail")
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FileAttr(106, 1.4)").Int64(); err != nil || got != 1 {
		t.Fatalf("FileAttr(106, 1.4) = %d, %v; want Integer coercion to 1", got, err)
	}
}

// Source: internal/interpreter/builtin_file_io_open_path_errors_test.go
type openFailureFileSystem struct {
	*testFileSystem
	openErr  error
	nilStream bool
}

func (p *openFailureFileSystem) OpenFile(string, VBAFileMode, VBAFileAccess) (VBAFileStream, error) {
	if p.nilStream {
		return nil, nil
	}
	return nil, p.openErr
}

func TestOpenRejectsNilProviderStreamWithoutRegisteringFileNumber(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	provider := &openFailureFileSystem{
		testFileSystem: filesystemFixture(),
		nilStream:      true,
	}
	ctx.SetFileSystem(provider)

	err := ctx.OpenFileNumber(240, "nil-stream.dat", VBAFileBinary, VBAFileReadWrite)
	if err == nil || !strings.Contains(err.Error(), "provider returned a nil stream") {
		t.Fatalf("OpenFileNumber error = %v; want nil-stream provider error", err)
	}
	if ctx.openFiles[240] != nil {
		t.Fatalf("nil provider stream registered file number 240: %#v", ctx.openFiles[240])
	}
}

func TestOpenPreservesMissingFileAndMissingPathClassification(t *testing.T) {
	tests := []struct {
		name       string
		providerErr error
		wantNumber int
		wantDesc   string
		wantCause  error
	}{
		{
			name:        "file missing",
			providerErr: fs.ErrNotExist,
			wantNumber:  53,
			wantDesc:    "File not found",
			wantCause:   fs.ErrNotExist,
		},
		{
			name:        "path missing",
			providerErr: ErrPathNotFound,
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
		{
			name:        "wrapped path missing",
			providerErr: fmt.Errorf("adapter open: %w", ErrPathNotFound),
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
		{
			name:        "joined path missing",
			providerErr: errors.Join(errors.New("open failed"), ErrPathNotFound),
			wantNumber:  76,
			wantDesc:    "Path not found",
			wantCause:   ErrPathNotFound,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(&openFailureFileSystem{
				testFileSystem: filesystemFixture(),
				openErr:        test.providerErr,
			})

			err := ctx.OpenFileNumber(1, "missing/file.txt", VBAFileInput, VBAFileRead)
			if err == nil {
				t.Fatal("OpenFileNumber unexpectedly succeeded")
			}
			if !errors.Is(err, test.wantCause) {
				t.Fatalf("Open error %v does not retain provider cause %v", err, test.wantCause)
			}

			mapped := MapExecutionError(err)
			if mapped == nil || mapped.Number != test.wantNumber || mapped.Description != test.wantDesc {
				t.Fatalf("mapped error = %#v, want (%d, %q)", mapped, test.wantNumber, test.wantDesc)
			}
			if ctx.openFiles[1] != nil {
				t.Fatal("failed Open left a file number registered")
			}
		})
	}
}

// Source: internal/interpreter/builtin_file_io_sequential_buffer_test.go
type sizedMemoryVBAStream struct {
	*memoryVBAStream
	bufferSize int
	bufferErr  error
	closeErr   error
}

func (s *sizedMemoryVBAStream) SetSequentialBufferSize(size int) error {
	if s.bufferErr != nil {
		return s.bufferErr
	}
	s.bufferSize = size
	return nil
}

func (s *sizedMemoryVBAStream) Close() error {
	if s.closeErr != nil {
		return s.closeErr
	}
	return s.memoryVBAStream.Close()
}

type sequentialBufferTestFileSystem struct {
	*testFileSystem
	stream *sizedMemoryVBAStream
}

func (fs *sequentialBufferTestFileSystem) OpenFile(_ string, mode VBAFileMode, _ VBAFileAccess) (VBAFileStream, error) {
	if fs.stream == nil || fs.stream.closed {
		fs.stream = &sizedMemoryVBAStream{memoryVBAStream: &memoryVBAStream{}}
	}
	if mode == VBAFileOutput {
		fs.stream.data, fs.stream.pos = nil, 0
	}
	return fs.stream, nil
}

func TestOpenSequentialLenConfiguresProviderBufferFromSource(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{"Input", `Open "input.txt" For Input As #1 Len = 17`},
		{"Output", `Open "output.txt" For Output As #2 Len = 33`},
		{"Append", `Open "append.txt" For Append As #3 Len = 65`},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := &sequentialBufferTestFileSystem{
				testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(provider)

			executeFileSource(t, ctx, test.source)

			if provider.stream == nil {
				t.Fatal("provider did not create a stream")
			}
			var want int
			switch test.name {
			case "Input":
				want = 17
			case "Output":
				want = 33
			case "Append":
				want = 65
			}
			if provider.stream.bufferSize != want {
				t.Fatalf("provider buffer size = %d, want %d", provider.stream.bufferSize, want)
			}
			if ctx.openFiles[testFileNumber(test.name)] == nil {
				t.Fatal("successful Open did not register its file number")
			}
			if err := ctx.CloseAllFiles(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func testFileNumber(mode string) int {
	switch mode {
	case "Input":
		return 1
	case "Output":
		return 2
	default:
		return 3
	}
}

func TestOpenSequentialLenRequiresOptionalProviderCapabilityAndClosesStream(t *testing.T) {
	ctx, provider := newFileIOContext()
	err := executeFileSourceResultForTest(ctx, `Open "input.txt" For Input As #71 Len = 16`)
	if err == nil {
		t.Fatal("sequential Len must fail when stream does not implement buffer sizing")
	}
	if ctx.openFiles[71] != nil {
		t.Fatal("unsupported sequential Len left a file number registered")
	}
	if stream := provider.files["input.txt"]; stream == nil || !stream.closed {
		t.Fatal("unsupported sequential Len did not close the newly opened stream")
	}
}

func TestOpenSequentialLenProviderFailureClosesStreamAndPreservesCause(t *testing.T) {
	hostErr := errors.New("buffer configuration failed")
	provider := &sequentialBufferTestFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
		stream: &sizedMemoryVBAStream{
			memoryVBAStream: &memoryVBAStream{},
			bufferErr:       hostErr,
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	err := executeFileSourceResultForTest(ctx, `Open "output.txt" For Output As #72 Len = 128`)
	if err == nil {
		t.Fatal("provider buffer sizing failure should be returned")
	}
	if !errors.Is(err, hostErr) {
		t.Fatalf("Open error %v does not preserve provider cause", err)
	}
	if ctx.openFiles[72] != nil {
		t.Fatal("failed buffer configuration left a file number registered")
	}
	if !provider.stream.closed {
		t.Fatal("failed buffer configuration did not close the stream")
	}
}

func TestOpenSequentialLenValidatesRangeBeforeOpening(t *testing.T) {
	ctx, provider := newFileIOContext()
	err := executeFileSourceResultForTest(ctx, `Open "input.txt" For Input As #73 Len = 32768`)
	if err == nil {
		t.Fatal("sequential Len=32768 should exceed the VBA 32767 limit")
	}
	if ctx.openFiles[73] != nil {
		t.Fatal("invalid sequential Len left a file number registered")
	}
	if stream := provider.files["input.txt"]; stream != nil && stream.closed {
		t.Fatal("invalid Len should be rejected before opening the stream")
	}
}

func TestOpenSequentialLenPreservesConfigurationAndCloseFailures(t *testing.T) {
	bufferErr := errors.New("buffer configuration failed")
	closeErr := errors.New("stream close failed")
	stream := &sizedMemoryVBAStream{
		memoryVBAStream: &memoryVBAStream{},
		bufferErr:       bufferErr,
		closeErr:        closeErr,
	}
	provider := &sequentialBufferTestFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
		stream:         stream,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.SetFileSystem(provider)

	err := executeFileSourceResultForTest(ctx, `Open "output.txt" For Output As #74 Len = 256`)
	if err == nil {
		t.Fatal("expected buffer configuration and close failures")
	}
	if !errors.Is(err, bufferErr) || !errors.Is(err, closeErr) {
		t.Fatalf("Open error %v does not preserve both provider failures", err)
	}
	if ctx.openFiles[74] == nil {
		t.Fatal("failed Close should leave the stream registered for retry")
	}

	stream.bufferErr = nil
	stream.closeErr = nil
	if err := ctx.CloseFileNumber(74); err != nil {
		t.Fatalf("retry Close after provider recovery: %v", err)
	}
	if ctx.openFiles[74] != nil {
		t.Fatal("successful retry Close did not release the file number")
	}
}

// Source: internal/interpreter/builtin_file_io_test.go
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
	if ctx.openFiles[3] != nil {
		t.Fatal("unsupported restrictive lock must not register a file number")
	}

	// Exercise the same capability failure through the VBA Open statement so
	// parser/interpreter integration cannot silently discard a restrictive
	// Lock clause when the host provider lacks the optional interface.
	sourceCtx := NewEvaluationContext(semantic.ModuleOptions{})
	sourceProvider := &legacyMemoryIOFileSystem{
		testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
	}
	sourceCtx.SetFileSystem(sourceProvider)
	err := executeFileSourceResultForTest(sourceCtx,
		`Open "legacy-restrictive-lock.txt" For Binary Access Read Lock Read As #4`)
	if err == nil {
		t.Fatal("source Open with restrictive Lock must fail for a legacy provider")
	}
	if sourceProvider.stream != nil {
		t.Fatal("unsupported restrictive Lock must fail before provider stream creation")
	}
	if sourceCtx.openFiles[4] != nil {
		t.Fatal("failed source Open with restrictive Lock registered a file number")
	}
}

func TestOpenAccessModeRestrictionsMatchVBASpecification(t *testing.T) {
	ctx, fs := newFileIOContext()
	// The matrix tests access validation, not path existence. Seed the one
	// Input-mode path because VBA Input requires an existing file.
	fs.files["Input Read"] = &memoryVBAStream{}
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
	if got, want := string(fs.files["out.txt"].data), "alphabeta\r\n 42 \r\n"; got != want {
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

// Route the optional locking open through the short-write wrapper as well;
// the promoted memory provider method would otherwise bypass instrumentation.
func (fs *shortWriteFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fs.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fs.memoryIOFileSystem.lockModes == nil {
		fs.memoryIOFileSystem.lockModes = make(map[string]VBAFileLock)
	}
	fs.memoryIOFileSystem.lockModes[path] = lock
	return stream, nil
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

// Explicitly implement the optional locking interface so its promoted method
// cannot bypass this test provider's OpenFile instrumentation.
func (fs *closeTrackingFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	return fs.OpenFile(path, mode, access)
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

// OpenFileWithLock must pass through OpenFile so the rewind failure wrapper
// is retained when Context opens a file using the lock-aware filesystem API.
func (fs *failingRewindFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fs.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fs.memoryIOFileSystem.lockModes == nil {
		fs.memoryIOFileSystem.lockModes = make(map[string]VBAFileLock)
	}
	fs.memoryIOFileSystem.lockModes[path] = lock
	return stream, nil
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

// OpenFileWithLock must preserve the Size-failure wrapper just like OpenFile;
// the promoted memory provider method would otherwise bypass this fixture.
func (fsys *permissionSizeFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fsys.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fsys.memoryIOFileSystem.lockModes == nil {
		fsys.memoryIOFileSystem.lockModes = make(map[string]VBAFileLock)
	}
	fsys.memoryIOFileSystem.lockModes[path] = lock
	return stream, nil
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

// Truncate forwards the optional resizer capability through this test wrapper,
// allowing Seek to reach the injected provider Seek error after file extension.
func (s *hostFailureFileStream) Truncate(size int64) error {
	resizer, ok := s.VBAFileStream.(VBAFileStreamResizer)
	if !ok {
		return fmt.Errorf("underlying stream does not support resize")
	}
	return resizer.Truncate(size)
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

// OpenFileWithLock must route through this fixture's OpenFile override;
// otherwise the promoted memoryIOFileSystem method bypasses host-failure
// injection and returns an unwrapped stream.
func (fsys *hostFailureFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fsys.OpenFile(path, mode, access)
	if err != nil {
		return nil, err
	}
	if fsys.memoryIOFileSystem.lockModes == nil {
		fsys.memoryIOFileSystem.lockModes = make(map[string]VBAFileLock)
	}
	fsys.memoryIOFileSystem.lockModes[path] = lock
	return stream, nil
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
Lock #52, 2 To 5
Unlock #52, 2 To 5`)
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
			// Unquoted fields now preserve CR/LF as payload until comma.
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
	base.files["input-read-error.txt"] = &memoryVBAStream{data: []byte("abc\n")}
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


func TestInputFieldRewindClearsDeferredEOFFromLookahead(t *testing.T) {
	tests := []struct {
		name       string
		prefix     string
		targetKind runtime.Kind
	}{
		{name: "quoted string", prefix: "\"first\"\r", targetKind: runtime.StringKind},
		{name: "numeric field", prefix: "17\r", targetKind: runtime.DoubleKind},
		{name: "unquoted string", prefix: "first\r", targetKind: runtime.StringKind},
	}
	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, base := newFileIOContext()
			fileName := fmt.Sprintf("input-rewind-deferred-eof-%d.txt", i)
			base.files[fileName] = &memoryVBAStream{data: []byte(test.prefix + "next,23")}
			number := 44 + i
			if err := ctx.OpenFileNumber(number, fileName, VBAFileInput, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			file := ctx.openFiles[number]
			// The first byte after CR is returned together with EOF. Input #
			// must rewind that lookahead and clear its deferred EOF.
			file.stream = &inputReadErrorWithDataStream{
				VBAFileStream: file.stream,
				failOnRead:    len(test.prefix) + 1,
				err:           io.EOF,
			}
			if _, err := ctx.readInputFieldFileNumber(number, test.targetKind); err != nil {
				t.Fatalf("first Input field = error %v; want no error", err)
			}
			second, err := ctx.readInputFieldFileNumber(number, runtime.StringKind)
			if err != nil {
				t.Fatalf("second Input field after CR lookahead rewind = %v; want no error", err)
			}
			if got, _ := second.Text(); got != "next" {
				t.Fatalf("second Input field = %q; want next", got)
			}
		})
	}
}

func TestInputUnquotedStringConsumesThroughCommaAcrossPhysicalLines(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-unquoted-multiline.txt"] = &memoryVBAStream{data: []byte("first\r\nsecond,tail,")}
	if err := ctx.OpenFileNumber(47, "input-unquoted-multiline.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.readInputFieldFileNumber(47, runtime.StringKind)
	if err != nil {
		t.Fatalf("first unquoted field = %v; want no error", err)
	}
	if got, _ := first.Text(); got != "first\r\nsecond" {
		t.Fatalf("first unquoted field = %q; want physical line ending preserved through comma", got)
	}
	second, err := ctx.readInputFieldFileNumber(47, runtime.StringKind)
	if err != nil {
		t.Fatalf("second unquoted field = %v; want no error", err)
	}
	if got, _ := second.Text(); got != "tail" {
		t.Fatalf("second unquoted field = %q; want tail", got)
	}
}

func TestInputUnquotedStringRequiresCommaTerminator(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["input-unquoted-no-comma.txt"] = &memoryVBAStream{data: []byte("unterminated")}
	if err := ctx.OpenFileNumber(48, "input-unquoted-no-comma.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.readInputFieldFileNumber(48, runtime.StringKind); !errors.Is(err, ErrInputPastEnd) {
		t.Fatalf("unterminated unquoted field error = %v; want ErrInputPastEnd", err)
	}
}

func TestInputNumericFieldRequiresTerminatingCharacter(t *testing.T) {
	t.Run("EOF after final digit is input past end", func(t *testing.T) {
		ctx, base := newFileIOContext()
		base.files["input-numeric-eof.txt"] = &memoryVBAStream{data: []byte("17")}
		if err := ctx.OpenFileNumber(49, "input-numeric-eof.txt", VBAFileInput, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		if _, err := ctx.readInputFieldFileNumber(49, runtime.DoubleKind); !errors.Is(err, ErrInputPastEnd) {
			t.Fatalf("numeric field error = %v; want ErrInputPastEnd", err)
		}
	})

	t.Run("comma terminates numeric field and preserves next field", func(t *testing.T) {
		ctx, base := newFileIOContext()
		base.files["input-numeric-delimiter.txt"] = &memoryVBAStream{data: []byte("17,tail,")}
		if err := ctx.OpenFileNumber(50, "input-numeric-delimiter.txt", VBAFileInput, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		value, err := ctx.readInputFieldFileNumber(50, runtime.DoubleKind)
		if err != nil {
			t.Fatalf("numeric field = %v; want no error", err)
		}
		if got, _ := value.Float64(); got != 17 {
			t.Fatalf("numeric field = %v; want 17", got)
		}
		next, err := ctx.readInputFieldFileNumber(50, runtime.StringKind)
		if err != nil {
			t.Fatalf("following String field = %v; want no error", err)
		}
		if got, _ := next.Text(); got != "tail" {
			t.Fatalf("following String field = %q; want tail", got)
		}
	})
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
	base.files["input-transient-empty.txt"] = &memoryVBAStream{data: []byte("ok\n")}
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
	base.files["input-seek-state.txt"] = &memoryVBAStream{data: []byte("abc\n")}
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
	if got, want := string(fs.files["wrapped-layout.txt"].data), "    \r\n  q"; got != want {
		t.Fatalf("wrapped spacing/Tab output = %q, want %q", got, want)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

func TestVBAPrintSpcPreservesSpacesAcrossWidthWrap(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(44, "spc-width-wrap.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFileWidthNumber(44, 4); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(44, "abc", false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WritePrintSpacesFileNumber(44, 2); err != nil {
		t.Fatal(err)
	}
	if err := ctx.WriteLineFileNumber(44, "q", false); err != nil {
		t.Fatal(err)
	}
	if got, want := string(fs.files["spc-width-wrap.txt"].data), "abc \r\n q"; got != want {
		t.Fatalf("Spc crossing Width boundary = %q, want %q", got, want)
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
	ctx, fs := newFileIOContext()
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom, VBAFileInput} {
		number := int(mode) + 80
		name := fmt.Sprintf("print-mode-%d", mode)
		if mode == VBAFileInput {
			// Input mode requires an existing file; seed the in-memory
			// filesystem so this test reaches Print's mode validation.
			fs.files[name] = &memoryVBAStream{}
		}
		if err := ctx.OpenFileNumber(number, name, mode, map[VBAFileMode]VBAFileAccess{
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

	// Binary ReadWrite is a valid Line Input source (covered by the
	// Binary/ReadWrite matrix test); only modes without sequential line-read
	// semantics belong in this rejection table.
	for _, mode := range []VBAFileMode{VBAFileOutput, VBAFileAppend, VBAFileRandom} {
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

func TestWritePrintSpacesFileNumberRejectsUnrepresentableCountWithoutMutation(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["spc-overflow.txt"] = &memoryVBAStream{}
	if err := ctx.OpenFileNumber(57, "spc-overflow.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[57]
	file.lineColumn = 5
	if err := ctx.WritePrintSpacesFileNumber(57, int64(^uint64(0)>>1)); !errors.Is(err, runtime.ErrOverflow) {
		t.Fatalf("Spc overflow error = %v, want runtime.ErrOverflow", err)
	}
	if file.lineColumn != 5 {
		t.Fatalf("line column after rejected Spc = %d, want 5", file.lineColumn)
	}
	if len(fs.files["spc-overflow.txt"].data) != 0 {
		t.Fatalf("Spc overflow wrote bytes: %v", fs.files["spc-overflow.txt"].data)
	}
	if position := fs.files["spc-overflow.txt"].pos; position != 0 {
		t.Fatalf("stream position after rejected Spc = %d, want 0", position)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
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
			ctx, fs := newFileIOContext()
			fs.files["invalid-line-read-count.txt"] = &memoryVBAStream{}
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
				// The in-memory provider positions Append streams at EOF. Move
				// away from EOF before installing the faulty SeekEnd wrapper so
				// its non-moving behavior is observably incorrect.
				if _, err := stream.Seek(0, io.SeekStart); err != nil {
					t.Fatalf("position underlying stream before wrapping: %v", err)
				}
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

	t.Run("Binary Loc retains last completed boundary after Seek", func(t *testing.T) {
		ctx, _ := newContextWithData("loc-binary.dat", bytes.Repeat([]byte{'B'}, 300))
		if err := ctx.OpenFileNumber(92, "loc-binary.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		position := int64(129)
		if _, err := ctx.SeekFileNumber(92, &position); err != nil {
			t.Fatal(err)
		}
		if got, err := ctx.Loc(92); err != nil || got != 0 {
			t.Fatalf("Loc(Binary after Seek to byte 129) = %d, %v; want last completed Get/Put position 0", got, err)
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
			t.Fatalf("Loc after Seek following Binary Get = %d, %v; want last completed Get position 3", got, err)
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

type strictEOFVBAStream struct {
	VBAFileStream
}

func (s strictEOFVBAStream) Read(p []byte) (int, error) {
	position, err := s.VBAFileStream.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	size, err := s.VBAFileStream.Size()
	if err != nil {
		return 0, err
	}
	if position >= size {
		return 0, io.EOF
	}
	remaining := size - position
	if remaining < int64(len(p)) {
		n, readErr := s.VBAFileStream.Read(p[:int(remaining)])
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return n, readErr
		}
		return n, io.EOF
	}
	return s.VBAFileStream.Read(p)
}

func TestRandomLOFEOFAndPositionQueriesAtPartialAndBeyondEOF(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-lof-eof-position.dat"
	fs.files[path] = &memoryVBAStream{data: []byte("ABCDEF")}
	if err := ctx.OpenFileNumber(86, path, VBAFileRandom, VBAFileRead); err != nil {
		t.Fatal(err)
	}
	// The in-memory filesystem stream zero-fills reads at EOF. Wrap it with
	// strict io.Reader EOF behavior so this test exercises a physical short read.
	file := ctx.openFiles[86]
	file.stream = strictEOFVBAStream{VBAFileStream: file.stream}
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
	if got, err := ctx.EOF(86); err != nil || !got {
		t.Fatalf("EOF after Seek beyond byte length = %v, %v; want true because the preceding Random Get was incomplete", got, err)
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
	if err := ctx.OpenFileNumber(88, path, VBAFileBinary, VBAFileRead); err != nil {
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

func TestSequentialLineInputEOFTracksConsumedLineTerminators(t *testing.T) {
	tests := []struct {
		name       string
		contents   string
		lines      []string
		wantEOF    []bool
		wantEmptyReadError bool
	}{
		{name: "empty file", contents: "", wantEmptyReadError: true, wantEOF: []bool{true}},
		{name: "unterminated final line", contents: "tail", lines: []string{"tail"}, wantEOF: []bool{true}},
		{name: "LF terminated final line", contents: "tail\n", lines: []string{"tail"}, wantEOF: []bool{true}},
		{name: "CR terminated final line", contents: "tail\r", lines: []string{"tail"}, wantEOF: []bool{true}},
		{name: "CR lookahead preserves next line", contents: "first\rsecond", lines: []string{"first", "second"}, wantEOF: []bool{false, true}},
		{name: "empty line before remaining data", contents: "\nnext", lines: []string{"", "next"}, wantEOF: []bool{false, true}},
	}
	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := fmt.Sprintf("sequential-line-eof-%d.txt", i)
			fs.files[path] = &memoryVBAStream{data: []byte(test.contents)}
			if err := ctx.OpenFileNumber(201+i, path, VBAFileInput, VBAFileRead); err != nil {
				t.Fatal(err)
			}
			if got, err := ctx.EOF(201 + i); err != nil || got != (len(test.contents) == 0) {
				t.Fatalf("initial EOF = %v, %v; want %v", got, err, len(test.contents) == 0)
			}
			for lineIndex, wantLine := range test.lines {
				got, err := ctx.ReadLineFileNumber(201 + i)
				if err != nil || got != wantLine {
					t.Fatalf("Line Input %d = %q, %v; want %q", lineIndex, got, err, wantLine)
				}
				if eof, err := ctx.EOF(201 + i); err != nil || eof != test.wantEOF[lineIndex] {
					t.Fatalf("EOF after line %d = %v, %v; want %v", lineIndex, eof, err, test.wantEOF[lineIndex])
				}
			}
			if test.wantEmptyReadError {
				if _, err := ctx.ReadLineFileNumber(201 + i); !errors.Is(err, io.EOF) {
					t.Fatalf("Line Input on empty file = %v; want io.EOF", err)
				}
			}
			if err := ctx.CloseFileNumber(201 + i); err != nil {
				t.Fatal(err)
			}
		})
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
	ctx, fs := newFileIOContext()
	// Input mode requires the provider to expose an existing file. Seed the
	// stream before opening so this test reaches the negative Size validation.
	fs.files["negative-size.txt"] = &memoryVBAStream{}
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

func TestRandomSeekPastEOFDoesNotExtendReadOnlyFileOrSetEOF(t *testing.T) {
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
	// In Random mode, EOF is based on the last Get, not the current
	// position. Seeking beyond the end alone is not an incomplete Get.
	if got, err := ctx.EOF(95); err != nil || got {
		t.Fatalf("EOF after Random Seek beyond file = %v, %v; want false until an incomplete Get", got, err)
	}
	if _, err := ctx.GetFileRecord(95, 3); !errors.Is(err, io.EOF) {
		t.Fatalf("GetFileRecord(3) = %v; want io.EOF", err)
	}
	if got, err := ctx.EOF(95); err != nil || !got {
		t.Fatalf("EOF after incomplete Random Get = %v, %v; want true", got, err)
	}
	if got, err := ctx.LOF(95); err != nil || got != 6 {
		t.Fatalf("LOF after failed read = %d, %v; want unchanged 6", got, err)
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
			// EOF remains True for a sequential Output file by VBA
			// definition; Binary mode tracks the last Get attempt instead.
			wantEOF := tt.mode == VBAFileOutput
			if got, err := ctx.EOF(96 + i); err != nil || got != wantEOF {
				t.Fatalf("EOF at newly extended byte position = %v, %v; want %v", got, err, wantEOF)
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

// A Random Put may have written its payload before record-extent growth fails.
// The payload and Loc remain committed; the failed extension must not be
// mistaken for a fully consumed record or silently rolled back.
func TestRandomPutRetainsWrittenPayloadWhenRecordExtensionFails(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "random-put-record-extension-failure.dat"
	stream := &memoryVBAStream{data: []byte("ABCD")}
	fs.files[path] = stream
	if err := ctx.OpenFileNumber(180, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(180, 4); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[180]
	file.lastLoc = 1
	file.lastGetIncomplete = true
	resizeErr := errors.New("record extent resize failed")
	file.stream = &failingVBAStreamResizer{memoryVBAStream: stream, err: resizeErr}

	err := ctx.PutFileRecord(180, 2, []byte{7, 8})
	if !errors.Is(err, resizeErr) {
		t.Fatalf("PutFileRecord error = %v, want resize error", err)
	}
	if got, want := stream.data, []byte("ABCD\x07\x08"); !bytes.Equal(got, want) {
		t.Fatalf("file bytes = %v, want %v", got, want)
	}
	if got, locErr := ctx.Loc(180); locErr != nil || got != 2 {
		t.Fatalf("Random Loc after accepted payload = %d, %v; want 2", got, locErr)
	}
	if !file.lastGetIncomplete {
		t.Fatal("failed Put changed EOF state from the preceding incomplete Get")
	}
	if cursor, seekErr := stream.Seek(0, io.SeekCurrent); seekErr != nil || cursor != 6 {
		t.Fatalf("cursor after failed record extension = %d, %v; want payload end 6", cursor, seekErr)
	}
	if got, sizeErr := ctx.LOF(180); sizeErr != nil || got != 6 {
		t.Fatalf("LOF after failed record extension = %d, %v; want actual payload size 6", got, sizeErr)
	}
}

func TestSeekPastEOFRespectsModeAccessMatrix(t *testing.T) {
	tests := []struct {
		name       string
		mode       VBAFileMode
		access     VBAFileAccess
		recordLen  int
		wantSize   int32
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


func TestWritePrintSpacesFileNumberRejectsOversizedAllocation(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := ctx.OpenFileNumber(56, "spc-width-overflow.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetFileWidthNumber(56, 80); err != nil {
		t.Fatal(err)
	}
	const maxInt64 = int64(^uint64(0) >> 1)
	if err := ctx.WritePrintSpacesFileNumber(56, maxInt64); !errors.Is(err, runtime.ErrOverflow) {
		t.Fatalf("Spc(MaxInt64) with Width 80 = %v, want overflow before allocation", err)
	}
	if got := len(fs.files["spc-width-overflow.txt"].data); got != 0 {
		t.Fatalf("Spc(MaxInt64) wrote %d bytes before rejecting allocation, want 0", got)
	}
	if got := ctx.openFiles[56].lineColumn; got != 0 {
		t.Fatalf("line column after rejected Spc = %d, want 0", got)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatal(err)
	}
}

func TestVBAPrintSpcWidthWrappingAndTabAtCurrentColumn(t *testing.T) {
	t.Run("Spc preserves requested spaces across line wrapping", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		if err := ctx.OpenFileNumber(121, "spc-width-wrap.txt", VBAFileOutput, VBAFileWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetFileWidthNumber(121, 4); err != nil {
			t.Fatal(err)
		}
		if err := ctx.WritePrintSpacesFileNumber(121, 5); err != nil {
			t.Fatal(err)
		}
		if got, want := string(fs.files["spc-width-wrap.txt"].data), "    \r\n "; got != want {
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
	ctx, _ := newFileIOContext()
	var order []int
	if err := ctx.OpenFileNumber(10, "second", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(2, "first", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	// Inject close behavior on the registered streams directly. This keeps
	// the test independent of optional filesystem interface dispatch and
	// ensures both failures are observed by CloseAllFiles.
	for _, number := range []int{2, 10} {
		file := ctx.openFiles[number]
		file.stream = &closeTrackingStream{
			VBAFileStream: file.stream,
			number:        number,
			order:         &order,
			fail:          true,
		}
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
// and Append pass a whole-file lock to the provider while retaining the exact
// range arguments used by VBA for Lock/Unlock pairing.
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
			requested := vbaFileRange{start: 2, end: 5}
			if len(stream.locks) != 1 {
				t.Fatalf("provider locks = %#v, want exactly one whole-file lock", stream.locks)
			}
			if _, exists := stream.locks[wholeFile]; !exists {
				t.Fatalf("provider lock = %#v, want whole-file key (0, 0)", stream.locks)
			}
			if len(ctx.openFiles[177].locked) != 1 {
				t.Fatalf("interpreter lock bookkeeping = %#v, want requested range", ctx.openFiles[177].locked)
			}
			if _, exists := ctx.openFiles[177].locked[requested]; !exists {
				t.Fatalf("interpreter bookkeeping = %#v, want requested range %#v", ctx.openFiles[177].locked, requested)
			}

			unlockStart, unlockEnd := int64(9), int64(12)
			if err := ctx.UnlockFileNumber(177, &unlockStart, &unlockEnd); err == nil {
				t.Fatal("Unlock with a different range must not release the Lock")
			}
			if len(stream.locks) != 1 || len(ctx.openFiles[177].locked) != 1 {
				t.Fatalf("mismatched Unlock changed state: provider=%#v bookkeeping=%#v", stream.locks, ctx.openFiles[177].locked)
			}
			if err := ctx.UnlockFileNumber(177, &start, &end); err != nil {
				t.Fatalf("Unlock matching range: %v", err)
			}
			if len(stream.locks) != 0 || len(ctx.openFiles[177].locked) != 0 {
				t.Fatalf("whole-file lock remains after matching Unlock: provider=%#v bookkeeping=%#v", stream.locks, ctx.openFiles[177].locked)
			}
			if err := ctx.CloseFileNumber(177); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSequentialFileRangeLocksShareProviderLockUntilAllPairsUnlock(t *testing.T) {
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
			path := "sequential-lock-refcount-" + strings.ToLower(test.name) + ".dat"
			if test.mode == VBAFileInput {
				fs.files[path] = &memoryVBAStream{data: []byte("input")}
			}
			if err := ctx.OpenFileNumber(184, path, test.mode, test.access); err != nil {
				t.Fatal(err)
			}
			firstStart, firstEnd := int64(2), int64(5)
			secondStart, secondEnd := int64(9), int64(12)
			if err := ctx.LockFileNumber(184, &firstStart, &firstEnd); err != nil {
				t.Fatal(err)
			}
			if err := ctx.LockFileNumber(184, &secondStart, &secondEnd); err != nil {
				t.Fatal(err)
			}
			whole := vbaFileRange{}
			first := vbaFileRange{start: 2, end: 5}
			second := vbaFileRange{start: 9, end: 12}
			file := ctx.openFiles[184]
			if len(fs.files[path].locks) != 1 || len(file.locked) != 2 {
				t.Fatalf("after two logical locks: provider=%#v interpreter=%#v", fs.files[path].locks, file.locked)
			}
			if _, ok := fs.files[path].locks[whole]; !ok {
				t.Fatalf("provider did not retain whole-file lock: %#v", fs.files[path].locks)
			}
			if _, ok := file.locked[first]; !ok {
				t.Fatalf("first VBA range missing: %#v", file.locked)
			}
			if _, ok := file.locked[second]; !ok {
				t.Fatalf("second VBA range missing: %#v", file.locked)
			}
			if err := ctx.UnlockFileNumber(184, &firstStart, &firstEnd); err != nil {
				t.Fatal(err)
			}
			if len(fs.files[path].locks) != 1 || len(file.locked) != 1 {
				t.Fatalf("first Unlock released shared provider lock: provider=%#v interpreter=%#v", fs.files[path].locks, file.locked)
			}
			if err := ctx.UnlockFileNumber(184, &secondStart, &secondEnd); err != nil {
				t.Fatal(err)
			}
			if len(fs.files[path].locks) != 0 || len(file.locked) != 0 {
				t.Fatalf("last Unlock retained provider/bookkeeping state: provider=%#v interpreter=%#v", fs.files[path].locks, file.locked)
			}
			if err := ctx.CloseFileNumber(184); err != nil {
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

// OpenFileWithLock must wrap the stream too: OpenFileNumberWithLock prefers
// this optional provider capability whenever it is implemented by the
// embedded memory filesystem, bypassing the OpenFile override above.
func (fs *failOnceCloseFileSystem) OpenFileWithLock(path string, mode VBAFileMode, access VBAFileAccess, lock VBAFileLock) (VBAFileStream, error) {
	stream, err := fs.memoryIOFileSystem.OpenFileWithLock(path, mode, access, lock)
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

// TestSequentialFileUnlockAllFailureRetainsCoalescedProviderReferences verifies
// that a failed whole-file UnlockAll does not discard the logical reference
// count shared by multiple VBA ranges in sequential modes.
func TestSequentialFileUnlockAllFailureRetainsCoalescedProviderReferences(t *testing.T) {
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
			path := "sequential-unlock-all-retry-" + strings.ToLower(test.name) + ".dat"
			if test.mode == VBAFileInput {
				fs.files[path] = &memoryVBAStream{data: []byte("input")}
			}
			if err := ctx.OpenFileNumber(185, path, test.mode, test.access); err != nil {
				t.Fatal(err)
			}
			firstStart, firstEnd := int64(2), int64(5)
			secondStart, secondEnd := int64(9), int64(12)
			if err := ctx.LockFileNumber(185, &firstStart, &firstEnd); err != nil {
				t.Fatal(err)
			}
			if err := ctx.LockFileNumber(185, &secondStart, &secondEnd); err != nil {
				t.Fatal(err)
			}

			file := ctx.openFiles[185]
			base := file.stream
			whole := vbaFileRange{}
			if got := file.lockedProviderRefs[whole]; got != 2 {
				t.Fatalf("coalesced provider references = %d, want 2; refs=%#v", got, file.lockedProviderRefs)
			}
			if len(fs.files[path].locks) != 1 {
				t.Fatalf("provider locks = %#v, want one whole-file lock", fs.files[path].locks)
			}

			providerErr := errors.New("sequential UnlockAll failed")
			file.stream = failingVBAFileRangeLocker{VBAFileStream: base, unlockAllErr: providerErr}
			if err := ctx.UnlockFileNumber(185, nil, nil); !errors.Is(err, providerErr) {
				t.Fatalf("UnlockAll = %v, want provider error", err)
			}
			if len(file.locked) != 2 || file.lockedProviderRefs[whole] != 2 || len(fs.files[path].locks) != 1 {
				t.Fatalf("failed UnlockAll changed state: logical=%#v refs=%#v provider=%#v", file.locked, file.lockedProviderRefs, fs.files[path].locks)
			}

			file.stream = base
			if err := ctx.UnlockFileNumber(185, nil, nil); err != nil {
				t.Fatalf("retry UnlockAll: %v", err)
			}
			if len(file.locked) != 0 || len(file.lockedProviderRefs) != 0 || len(fs.files[path].locks) != 0 {
				t.Fatalf("successful UnlockAll retained state: logical=%#v refs=%#v provider=%#v", file.locked, file.lockedProviderRefs, fs.files[path].locks)
			}
			if err := ctx.CloseFileNumber(185); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestCloseFailureAndRetryPreserveMultipleVBAAndProviderLocks covers Close
// retry with multiple logical ranges, including sequential modes that coalesce
// those ranges into one provider whole-file lock.
func TestCloseFailureAndRetryPreserveMultipleVBAAndProviderLocks(t *testing.T) {
	tests := []struct {
		name   string
		mode   VBAFileMode
		access VBAFileAccess
	}{
		{name: "Binary", mode: VBAFileBinary, access: VBAFileReadWrite},
		{name: "Input", mode: VBAFileInput, access: VBAFileRead},
		{name: "Output", mode: VBAFileOutput, access: VBAFileWrite},
		{name: "Append", mode: VBAFileAppend, access: VBAFileWrite},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "close-multiple-lock-retry-" + strings.ToLower(test.name) + ".dat"
			stream := &memoryVBAStream{}
			if test.mode == VBAFileInput {
				stream.data = []byte("input")
			}
			fs.files[path] = stream
			if err := ctx.OpenFileNumber(186, path, test.mode, test.access); err != nil {
				t.Fatal(err)
			}
			firstStart, firstEnd := int64(2), int64(5)
			secondStart, secondEnd := int64(9), int64(12)
			if err := ctx.LockFileNumber(186, &firstStart, &firstEnd); err != nil {
				t.Fatal(err)
			}
			if err := ctx.LockFileNumber(186, &secondStart, &secondEnd); err != nil {
				t.Fatal(err)
			}

			file := ctx.openFiles[186]
			first := vbaFileRange{start: firstStart, end: firstEnd}
			second := vbaFileRange{start: secondStart, end: secondEnd}
			if len(file.locked) != 2 {
				t.Fatalf("logical locks = %#v, want two ranges", file.locked)
			}
			wantProviderLocks := 2
			if test.mode == VBAFileInput || test.mode == VBAFileOutput || test.mode == VBAFileAppend {
				wantProviderLocks = 1
				if got := file.lockedProviderRefs[vbaFileRange{}]; got != 2 {
					t.Fatalf("whole-file provider references = %d, want 2; refs=%#v", got, file.lockedProviderRefs)
				}
			}
			if got := len(fs.files[path].locks); got != wantProviderLocks {
				t.Fatalf("provider locks before Close = %d, want %d: %#v", got, wantProviderLocks, fs.files[path].locks)
			}

			providerErr := errors.New("Close failed before releasing multiple locks")
			file.stream = &failOnceCloseVBAFileStream{VBAFileStream: file.stream, closeErr: providerErr}
			if err := ctx.CloseFileNumber(186); !errors.Is(err, providerErr) {
				t.Fatalf("first Close = %v, want provider error", err)
			}
			if ctx.openFiles[186] != file {
				t.Fatal("failed Close must retain the registered file")
			}
			if _, ok := file.locked[first]; !ok {
				t.Fatalf("failed Close lost first logical lock: %#v", file.locked)
			}
			if _, ok := file.locked[second]; !ok {
				t.Fatalf("failed Close lost second logical lock: %#v", file.locked)
			}
			if got := len(fs.files[path].locks); got != wantProviderLocks {
				t.Fatalf("failed Close changed provider locks = %d, want %d: %#v", got, wantProviderLocks, fs.files[path].locks)
			}

			if err := ctx.CloseFileNumber(186); err != nil {
				t.Fatalf("retry Close: %v", err)
			}
			if ctx.openFiles[186] != nil {
				t.Fatal("successful Close retry must unregister the file")
			}
			if len(file.locked) != 0 || len(file.lockedProviderRefs) != 0 {
				t.Fatalf("successful Close retained logical/provider references: logical=%#v refs=%#v", file.locked, file.lockedProviderRefs)
			}
			if len(fs.files[path].locks) != 0 || !fs.files[path].closed {
				t.Fatalf("successful Close did not release provider resources: locks=%#v closed=%v", fs.files[path].locks, fs.files[path].closed)
			}
		})
	}
}


type fixedSizeVBAFileStream struct {
	VBAFileStream
	size int64
}

func (s *fixedSizeVBAFileStream) Size() (int64, error) {
	return s.size, nil
}

func TestLOFEnforcesVBALongLengthBoundary(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(1, "large.bin", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	original := ctx.openFiles[1].stream
	for _, test := range []struct {
		name    string
		size    int64
		want    int64
		wantErr bool
	}{
		{name: "maximum VBA Long", size: math.MaxInt32, want: math.MaxInt32},
		{name: "one byte above maximum", size: int64(math.MaxInt32) + 1, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx.openFiles[1].stream = &fixedSizeVBAFileStream{VBAFileStream: original, size: test.size}
			value, err := ctx.LOF(1)
			if test.wantErr {
				if err == nil || !strings.Contains(err.Error(), "exceeds VBA Long range") {
					t.Fatalf("LOF error = %v, want VBA Long range error", err)
				}
				if _, builtinErr := ctx.Evaluate(parseFileIOBuiltinExpr(t, "LOF(1)")); builtinErr == nil {
					t.Fatal("LOF builtin accepted a file length above VBA Long maximum")
				}
				return
			}
			if err != nil || int64(value) != test.want {
				t.Fatalf("LOF = %d, %v; want %d", value, err, test.want)
			}
			if got, builtinErr := evalFileIOBuiltin(t, ctx, "LOF(1)").Int64(); builtinErr != nil || got != test.want {
				t.Fatalf("LOF builtin = %d, %v; want %d", got, builtinErr, test.want)
			}
		})
	}
	ctx.openFiles[1].stream = original
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
}


func TestLocAndSeekEnforceVBALongResultBoundary(t *testing.T) {
	t.Run("Loc", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(1, "loc-boundary.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[1]
		for _, test := range []struct {
			name    string
			lastLoc int64
			want    int64
			wantErr bool
		}{
			{name: "maximum VBA Long", lastLoc: math.MaxInt32, want: math.MaxInt32},
			{name: "one above maximum", lastLoc: int64(math.MaxInt32) + 1, wantErr: true},
		} {
			t.Run(test.name, func(t *testing.T) {
				file.lastLoc = test.lastLoc
				// Exercise the published-position path without letting the
				// provider's default cursor overwrite the boundary fixture.
				file.binaryLocPreserved = true
				got, err := ctx.Loc(1)
				if err != nil || got != test.lastLoc {
					t.Fatalf("Loc primitive = %d, %v; want %d", got, err, test.lastLoc)
				}
				value, builtinErr := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Loc(1)"))
				if test.wantErr {
					if builtinErr == nil {
						t.Fatal("Loc builtin accepted a result above VBA Long maximum")
					}
					return
				}
				if builtinErr != nil {
					t.Fatal(builtinErr)
				}
				if got, err := value.Int64(); err != nil || got != test.want {
					t.Fatalf("Loc builtin = %d, %v; want %d", got, err, test.want)
				}
			})
		}
		if err := ctx.CloseFileNumber(1); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Seek current position", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(1, "seek-boundary.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		stream := ctx.openFiles[1].stream.(*memoryVBAStream)
		for _, test := range []struct {
			name    string
			current int64
			want    int64
			wantErr bool
		}{
			{name: "maximum VBA Long", current: math.MaxInt32 - 1, want: math.MaxInt32},
			{name: "one above maximum", current: math.MaxInt32, wantErr: true},
		} {
			t.Run(test.name, func(t *testing.T) {
				stream.pos = test.current
				got, err := ctx.SeekFileNumber(1, nil)
				if err != nil || got != test.current+1 {
					t.Fatalf("Seek primitive = %d, %v; want %d", got, err, test.current+1)
				}
				value, builtinErr := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Seek(1)"))
				if test.wantErr {
					if builtinErr == nil {
						t.Fatal("Seek builtin accepted a result above VBA Long maximum")
					}
					return
				}
				if builtinErr != nil {
					t.Fatal(builtinErr)
				}
				if got, err := value.Int64(); err != nil || got != test.want {
					t.Fatalf("Seek builtin = %d, %v; want %d", got, err, test.want)
				}
			})
		}
		if err := ctx.CloseFileNumber(1); err != nil {
			t.Fatal(err)
		}
	})
}


func TestVBAFileNumberDomainAndFreeFileUpperBoundary(t *testing.T) {
	ctx, provider := newFileIOContext()
	provider.files["file-number-minimum.dat"] = &memoryVBAStream{data: []byte("existing")}
	provider.files["file-number-range.dat"] = &memoryVBAStream{data: []byte("existing")}
	provider.files["file-number-maximum.dat"] = &memoryVBAStream{data: []byte("existing")}
	if err := ctx.OpenFileNumber(1, "file-number-minimum.dat", VBAFileInput, VBAFileRead); err != nil {
		t.Fatalf("file number 1 should be accepted: %v", err)
	}
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
	for _, number := range []int{0, 512} {
		if err := ctx.OpenFileNumber(number, "invalid-file-number.dat", VBAFileInput, VBAFileRead); err == nil {
			t.Errorf("OpenFileNumber(%d) should reject a number outside 1..511", number)
		}
	}

	for number := 256; number <= 510; number++ {
		if err := ctx.OpenFileNumber(number, "file-number-range.dat", VBAFileInput, VBAFileRead); err != nil {
			t.Fatalf("open high-range file number %d: %v", number, err)
		}
	}
	if got, err := evalFileIOBuiltin(t, ctx, "FreeFile(1)").Int64(); err != nil || got != 511 {
		t.Fatalf("FreeFile(1) with only 511 available = %d, %v; want 511", got, err)
	}
	if err := ctx.OpenFileNumber(511, "file-number-maximum.dat", VBAFileInput, VBAFileRead); err != nil {
		t.Fatalf("file number 511 should be accepted: %v", err)
	}
	if _, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "FreeFile(1)")); err == nil {
		t.Fatal("FreeFile(1) should fail when file numbers 256..511 are all occupied")
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("close file-number boundary fixtures: %v", err)
	}
}


// TestOpenRandomLenUsesIntegerLetCoercion verifies that the Open Len
// expression is Let-coerced to VBA Integer (including midpoint-to-even
// rounding) before it configures the Random record size.
func TestOpenRandomLenUsesIntegerLetCoercion(t *testing.T) {
	for _, test := range []struct {
		name string
		lenExpr string
		want int64
	}{
		{name: "lower midpoint rounds to even", lenExpr: "1.5", want: 2},
		{name: "even midpoint remains even", lenExpr: "2.5", want: 2},
		{name: "upper midpoint rounds to even", lenExpr: "3.5", want: 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			source := fmt.Sprintf("Open \"%s.dat\" For Random As #117 Len = %s", test.name, test.lenExpr)
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("%s: %v", source, err)
			}
			file := ctx.openFiles[117]
			if file == nil || file.recordLen != test.want {
				t.Fatalf("Random record length = %#v; want %d after Integer Let coercion", file, test.want)
			}
			if err := ctx.CloseFileNumber(117); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOpenRandomLenUsesLetCoercionForEmptyAndString(t *testing.T) {
	t.Run("Empty coerces to zero then fails the Len range", func(t *testing.T) {
		ctx, provider := newFileIOContext()
		err := executeFileSourceResultForTest(ctx, "Dim lenValue\nOpen \"empty-len.dat\" For Random As #119 Len = lenValue")
		if err == nil {
			t.Fatal("Empty Len should coerce to zero and fail the required 1..32767 range")
		}
		if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 5 {
			t.Fatalf("Empty Len error = %v, mapped %#v; want range error 5", err, mapped)
		}
		if ctx.openFiles[119] != nil || provider.files["empty-len.dat"] != nil {
			t.Fatal("invalid Empty Len must fail before opening or registering the file")
		}
	})

	t.Run("numeric string coerces to Integer", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := executeFileSourceResultForTest(ctx, `Open "numeric-string-len.dat" For Random As #120 Len = "4"`); err != nil {
			t.Fatalf("numeric String Len should be Let-coercible to Integer: %v", err)
		}
		if file := ctx.openFiles[120]; file == nil || file.recordLen != 4 {
			t.Fatalf("Random record length = %#v; want 4", file)
		}
		if err := ctx.CloseFileNumber(120); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("numeric String midpoint uses Integer banker's rounding", func(t *testing.T) {
		for _, test := range []struct {
			expression string
			want        int64
		}{
			{expression: "1.5", want: 2},
			{expression: "2.5", want: 2},
		} {
			t.Run(test.expression, func(t *testing.T) {
				ctx, _ := newFileIOContext()
				number := 201
				source := fmt.Sprintf("Open \"numeric-string-midpoint-%s.dat\" For Random As #%d Len = \"%s\"", strings.ReplaceAll(test.expression, ".", "-"), number, test.expression)
				if err := executeFileSourceResultForTest(ctx, source); err != nil {
					t.Fatalf("%s: %v", source, err)
				}
				file := ctx.openFiles[number]
				if file == nil || file.recordLen != test.want {
					t.Fatalf("Random record length = %#v; want %d after numeric String Integer coercion", file, test.want)
				}
				if err := ctx.CloseFileNumber(number); err != nil {
					t.Fatal(err)
				}
			})
		}
	})

	t.Run("non-numeric string raises Type mismatch", func(t *testing.T) {
		ctx, provider := newFileIOContext()
		err := executeFileSourceResultForTest(ctx, `Open "invalid-string-len.dat" For Random As #121 Len = "not a number"`)
		if err == nil {
			t.Fatal("non-numeric String Len should fail coercion")
		}
		if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 13 {
			t.Fatalf("non-numeric String Len error = %v, mapped %#v; want Type mismatch 13", err, mapped)
		}
		if ctx.openFiles[121] != nil || provider.files["invalid-string-len.dat"] != nil {
			t.Fatal("failed String Len coercion must happen before opening or registering the file")
		}
	})
}

func TestOpenRandomLenUsesIntegerOverflowSemantics(t *testing.T) {
	ctx, provider := newFileIOContext()
	err := executeFileSourceResultForTest(ctx, `Open "integer-overflow-len.dat" For Random As #118 Len = 32767.5`)
	if err == nil {
		t.Fatal("Random Len=32767.5 should overflow when Let-coerced to VBA Integer")
	}
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 6 {
		t.Fatalf("Random Len=32767.5 error = %v, mapped %#v; want VBA overflow error 6", err, mapped)
	}
	if ctx.openFiles[118] != nil {
		t.Fatal("overflowing Random Len left a file number registered")
	}
	if stream := provider.files["integer-overflow-len.dat"]; stream != nil {
		t.Fatal("overflowing Random Len should fail before opening the stream")
	}
}

func TestOpenRandomLenAcceptsBothVBAIntegerBoundaries(t *testing.T) {
	for _, test := range []struct {
		name   string
		number int
		length int
	}{
		{name: "minimum", number: 114, length: 1},
		{name: "maximum", number: 115, length: math.MaxInt16},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			source := fmt.Sprintf("Open \"%s.dat\" For Random As #%d Len = %d", test.name, test.number, test.length)
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("%s: %v", source, err)
			}
			file := ctx.openFiles[test.number]
			if file == nil || file.recordLen != int64(test.length) {
				t.Fatalf("Random record length = %#v; want %d", file, test.length)
			}
			if err := ctx.CloseFileNumber(test.number); err != nil {
				t.Fatal(err)
			}
		})
	}

	ctx, provider := newFileIOContext()
	err := executeFileSourceResultForTest(ctx, `Open "zero-length.dat" For Random As #116 Len = 0`)
	if err == nil {
		t.Fatal("Random Len=0 should be rejected below the VBA Integer minimum")
	}
	if ctx.openFiles[116] != nil {
		t.Fatal("invalid Random Len left a file number registered")
	}
	if stream := provider.files["zero-length.dat"]; stream != nil {
		t.Fatal("invalid Random Len should be rejected before opening the stream")
	}
}


// TestLockUnlockOptionalRangeBounds follows MS-VBAL §5.4.5.4/§5.4.5.5:
// an omitted start defaults to 1, while an omitted end defaults to start.
func TestLockUnlockOptionalRangeBounds(t *testing.T) {
	tests := []struct {
		name string
		open string
	}{
		{name: "Binary", open: `Open "optional-lock-binary.dat" For Binary As #187`},
		{name: "Random", open: `Open "optional-lock-random.dat" For Random As #187 Len = 8`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			executeFileSource(t, ctx, test.open+"\nLock #187, To 5")
			stream := fs.files[map[bool]string{true: "optional-lock-binary.dat", false: "optional-lock-random.dat"}[test.name == "Binary"]]
			firstRange := vbaFileRange{start: 1, end: 5}
			if len(stream.locks) != 1 {
				t.Fatalf("end-only Lock provider state = %#v, want one range", stream.locks)
			}
			if _, ok := stream.locks[firstRange]; !ok {
				t.Fatalf("end-only Lock range = %#v, want %#v", stream.locks, firstRange)
			}
			executeFileSource(t, ctx, "Unlock #187, To 5")
			if len(stream.locks) != 0 {
				t.Fatalf("end-only Unlock retained provider locks: %#v", stream.locks)
			}

			executeFileSource(t, ctx, "Lock #187, 8")
			singlePosition := vbaFileRange{start: 8, end: 8}
			if len(stream.locks) != 1 {
				t.Fatalf("single-position Lock provider state = %#v, want one range", stream.locks)
			}
			if _, ok := stream.locks[singlePosition]; !ok {
				t.Fatalf("single-position Lock range = %#v, want %#v", stream.locks, singlePosition)
			}
			executeFileSource(t, ctx, "Unlock #187, 8")
			if len(stream.locks) != 0 {
				t.Fatalf("single-position Unlock retained provider locks: %#v", stream.locks)
			}
			if err := ctx.CloseFileNumber(187); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestOpenRandomLenUsesBooleanLetCoercion verifies that Boolean values are
// converted using VBA numeric Let-coercion before the Random Len range check:
// True becomes -1 and False becomes 0, so both fail the positive 1..32767 rule.
func TestOpenRandomLenUsesBooleanLetCoercion(t *testing.T) {
	for _, test := range []struct {
		name string
		expr string
	}{
		{name: "True converts to negative one", expr: "True"},
		{name: "False converts to zero", expr: "False"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := "boolean-len-" + strings.ReplaceAll(test.name, " ", "-") + ".dat"
			source := fmt.Sprintf("Open %q For Random As #122 Len = %s", path, test.expr)
			err := executeFileSourceResultForTest(ctx, source)
			if err == nil {
				t.Fatalf("%s should be Let-coerced and then rejected by the Len range check", test.expr)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 5 {
				t.Fatalf("%s Len error = %v, mapped %#v; want Invalid procedure call or argument 5", test.expr, err, mapped)
			}
			if ctx.openFiles[122] != nil || provider.files[path] != nil {
				t.Fatalf("%s Len must fail before opening or registering the file", test.expr)
			}
		})
	}
}


// TestOpenSequentialLenUsesBooleanLetCoercion verifies Boolean-to-Integer
// coercion for the sequential Open Len clause as well as Random mode.
func TestOpenSequentialLenUsesBooleanLetCoercion(t *testing.T) {
	for _, test := range []struct {
		name string
		expr string
	}{
		{name: "True converts to negative one", expr: "True"},
		{name: "False converts to zero", expr: "False"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := "sequential-boolean-len-" + strings.ReplaceAll(test.name, " ", "-") + ".txt"
			source := fmt.Sprintf("Open %q For Input As #123 Len = %s", path, test.expr)
			err := executeFileSourceResultForTest(ctx, source)
			if err == nil {
				t.Fatalf("%s should be Let-coerced and rejected by the sequential Len range check", test.expr)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 5 {
				t.Fatalf("%s Len error = %v, mapped %#v; want VBA error 5", test.expr, err, mapped)
			}
			if ctx.openFiles[123] != nil || provider.files[path] != nil {
				t.Fatalf("%s Len must fail before opening or registering the file", test.expr)
			}
		})
	}
}


// TestOpenSequentialLenBooleanCoercionAcrossWriteModes keeps the Open Len
// source-expression matrix aligned across Output and Append, not only Input.
func TestOpenSequentialLenBooleanCoercionAcrossWriteModes(t *testing.T) {
	for _, mode := range []struct {
		name string
		open string
	}{
		{name: "Output", open: "Output"},
		{name: "Append", open: "Append"},
	} {
		for _, value := range []struct {
			name string
			expr string
		}{
			{name: "True", expr: "True"},
			{name: "False", expr: "False"},
		} {
			t.Run(mode.name+"/"+value.name, func(t *testing.T) {
				ctx, provider := newFileIOContext()
				path := "sequential-" + strings.ToLower(mode.name) + "-boolean-len-" + strings.ToLower(value.name) + ".txt"
				source := fmt.Sprintf("Open %q For %s As #124 Len = %s", path, mode.open, value.expr)
				err := executeFileSourceResultForTest(ctx, source)
				if err == nil {
					t.Fatalf("%s Len should be rejected after Boolean numeric coercion", value.expr)
				}
				if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 5 {
					t.Fatalf("%s Len error = %v, mapped %#v; want VBA error 5", value.expr, err, mapped)
				}
				if ctx.openFiles[124] != nil || provider.files[path] != nil {
					t.Fatalf("%s Len must fail before opening or registering the file", value.expr)
				}
			})
		}
	}
}


// TestOpenLenRejectsNullWithInvalidUseOfNullAcrossModes verifies that Len's
// required Integer Let-coercion rejects Null before any file is opened.
func TestOpenLenRejectsNullWithInvalidUseOfNullAcrossModes(t *testing.T) {
	for _, mode := range []struct {
		name string
		open string
	}{
		{name: "Input", open: "Input"},
		{name: "Output", open: "Output"},
		{name: "Append", open: "Append"},
		{name: "Random", open: "Random"},
	} {
		t.Run(mode.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := "null-len-" + strings.ToLower(mode.name) + ".dat"
			source := fmt.Sprintf("Open %q For %s As #125 Len = Null", path, mode.open)
			err := executeFileSourceResultForTest(ctx, source)
			if err == nil {
				t.Fatal("Null cannot be Let-coerced to the required Integer Len value")
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 94 {
				t.Fatalf("Null Len error = %v, mapped %#v; want VBA error 94", err, mapped)
			}
			if ctx.openFiles[125] != nil || provider.files[path] != nil {
				t.Fatal("Null Len must fail before opening or registering the file")
			}
		})
	}
}


// TestOpenLenErrorVariantFailsTypeMismatchAcrossModes verifies that an Error
// Variant cannot be implicitly Let-coerced to the required Integer Len value.
func TestOpenLenErrorVariantFailsTypeMismatchAcrossModes(t *testing.T) {
	for _, mode := range []struct {
		name string
		open string
	}{
		{name: "Input", open: "Input"},
		{name: "Output", open: "Output"},
		{name: "Append", open: "Append"},
		{name: "Random", open: "Random"},
	} {
		t.Run(mode.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := "error-variant-len-" + strings.ToLower(mode.name) + ".dat"
			source := fmt.Sprintf("Open %q For %s As #126 Len = CVErr(13)", path, mode.open)
			err := executeFileSourceResultForTest(ctx, source)
			if err == nil {
				t.Fatal("Error Variant cannot be Let-coerced to Integer")
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 13 {
				t.Fatalf("Error Variant Len error = %v, mapped %#v; want VBA error 13", err, mapped)
			}
			if ctx.openFiles[126] != nil || provider.files[path] != nil {
				t.Fatal("Error Variant Len must fail before opening or registering the file")
			}
		})
	}
}

// TestOpenLenEmptyCoercesToZeroAcrossModes verifies Empty's numeric Let-coercion
// to Integer occurs before the Open Len positive-range validation.
func TestOpenLenEmptyCoercesToZeroAcrossModes(t *testing.T) {
	for _, mode := range []struct {
		name string
		open string
	}{
		{name: "Input", open: "Input"},
		{name: "Output", open: "Output"},
		{name: "Append", open: "Append"},
		{name: "Random", open: "Random"},
	} {
		t.Run(mode.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := "empty-len-" + strings.ToLower(mode.name) + ".dat"
			source := fmt.Sprintf("Open %q For %s As #127 Len = Empty", path, mode.open)
			err := executeFileSourceResultForTest(ctx, source)
			if err == nil {
				t.Fatal("Empty should coerce to zero and fail the Open Len range check")
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 5 {
				t.Fatalf("Empty Len error = %v, mapped %#v; want VBA error 5", err, mapped)
			}
			if ctx.openFiles[127] != nil || provider.files[path] != nil {
				t.Fatal("Empty Len must fail before opening or registering the file")
			}
		})
	}
}


// TestOpenSequentialLenUsesIntegerLetCoercionAcrossModes extends the Random
// Len conversion matrix to the sequential modes that consume the same clause.
func TestOpenSequentialLenUsesIntegerLetCoercionAcrossModes(t *testing.T) {
	modes := []struct {
		name string
		mode string
	}{
		{name: "Input", mode: "Input"},
		{name: "Output", mode: "Output"},
		{name: "Append", mode: "Append"},
	}
	for _, mode := range modes {
		for _, test := range []struct {
			name string
			expr string
			want int
		}{
			{name: "lower midpoint rounds to even", expr: "1.5", want: 2},
			{name: "even midpoint remains even", expr: "2.5", want: 2},
			{name: "upper midpoint rounds to even", expr: "3.5", want: 4},
			{name: "numeric string", expr: "\"5\"", want: 5},
		} {
			t.Run(mode.name+"/"+test.name, func(t *testing.T) {
				provider := &sequentialBufferTestFileSystem{
					testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
				}
				ctx := NewEvaluationContext(semantic.ModuleOptions{})
				ctx.SetFileSystem(provider)
				source := fmt.Sprintf("Open %q For %s As #128 Len = %s", "sequential-"+strings.ToLower(mode.name)+".dat", mode.mode, test.expr)
				if err := executeFileSourceResultForTest(ctx, source); err != nil {
					t.Fatalf("%s: %v", source, err)
				}
				if provider.stream == nil || provider.stream.bufferSize != test.want {
					t.Fatalf("sequential buffer size = %#v; want %d after Integer Let-coercion", provider.stream, test.want)
				}
				if ctx.openFiles[128] == nil {
					t.Fatal("successful Open did not register its file number")
				}
				if err := ctx.CloseAllFiles(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

// TestOpenSequentialLenRejectsInvalidIntegerCoercionsAcrossModes verifies
// conversion errors precede provider stream creation for sequential Open modes.
func TestOpenSequentialLenRejectsInvalidIntegerCoercionsAcrossModes(t *testing.T) {
	for _, mode := range []string{"Input", "Output", "Append"} {
		for _, test := range []struct {
			name string
			expr string
			want int
		}{
			{name: "non-numeric string", expr: "\"not a number\"", want: 13},
			{name: "Integer overflow after midpoint rounding", expr: "32767.5", want: 6},
		} {
			t.Run(mode+"/"+test.name, func(t *testing.T) {
				provider := &sequentialBufferTestFileSystem{
					testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
				}
				ctx := NewEvaluationContext(semantic.ModuleOptions{})
				ctx.SetFileSystem(provider)
				source := fmt.Sprintf("Open %q For %s As #129 Len = %s", "invalid-sequential-len.dat", mode, test.expr)
				err := executeFileSourceResultForTest(ctx, source)
				if err == nil {
					t.Fatalf("%s: expected coercion error", source)
				}
				if mapped := MapExecutionError(err); mapped == nil || mapped.Number != test.want {
					t.Fatalf("%s error = %v, mapped %#v; want VBA error %d", source, err, mapped, test.want)
				}
				if provider.stream != nil || ctx.openFiles[129] != nil {
					t.Fatal("invalid sequential Len must fail before stream creation or file registration")
				}
			})
		}
	}
}


// TestOpenDuplicateFileNumberFailsBeforeProviderSideEffects verifies that an
// occupied VBA file number is rejected before the provider is consulted for
// the second path. The first handle must remain usable and unchanged.
func TestOpenDuplicateFileNumberFailsBeforeProviderSideEffects(t *testing.T) {
	ctx, provider := newFileIOContext()
	if err := ctx.OpenFileNumber(130, "first-open.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatalf("open initial file: %v", err)
	}
	first := ctx.openFiles[130]
	firstStream := provider.files["first-open.txt"]
	if first == nil || firstStream == nil {
		t.Fatal("initial Open did not register its handle and provider stream")
	}

	err := ctx.OpenFileNumber(130, "duplicate-open.txt", VBAFileOutput, VBAFileWrite)
	if !errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("duplicate file number error = %v; want ErrFileAlreadyOpen", err)
	}
	if ctx.openFiles[130] != first {
		t.Fatal("duplicate Open replaced the existing file handle")
	}
	if provider.files["duplicate-open.txt"] != nil {
		t.Fatal("duplicate file number reached the provider and created a second stream")
	}
	if firstStream.closed {
		t.Fatal("duplicate Open closed the original stream")
	}
	if err := ctx.CloseFileNumber(130); err != nil {
		t.Fatalf("close original handle after duplicate rejection: %v", err)
	}
}


type countingOpenFileSystem struct {
	*testFileSystem
	openCalls int
}

func (fs *countingOpenFileSystem) OpenFile(path string, mode VBAFileMode, access VBAFileAccess) (VBAFileStream, error) {
	fs.openCalls++
	return &memoryVBAStream{}, nil
}

// TestOpenRejectsInvalidModeAccessAndLockBeforeProviderOpen verifies that
// invalid Open option combinations are rejected before the provider can create
// or mutate a file stream.
// TestOpenSourceRejectsModeAccessCombinations verifies the MS-VBAL
// Open statement's mode/access constraints through parsing and execution,
// not only through the lower-level file API.
func TestOpenSourceRejectsModeAccessCombinations(t *testing.T) {
	tests := []struct {
		name   string
		source string
		path   string
		number int
	}{
		{
			name:   "Input requires Read",
			source: `Open "source-input-write.dat" For Input Access Write As #231`,
			path:   "source-input-write.dat",
			number: 231,
		},
		{
			name:   "Output requires Write",
			source: `Open "source-output-read.dat" For Output Access Read As #232`,
			path:   "source-output-read.dat",
			number: 232,
		},
		{
			name:   "Append rejects Read only",
			source: `Open "source-append-read.dat" For Append Access Read As #233`,
			path:   "source-append-read.dat",
			number: 233,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			err := executeFileSourceResultForTest(ctx, test.source)
			if err == nil {
				t.Fatalf("%s unexpectedly succeeded", test.source)
			}
			if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 54 {
				t.Fatalf("%s error = %v, mapped %#v; want VBA error 54 (Bad file mode)", test.source, err, mapped)
			}
			if ctx.openFiles[test.number] != nil {
				t.Fatalf("%s registered file number %d despite invalid mode/access", test.source, test.number)
			}
			if provider.files[test.path] != nil {
				t.Fatalf("%s reached the provider despite invalid mode/access", test.source)
			}
		})
	}
}

func TestOpenRejectsInvalidModeAccessAndLockBeforeProviderOpen(t *testing.T) {
	tests := []struct {
		name          string
		mode          VBAFileMode
		access        VBAFileAccess
		lock          VBAFileLock
		lockSpecified bool
	}{
		{name: "mode outside enum", mode: VBAFileMode(99), access: VBAFileReadWrite},
		{name: "Input with Write access", mode: VBAFileInput, access: VBAFileWrite},
		{name: "Input with ReadWrite access", mode: VBAFileInput, access: VBAFileReadWrite},
		{name: "Output with Read access", mode: VBAFileOutput, access: VBAFileRead},
		{name: "Output with ReadWrite access", mode: VBAFileOutput, access: VBAFileReadWrite},
		{name: "Append with Read access", mode: VBAFileAppend, access: VBAFileRead},
		{name: "lock outside enum", mode: VBAFileBinary, access: VBAFileReadWrite, lock: VBAFileLock(99), lockSpecified: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider := &countingOpenFileSystem{
				testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
			}
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			ctx.SetFileSystem(provider)
			err := ctx.OpenFileNumberWithLock(131, "invalid-options.txt", test.mode, test.access, test.lock, test.lockSpecified)
			if !errors.Is(err, ErrBadFileMode) {
				t.Fatalf("OpenFileNumberWithLock error = %v; want ErrBadFileMode", err)
			}
			if provider.openCalls != 0 {
				t.Fatalf("provider OpenFile calls = %d; want 0 for invalid options", provider.openCalls)
			}
			if ctx.openFiles[131] != nil {
				t.Fatal("invalid Open options registered a file handle")
			}
		})
	}
}


func TestAppendOpenFailureLeavesFileNumberReusable(t *testing.T) {
	ctx, base := newFileIOContext()
	base.files["append-failure.txt"] = &memoryVBAStream{data: []byte("payload")}
	ctx.SetFileSystem(&appendValidationFileSystem{
		memoryIOFileSystem: base,
		wrap: func(stream VBAFileStream) VBAFileStream {
			return failingAppendSeekVBAStream{VBAFileStream: stream, whence: io.SeekEnd}
		},
	})
	if err := ctx.OpenFileNumber(81, "append-failure.txt", VBAFileAppend, VBAFileWrite); err == nil {
		t.Fatal("Open append should fail when provider SeekEnd fails")
	}
	if ctx.openFiles[81] != nil {
		t.Fatal("failed append Open must not retain the file number")
	}

	// A later, valid Open must be able to claim the same number. This also
	// guards against stale registration surviving an initialization failure.
	base.files["reused-number.txt"] = &memoryVBAStream{data: []byte("ok")}
	ctx.SetFileSystem(base)
	if err := ctx.OpenFileNumber(81, "reused-number.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatalf("reuse file number after failed append Open: %v", err)
	}
	if err := ctx.CloseFileNumber(81); err != nil {
		t.Fatalf("close reused file number: %v", err)
	}
}


func TestRandomOpenInvalidLenClosesStreamAndReleasesFileNumber(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "invalid-random-len.dat"
	err := executeFileSourceResultForTest(ctx, `Open "invalid-random-len.dat" For Random As #82 Len = 32768`)
	if err == nil {
		t.Fatal("Random Len=32768 should exceed the VBA Integer limit")
	}
	stream := fs.files[path]
	if stream == nil {
		t.Fatal("Random Open did not reach the provider before Len validation")
	}
	if !stream.closed {
		t.Fatal("stream must be closed when Random Len validation fails after Open")
	}
	if ctx.openFiles[82] != nil {
		t.Fatal("invalid Random Len left a file number registered")
	}

	// The same file number must remain available after the failed source-level
	// Open statement has rolled back its newly created stream.
	if err := ctx.OpenFileNumber(82, "input.txt", VBAFileInput, VBAFileRead); err != nil {
		t.Fatalf("reuse file number after invalid Random Len: %v", err)
	}
	if err := ctx.CloseFileNumber(82); err != nil {
		t.Fatalf("close reused file number: %v", err)
	}
}


// TestOpenRandomLenCoversVariantAndNumericLiteralCoercion extends the
// language-level Open Len Integer Let-coercion matrix. All invalid values
// must be rejected before the file provider is asked to create a stream.
func TestOpenRandomLenCoversDateAndScientificNotationCoercion(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		wantLength int64
	}{
		{name: "Date serial converts to Integer", expression: "#1/1/1900#", wantLength: 2},
		{name: "scientific notation numeric literal", expression: "1E2", wantLength: 100},
		{name: "scientific notation numeric String", expression: "\"1E2\"", wantLength: 100},
		{name: "scientific notation literal midpoint rounds to even", expression: "1.5E0", wantLength: 2},
		{name: "scientific notation literal even midpoint stays even", expression: "2.5E0", wantLength: 2},
		{name: "scientific notation String midpoint rounds to even", expression: "\"1.5E0\"", wantLength: 2},
		{name: "scientific notation String even midpoint stays even", expression: "\"2.5E0\"", wantLength: 2},
	}

	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			number := 200 + i
			path := fmt.Sprintf("open-len-coercion-%d.dat", number)
			source := fmt.Sprintf("Open \"%s\" For Random As #%d Len = %s", path, number, test.expression)
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("%s: %v", source, err)
			}
			file := ctx.openFiles[number]
			if file == nil || file.recordLen != test.wantLength {
				t.Fatalf("%s record length = %#v; want %d", source, file, test.wantLength)
			}
			if err := ctx.CloseFileNumber(number); err != nil {
				t.Fatal(err)
			}
		})
	}
}


// TestOpenSourceAcceptsEveryNormativeModeAccessPair verifies the complete
// MS-VBAL Open mode/access static-semantics matrix through source execution.
// It also checks the implicit Random/Read Write defaults.
func TestOpenSourceAcceptsEveryNormativeModeAccessPair(t *testing.T) {
	tests := []struct {
		name   string
		mode   string
		access string
		wantMode VBAFileMode
		wantAccess VBAFileAccess
	}{
		{name: "Input Read", mode: "Input", access: "Read", wantMode: VBAFileInput, wantAccess: VBAFileRead},
		{name: "Output Write", mode: "Output", access: "Write", wantMode: VBAFileOutput, wantAccess: VBAFileWrite},
		{name: "Append Write", mode: "Append", access: "Write", wantMode: VBAFileAppend, wantAccess: VBAFileWrite},
		{name: "Append Read Write", mode: "Append", access: "Read Write", wantMode: VBAFileAppend, wantAccess: VBAFileReadWrite},
		{name: "Binary Read", mode: "Binary", access: "Read", wantMode: VBAFileBinary, wantAccess: VBAFileRead},
		{name: "Binary Write", mode: "Binary", access: "Write", wantMode: VBAFileBinary, wantAccess: VBAFileWrite},
		{name: "Binary Read Write", mode: "Binary", access: "Read Write", wantMode: VBAFileBinary, wantAccess: VBAFileReadWrite},
		{name: "Random Read", mode: "Random", access: "Read", wantMode: VBAFileRandom, wantAccess: VBAFileRead},
		{name: "Random Write", mode: "Random", access: "Write", wantMode: VBAFileRandom, wantAccess: VBAFileWrite},
		{name: "Random Read Write", mode: "Random", access: "Read Write", wantMode: VBAFileRandom, wantAccess: VBAFileReadWrite},
	}

	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := fmt.Sprintf("open-mode-access-%d.dat", i)
			provider.files[path] = &memoryVBAStream{data: []byte("existing")}
			number := 240 + i
			source := fmt.Sprintf("Open %q For %s Access %s As #%d", path, test.mode, test.access, number)
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("%s: %v", source, err)
			}
			file := ctx.openFiles[number]
			if file == nil {
				t.Fatalf("%s did not register its file number", source)
			}
			if file.mode != test.wantMode || file.access != test.wantAccess {
				t.Fatalf("%s stored mode/access = %d/%d; want %d/%d", source, file.mode, file.access, test.wantMode, test.wantAccess)
			}
			if err := ctx.CloseFileNumber(number); err != nil {
				t.Fatalf("close %s: %v", source, err)
			}
		})
	}

	for i, test := range []struct {
		mode string
		wantMode VBAFileMode
		wantAccess VBAFileAccess
	}{
		{mode: "Input", wantMode: VBAFileInput, wantAccess: VBAFileRead},
		{mode: "Output", wantMode: VBAFileOutput, wantAccess: VBAFileWrite},
		{mode: "Append", wantMode: VBAFileAppend, wantAccess: VBAFileReadWrite},
		{mode: "Binary", wantMode: VBAFileBinary, wantAccess: VBAFileReadWrite},
		{mode: "Random", wantMode: VBAFileRandom, wantAccess: VBAFileReadWrite},
	} {
		t.Run("implicit "+test.mode+" access", func(t *testing.T) {
			ctx, provider := newFileIOContext()
			path := fmt.Sprintf("open-default-access-%d.dat", i)
			provider.files[path] = &memoryVBAStream{data: []byte("existing")}
			number := 252 + i
			source := fmt.Sprintf("Open %q For %s As #%d", path, test.mode, number)
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("%s: %v", source, err)
			}
			file := ctx.openFiles[number]
			if file == nil || file.mode != test.wantMode || file.access != test.wantAccess {
				t.Fatalf("%s implied mode/access = %#v; want %d/%d", source, file, test.wantMode, test.wantAccess)
			}
			if err := ctx.CloseFileNumber(number); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("implicit Random Read Write defaults", func(t *testing.T) {
		ctx, provider := newFileIOContext()
		provider.files["open-default-mode.dat"] = &memoryVBAStream{data: []byte("existing")}
		if err := executeFileSourceResultForTest(ctx, `Open "open-default-mode.dat" As #251`); err != nil {
			t.Fatalf("Open without mode/access: %v", err)
		}
		file := ctx.openFiles[251]
		if file == nil || file.mode != VBAFileRandom || file.access != VBAFileReadWrite {
			t.Fatalf("implicit mode/access = %#v; want Random/ReadWrite", file)
		}
		if err := ctx.CloseFileNumber(251); err != nil {
			t.Fatal(err)
		}
	})
}


// TestVBAFileOperationModeAccessMatrix verifies every operation/mode/access
// combination in MS-VBAL §5.4.5.1 against the centralized runtime policy.
func TestVBAFileOperationModeAccessMatrix(t *testing.T) {
	modes := []VBAFileMode{VBAFileAppend, VBAFileBinary, VBAFileInput, VBAFileOutput, VBAFileRandom}
	accesses := []VBAFileAccess{VBAFileRead, VBAFileWrite, VBAFileReadWrite}
	operations := []struct {
		name string
		allowed map[VBAFileMode]map[VBAFileAccess]bool
	}{
		{name: "Get", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileBinary: {VBAFileRead:true, VBAFileReadWrite:true},
			VBAFileRandom: {VBAFileRead:true, VBAFileReadWrite:true},
		}},
		{name: "Put", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileBinary: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileRandom: {VBAFileWrite:true, VBAFileReadWrite:true},
		}},
		{name: "Input", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileBinary: {VBAFileRead:true, VBAFileReadWrite:true},
			VBAFileInput: {VBAFileRead:true},
		}},
		{name: "Line Input", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileBinary: {VBAFileRead:true, VBAFileReadWrite:true},
			VBAFileInput: {VBAFileRead:true},
		}},
		{name: "Print", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileAppend: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileOutput: {VBAFileWrite:true},
		}},
		{name: "Write", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileAppend: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileOutput: {VBAFileWrite:true},
		}},
		{name: "Seek", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileAppend: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileBinary: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileInput: {VBAFileRead:true},
			VBAFileOutput: {VBAFileWrite:true},
			VBAFileRandom: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
		}},
		{name: "Width", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileAppend: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileBinary: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileInput: {VBAFileRead:true},
			VBAFileOutput: {VBAFileWrite:true},
			VBAFileRandom: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
		}},
		{name: "Lock", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileAppend: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileBinary: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileInput: {VBAFileRead:true},
			VBAFileOutput: {VBAFileWrite:true},
			VBAFileRandom: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
		}},
		{name: "Unlock", allowed: map[VBAFileMode]map[VBAFileAccess]bool{
			VBAFileAppend: {VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileBinary: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
			VBAFileInput: {VBAFileRead:true},
			VBAFileOutput: {VBAFileWrite:true},
			VBAFileRandom: {VBAFileRead:true, VBAFileWrite:true, VBAFileReadWrite:true},
		}},
	}
	for _, operation := range operations {
		for _, mode := range modes {
			for _, access := range accesses {
				t.Run(fmt.Sprintf("%s/mode-%d/access-%d", operation.name, mode, access), func(t *testing.T) {
					file := &vbaOpenFile{mode: mode, access: access}
					gotErr := validateVBAFileOperation(file, operation.name)
					want := operation.allowed[mode][access]
					if want && gotErr != nil {
						t.Fatalf("valid combination rejected: %v", gotErr)
					}
					if !want && !errors.Is(gotErr, ErrBadFileMode) {
						t.Fatalf("invalid combination error = %v; want ErrBadFileMode", gotErr)
					}
				})
			}
		}
	}
}


// TestWriteFileNumberUsesRawBytePermissionsWithoutBroadeningWriteStatementMatrix
// keeps the low-level byte stream capability separate from the VBA Write #
// statement's sequential text mode restrictions.
func TestWriteFileNumberUsesRawBytePermissionsWithoutBroadeningWriteStatementMatrix(t *testing.T) {
	for _, mode := range []VBAFileMode{VBAFileBinary, VBAFileRandom} {
		for _, access := range []VBAFileAccess{VBAFileWrite, VBAFileReadWrite} {
			t.Run(fmt.Sprintf("mode-%d/access-%d", mode, access), func(t *testing.T) {
				ctx, fs := newFileIOContext()
				path := fmt.Sprintf("raw-write-%d-%d.dat", mode, access)
				if err := ctx.OpenFileNumber(320, path, mode, access); err != nil {
					t.Fatal(err)
				}
				if n, err := ctx.WriteFileNumber(320, []byte("raw")); err != nil || n != 3 {
					t.Fatalf("WriteFileNumber = %d, %v; want 3, nil", n, err)
				}
				if got := string(fs.files[path].data); got != "raw" {
					t.Fatalf("raw file contents = %q; want raw", got)
				}
				if err := ctx.CloseFileNumber(320); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}


// TestFileInputStatementsFollowBinaryAndSequentialModeMatrix exercises the
// actual Input # and Line Input # entry points in addition to the policy table.
func TestFileInputStatementsFollowBinaryAndSequentialModeMatrix(t *testing.T) {
	t.Run("Input primitive accepts Binary Read", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["binary-input.dat"] = &memoryVBAStream{data: []byte("abc")}
		if err := ctx.OpenFileNumber(301, "binary-input.dat", VBAFileBinary, VBAFileRead); err != nil {
			t.Fatal(err)
		}
		buffer := make([]byte, 3)
		n, err := ctx.ReadFileNumber(301, buffer)
		if err != nil || n != 3 || string(buffer) != "abc" {
			t.Fatalf("ReadFileNumber = %d, %q, %v; want 3, abc, nil", n, buffer, err)
		}
		if err := ctx.CloseFileNumber(301); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Line Input accepts Binary Read Write", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["binary-line-input.dat"] = &memoryVBAStream{data: []byte("binary line\r\n")}
		if err := ctx.OpenFileNumber(302, "binary-line-input.dat", VBAFileBinary, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		line, err := ctx.ReadLineFileNumber(302)
		if err != nil || line != "binary line" {
			t.Fatalf("ReadLineFileNumber = %q, %v; want binary line, nil", line, err)
		}
		if err := ctx.CloseFileNumber(302); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("Input rejects Append Read Write", func(t *testing.T) {
		ctx, fs := newFileIOContext()
		fs.files["append-input.dat"] = &memoryVBAStream{data: []byte("keep")}
		if err := ctx.OpenFileNumber(303, "append-input.dat", VBAFileAppend, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		before, err := seekVBAStreamCurrent(ctx.openFiles[303].stream)
		if err != nil {
			t.Fatal(err)
		}
		buffer := make([]byte, 1)
		if _, err := ctx.ReadFileNumber(303, buffer); !errors.Is(err, ErrBadFileMode) {
			t.Fatalf("ReadFileNumber on Append returned %v; want ErrBadFileMode", err)
		}
		if position, err := seekVBAStreamCurrent(ctx.openFiles[303].stream); err != nil || position != before {
			t.Fatalf("rejected Input changed stream position from %d to %d, err=%v", before, position, err)
		}
		if err := ctx.CloseFileNumber(303); err != nil {
			t.Fatal(err)
		}
	})
}


type statFailureOpenFileSystem struct {
	*memoryIOFileSystem
	statErr error
}

func (fsys *statFailureOpenFileSystem) Stat(path string) (VBAFileInfo, error) {
	return VBAFileInfo{}, fsys.statErr
}

// FileLen must not substitute a live post-Open size when the pre-Open
// snapshot failed; LOF remains the query for the current open-stream size.
func TestFileLenDoesNotReplaceFailedPreOpenSnapshotWithLiveSize(t *testing.T) {
	ctx, base := newFileIOContext()
	path := "filelen-preopen-stat-failure.dat"
	base.files[path] = &memoryVBAStream{data: []byte("before")}
	providerErr := fs.ErrPermission
	ctx.SetFileSystem(&statFailureOpenFileSystem{memoryIOFileSystem: base, statErr: providerErr})

	if err := ctx.OpenFileNumber(181, path, VBAFileAppend, VBAFileWrite); err != nil {
		t.Fatalf("Open existing file: %v", err)
	}
	if _, err := ctx.WriteFileNumber(181, []byte("-after")); err != nil {
		t.Fatalf("append write: %v", err)
	}

	_, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, fmt.Sprintf("FileLen(%q)", path)))
	if !errors.Is(err, providerErr) {
		t.Fatalf("FileLen error = %v; want captured pre-Open Stat error %v", err, providerErr)
	}
	if mapped := MapExecutionError(err); mapped == nil || mapped.Number != 70 {
		t.Fatalf("FileLen mapped error = %#v; want VBA error 70", mapped)
	}
	if got, err := ctx.LOF(181); err != nil || got != int32(len("before-after")) {
		t.Fatalf("LOF = %d, %v; want current length %d", got, err, len("before-after"))
	}
	if err := ctx.CloseFileNumber(181); err != nil {
		t.Fatal(err)
	}
}


func TestFileLenRetainsPreOpenSizeAfterAppendWrites(t *testing.T) {
	ctx, base := newFileIOContext()
	const path = "filelen-preopen-append-snapshot.dat"
	const original = "before"
	base.files[path] = &memoryVBAStream{data: []byte(original)}
	base.entries[path] = VBAFileInfo{Size: int64(len(original))}

	if err := ctx.OpenFileNumber(182, path, VBAFileAppend, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.WriteFileNumber(182, []byte("-after")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, fmt.Sprintf("FileLen(%q)", path)))
	if err != nil {
		t.Fatalf("FileLen after append: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != int64(len(original)) {
		t.Fatalf("FileLen = %d, %v; want pre-Open size %d", got, err, len(original))
	}
	if got, err := ctx.LOF(182); err != nil || got != int32(len("before-after")) {
		t.Fatalf("LOF = %d, %v; want live size %d", got, err, len("before-after"))
	}
	if err := ctx.CloseFileNumber(182); err != nil {
		t.Fatal(err)
	}
}

// TestOpenDefaultsToSharedLockWithoutProviderLockingCapability verifies that
// the omitted Open Lock clause and explicit Shared clause do not require the
// optional host locking interface, for every supported file mode.
func TestOpenDefaultsToSharedLockWithoutProviderLockingCapability(t *testing.T) {
	tests := []struct {
		name   string
		mode   string
		access string
	}{
		{name: "Input", mode: "Input", access: "Read"},
		{name: "Output", mode: "Output", access: "Write"},
		{name: "Append", mode: "Append", access: "Read Write"},
		{name: "Binary", mode: "Binary", access: "Read Write"},
		{name: "Random", mode: "Random", access: "Read Write"},
	}
	for i, test := range tests {
		for _, explicitShared := range []bool{false, true} {
			name := test.name + "/implicit Shared"
			lockClause := ""
			if explicitShared {
				name = test.name + "/explicit Shared"
				lockClause = " Lock Shared"
			}
			t.Run(name, func(t *testing.T) {
				ctx := NewEvaluationContext(semantic.ModuleOptions{})
				provider := &legacyMemoryIOFileSystem{
					testFileSystem: &testFileSystem{entries: map[string]VBAFileInfo{}, current: "/"},
				}
				ctx.SetFileSystem(provider)
				number := 270 + i*2
				source := fmt.Sprintf("Open %q For %s Access %s%s As #%d",
					fmt.Sprintf("shared-default-%d.txt", i), test.mode, test.access, lockClause, number)
				if err := executeFileSourceResultForTest(ctx, source); err != nil {
					t.Fatalf("%s: %v", source, err)
				}
				file := ctx.openFiles[number]
				if file == nil {
					t.Fatalf("%s did not register its file number", source)
				}
				if file.lock != VBAFileShared {
					t.Fatalf("%s lock = %d, want Shared", source, file.lock)
				}
				if err := ctx.CloseFileNumber(number); err != nil {
					t.Fatalf("close %s: %v", source, err)
				}
			})
		}
	}
}


// TestSeekSequentialModesMovesAndExtendsAccordingToAccess verifies the
// MS-VBAL Seek file-size rule for sequential Input, Output, and Append files.
// Read-only Input may reposition but must not extend; writable sequential
// modes extend to the requested byte position.
func TestSeekSequentialModesMovesAndExtendsAccordingToAccess(t *testing.T) {
	tests := []struct {
		name       string
		mode       VBAFileMode
		access     VBAFileAccess
		initial    string
		wantSize   int64
	}{
		{name: "Input read-only does not extend", mode: VBAFileInput, access: VBAFileRead, initial: "abcdefgh", wantSize: 8},
		{name: "Output writable extends", mode: VBAFileOutput, access: VBAFileWrite, initial: "", wantSize: 4},
		{name: "Append writable extends", mode: VBAFileAppend, access: VBAFileWrite, initial: "ab", wantSize: 4},
	}
	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := fmt.Sprintf("seek-sequential-%d.dat", i)
			stream := &memoryVBAStream{data: []byte(test.initial)}
			fs.files[path] = stream
			number := 310 + i
			if err := ctx.OpenFileNumber(number, path, test.mode, test.access); err != nil {
				t.Fatalf("OpenFileNumber: %v", err)
			}
			if err := executeFileSourceResultForTest(ctx, fmt.Sprintf("Seek #%d, 4", number)); err != nil {
				t.Fatalf("source-level Seek: %v", err)
			}
			if position, err := stream.Seek(0, io.SeekCurrent); err != nil || position != 3 {
				t.Fatalf("stream cursor = %d, %v; want zero-based byte offset 3", position, err)
			}
			if size, err := ctx.LOF(number); err != nil || int64(size) != test.wantSize {
				t.Fatalf("LOF = %d, %v; want %d", size, err, test.wantSize)
			}
			if err := ctx.CloseFileNumber(number); err != nil {
				t.Fatalf("CloseFileNumber: %v", err)
			}
		})
	}
}


// invalidWriteCountVBAStream violates io.Writer's byte-count contract without
// consuming bytes, allowing file-I/O state handling to be checked independently.
type invalidWriteCountVBAStream struct {
	VBAFileStream
	count int
}

func (s invalidWriteCountVBAStream) Write([]byte) (int, error) {
	return s.count, nil
}

func TestWriteFileNumberRejectsInvalidProviderByteCountsWithoutStateChanges(t *testing.T) {
	for _, count := range []int{-1, 5} {
		t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
			ctx, fs := newFileIOContext()
			path := "invalid-write-count.dat"
			base := &memoryVBAStream{data: []byte("original")}
			fs.files[path] = base
			if err := ctx.OpenFileNumber(311, path, VBAFileBinary, VBAFileReadWrite); err != nil {
				t.Fatal(err)
			}
			ctx.openFiles[311].stream = invalidWriteCountVBAStream{VBAFileStream: base, count: count}

			written, err := ctx.WriteFileNumber(311, []byte("data"))
			if err == nil || !strings.Contains(err.Error(), "invalid byte count") {
				t.Fatalf("WriteFileNumber error = %v; want invalid byte-count error", err)
			}
			if written != 0 {
				t.Fatalf("reported bytes written = %d; want 0 for invalid provider count", written)
			}
			if got := string(base.data); got != "original" {
				t.Fatalf("file data = %q; want unchanged original contents", got)
			}
			if position, seekErr := base.Seek(0, io.SeekCurrent); seekErr != nil || position != 0 {
				t.Fatalf("provider cursor = %d, %v; want unchanged position 0", position, seekErr)
			}
			if loc, locErr := ctx.Loc(311); locErr != nil || loc != 0 {
				t.Fatalf("Loc = %d, %v; want unchanged 0", loc, locErr)
			}
			if err := ctx.CloseFileNumber(311); err != nil {
				t.Fatal(err)
			}
		})
	}
}


func TestPutRejectsUnopenedFileBeforeEvaluatingDataExpression(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := `On Error Resume Next
Put #1,, 1 / 0`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute Put against unopened file: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 52 {
		t.Fatalf("Err.Number = %d, %v; want 52 (Bad file name or number), before evaluating data expression", got, err)
	}
}


func TestGetRejectsUnopenedFileBeforeResolvingTarget(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := `Dim values() As Integer
On Error Resume Next
Get #1,, values`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute Get against unopened file: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 52 {
		t.Fatalf("Err.Number = %d, %v; want 52 (Bad file name or number), before resolving the unallocated target array", got, err)
	}
}


func TestSeekRejectsUnopenedFileBeforeEvaluatingPosition(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := `On Error Resume Next
Seek #1, 1 / 0`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute Seek against unopened file: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 52 {
		t.Fatalf("Err.Number = %d, %v; want 52 (Bad file name or number), before evaluating position", got, err)
	}
}


func TestSequentialFileStatementsRejectUnopenedHandleBeforeExpressions(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{name: "Input", source: "Input #1, missingTarget"},
		{name: "Write", source: "Write #1, 1 / 0"},
		{name: "Print", source: "Print #1, 1 / 0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			source := "On Error Resume Next\n" + test.source
			if err := executeFileSourceResultForTest(ctx, source); err != nil {
				t.Fatalf("execute %s against unopened file: %v", test.name, err)
			}
			value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
			if err != nil {
				t.Fatalf("read Err.Number: %v", err)
			}
			got, err := value.Int64()
			if err != nil || got != 52 {
				t.Fatalf("Err.Number = %d, %v; want 52 before evaluating %s operands", got, err, test.name)
			}
		})
	}
}


func TestWidthRejectsUnopenedFileBeforeEvaluatingLineWidth(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	source := `On Error Resume Next
Width #1, 1 / 0`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute Width against unopened file: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 52 {
		t.Fatalf("Err.Number = %d, %v; want 52 before evaluating line width", got, err)
	}
}


func TestOpenRejectsDuplicateFileNumberBeforeEvaluatingLen(t *testing.T) {
	ctx, provider := newFileIOContext()
	source := `Open "already-open.bin" For Binary As #1
On Error Resume Next
Open "second.bin" For Random As #1 Len = 1 / 0`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute duplicate Open: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 55 {
		t.Fatalf("Err.Number = %d, %v; want 55 (File already open) before evaluating Len", got, err)
	}
	if ctx.openFiles[1] == nil || ctx.openFiles[1].path != "already-open.bin" {
		t.Fatalf("duplicate Open replaced the existing association: %#v", ctx.openFiles[1])
	}
	if provider.files["second.bin"] != nil {
		t.Fatal("duplicate Open must not create or open the second path")
	}
	if err := ctx.CloseFileNumber(1); err != nil {
		t.Fatal(err)
	}
}


func TestCloseIgnoresUnopenedFileNumbersAndContinuesList(t *testing.T) {
	ctx, _ := newFileIOContext()
	source := `Open "close-list.txt" For Output As #2
On Error Resume Next
Close #1, #2`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute Close with unopened and open file numbers: %v", err)
	}
	if ctx.openFiles[2] != nil {
		t.Fatalf("Close did not close the later open file number: %#v", ctx.openFiles[2])
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 0 {
		t.Fatalf("Err.Number = %d, %v; unopened file numbers in Close must be ignored without Error 52", got, err)
	}
}

func TestCloseSingleUnopenedFileNumberIsNoOp(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := executeFileSourceResultForTest(ctx, "On Error Resume Next\nClose #1"); err != nil {
		t.Fatalf("Close unopened file number: %v", err)
	}
	value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
	if err != nil {
		t.Fatalf("read Err.Number: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 0 {
		t.Fatalf("Err.Number = %d, %v; Close of an unopened file number is a no-op, want no error", got, err)
	}
}


func TestOpenDuplicateFileNumberTakesPriorityOverDuplicatePath(t *testing.T) {
	ctx, fs := newFileIOContext()
	fs.files["occupied-path.bin"] = &memoryVBAStream{data: []byte("preserve me")}
	if err := ctx.OpenFileNumber(1, "occupied-number.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatalf("open occupied file number: %v", err)
	}
	if err := ctx.OpenFileNumber(2, "occupied-path.bin", VBAFileBinary, VBAFileReadWrite); err != nil {
		t.Fatalf("open occupied path under second number: %v", err)
	}
	first := ctx.openFiles[1]
	second := ctx.openFiles[2]
	before := append([]byte(nil), fs.files["occupied-path.bin"].data...)

	err := ctx.OpenFileNumber(1, "occupied-path.bin", VBAFileOutput, VBAFileWrite)
	if !errors.Is(err, ErrFileAlreadyOpen) {
		t.Fatalf("Open duplicate file number and path error = %v; want ErrFileAlreadyOpen", err)
	}
	if strings.Contains(err.Error(), "path") {
		t.Fatalf("duplicate path check ran before duplicate file-number check: %v", err)
	}
	if ctx.openFiles[1] != first || ctx.openFiles[2] != second {
		t.Fatalf("failed Open changed existing associations: %#v", ctx.openFiles)
	}
	if got := fs.files["occupied-path.bin"].data; !bytes.Equal(got, before) {
		t.Fatalf("failed Open changed target contents: got %q, want %q", got, before)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("close test handles: %v", err)
	}
}


func TestOpenOutputAndAppendRejectAlreadyAssociatedPath(t *testing.T) {
	for _, existing := range []struct {
		name   string
		mode   VBAFileMode
		access VBAFileAccess
	}{
		{name: "Input", mode: VBAFileInput, access: VBAFileRead},
		{name: "Binary", mode: VBAFileBinary, access: VBAFileReadWrite},
		{name: "Random", mode: VBAFileRandom, access: VBAFileReadWrite},
	} {
		for _, attempted := range []string{"Output", "Append"} {
			t.Run(existing.name+"/"+attempted, func(t *testing.T) {
				ctx, fs := newFileIOContext()
				before := append([]byte(nil), fs.files["input.txt"].data...)
				source := "Open \"input.txt\" For " + existing.name + " As #1\nOn Error Resume Next\nOpen \"input.txt\" For " + attempted + " As #2"
				if err := executeFileSourceResultForTest(ctx, source); err != nil {
					t.Fatalf("execute duplicate-path Open: %v", err)
				}
				value, err := ctx.Evaluate(parseFileIOBuiltinExpr(t, "Err.Number"))
				if err != nil {
					t.Fatalf("read Err.Number: %v", err)
				}
				got, err := value.Int64()
				if err != nil || got != 55 {
					t.Fatalf("Err.Number = %d, %v; want 55 for %s after %s association", got, err, attempted, existing.name)
				}
				if ctx.openFiles[1] == nil || ctx.openFiles[1].path != "input.txt" {
					t.Fatalf("original %s association was lost: %#v", existing.name, ctx.openFiles[1])
				}
				if ctx.openFiles[2] != nil {
					t.Fatalf("second file number unexpectedly opened: %#v", ctx.openFiles[2])
				}
				if got := fs.files["input.txt"].data; !bytes.Equal(got, before) {
					t.Fatalf("rejected %s changed existing file contents: got %q, want %q", attempted, got, before)
				}
				if err := ctx.CloseFileNumber(1); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestOpenAllowsReadAndRandomAssociationsForAlreadyOpenPath(t *testing.T) {
	for _, test := range []struct {
		name  string
		mode  VBAFileMode
		access VBAFileAccess
	}{
		{name: "Input", mode: VBAFileInput, access: VBAFileRead},
		{name: "Binary", mode: VBAFileBinary, access: VBAFileReadWrite},
		{name: "Random", mode: VBAFileRandom, access: VBAFileReadWrite},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, _ := newFileIOContext()
			path := "shared-read-association.dat"
			if err := ctx.OpenFileNumber(201, path, VBAFileBinary, VBAFileReadWrite); err != nil {
				t.Fatalf("open first association: %v", err)
			}
			if err := ctx.OpenFileNumber(202, path, test.mode, test.access); err != nil {
				t.Fatalf("%s should permit another association to an already-open path: %v", test.name, err)
			}
			if ctx.openFiles[201] == nil || ctx.openFiles[202] == nil {
				t.Fatalf("both file-number associations must remain open: %#v", ctx.openFiles)
			}
			if ctx.openFiles[201].path != path || ctx.openFiles[202].path != path {
				t.Fatalf("associations target unexpected paths: %q, %q", ctx.openFiles[201].path, ctx.openFiles[202].path)
			}
			if err := ctx.CloseFileNumber(202); err != nil {
				t.Fatalf("close second association: %v", err)
			}
			if ctx.openFiles[201] == nil {
				t.Fatal("closing second association removed the first file number")
			}
			if err := ctx.CloseFileNumber(201); err != nil {
				t.Fatalf("close first association: %v", err)
			}
		})
	}
}

func TestResetClosesAllFilesAndReleasesLocks(t *testing.T) {
	ctx, fs := newFileIOContext()
	source := `Open "reset-first.dat" For Binary As #61
Open "reset-second.dat" For Random As #62
Lock #61, 3 To 7
Lock #62, 2 To 4
Reset`
	if err := executeFileSourceResultForTest(ctx, source); err != nil {
		t.Fatalf("execute Reset: %v", err)
	}
	if len(ctx.openFiles) != 0 {
		t.Fatalf("Reset left file associations open: %#v", ctx.openFiles)
	}
	for _, path := range []string{"reset-first.dat", "reset-second.dat"} {
		stream := fs.files[path]
		if stream == nil || !stream.closed {
			t.Fatalf("Reset did not close %q: %#v", path, stream)
		}
		if len(stream.locks) != 0 {
			t.Fatalf("Reset left provider locks on %q: %#v", path, stream.locks)
		}
	}
}


func TestSequentialLockRangesShareWholeFileProviderLockUntilLastUnlock(t *testing.T) {
	ctx, fs := newFileIOContext()
	path := "sequential-multiple-locks.txt"
	if err := executeFileSourceResultForTest(ctx, `Open "`+path+`" For Output As #57
Lock #57, 2 To 4
Lock #57, 8 To 10
Unlock #57, 2 To 4`); err != nil {
		t.Fatalf("execute sequential multi-range Lock/Unlock: %v", err)
	}
	file := ctx.openFiles[57]
	if file == nil {
		t.Fatal("sequential file association unexpectedly closed")
	}
	if _, exists := file.locked[vbaFileRange{start: 2, end: 4}]; exists {
		t.Fatal("first exact VBA lock range remains after matching Unlock")
	}
	if _, exists := file.locked[vbaFileRange{start: 8, end: 10}]; !exists {
		t.Fatal("second exact VBA lock range was lost when first range was unlocked")
	}
	stream := fs.files[path]
	if len(stream.locks) != 1 {
		t.Fatalf("provider whole-file lock was released too early: %#v", stream.locks)
	}
	if _, exists := stream.locks[vbaFileRange{}]; !exists {
		t.Fatalf("sequential mode provider lock should cover whole file: %#v", stream.locks)
	}
	if err := executeFileSourceResultForTest(ctx, "Unlock #57"); err != nil {
		t.Fatalf("Unlock all sequential ranges: %v", err)
	}
	if len(file.locked) != 0 || len(file.lockedProviderRefs) != 0 || len(stream.locks) != 0 {
		t.Fatalf("Unlock all did not clear both lock layers: interpreter=%#v refs=%#v provider=%#v", file.locked, file.lockedProviderRefs, stream.locks)
	}
	if err := ctx.CloseFileNumber(57); err != nil {
		t.Fatal(err)
	}
}


func TestLockSinglePositionDefaultsToOneByteOrRecord(t *testing.T) {
	ctx, fs := newFileIOContext()
	if err := executeFileSourceResultForTest(ctx, `Open "single-position-lock.dat" For Binary As #58
Lock #58, 6`); err != nil {
		t.Fatalf("execute single-position Lock: %v", err)
	}
	want := vbaFileRange{start: 6, end: 6}
	file := ctx.openFiles[58]
	if file == nil {
		t.Fatal("file association unexpectedly missing")
	}
	if _, exists := file.locked[want]; !exists {
		t.Fatalf("single-position Lock bookkeeping = %#v, want %#v", file.locked, want)
	}
	if _, exists := fs.files["single-position-lock.dat"].locks[want]; !exists {
		t.Fatalf("single-position provider lock = %#v, want %#v", fs.files["single-position-lock.dat"].locks, want)
	}
	if err := executeFileSourceResultForTest(ctx, "Unlock #58, 6"); err != nil {
		t.Fatalf("execute matching single-position Unlock: %v", err)
	}
	if len(file.locked) != 0 || len(fs.files["single-position-lock.dat"].locks) != 0 {
		t.Fatalf("matching single-position Unlock left locks: interpreter=%#v provider=%#v", file.locked, fs.files["single-position-lock.dat"].locks)
	}
	if err := ctx.CloseFileNumber(58); err != nil {
		t.Fatal(err)
	}
}

func TestRandomPutFullWriteWithProviderErrorPublishesRecordLoc(t *testing.T) {
	providerErr := errors.New("record accepted with provider warning")
	ctx, fs := newFileIOContext()
	path := "full-write-error-record.bin"
	fs.files[path] = &memoryVBAStream{data: []byte{0, 0, 0, 0, 0, 0}}
	if err := ctx.OpenFileNumber(52, path, VBAFileRandom, VBAFileReadWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetRandomRecordLength(52, 3); err != nil {
		t.Fatal(err)
	}
	file := ctx.openFiles[52]
	file.stream = fullWriteErrorVBAStream{VBAFileStream: file.stream, writeErr: providerErr}

	err := ctx.PutFileRecord(52, 2, []byte{7, 8, 9})
	if !errors.Is(err, providerErr) {
		t.Fatalf("PutFileRecord error = %v, want provider error", err)
	}
	if got, want := fs.files[path].data, []byte{0, 0, 0, 7, 8, 9}; !bytes.Equal(got, want) {
		t.Fatalf("record bytes = %v, want %v", got, want)
	}
	if got, locErr := ctx.Loc(52); locErr != nil || got != 2 {
		t.Fatalf("Random Loc after fully accepted Put = %d, %v; want 2", got, locErr)
	}
	if position, seekErr := fs.files[path].Seek(0, io.SeekCurrent); seekErr != nil || position != 6 {
		t.Fatalf("stream position after full write with error = %d, %v; want payload end 6", position, seekErr)
	}
}
