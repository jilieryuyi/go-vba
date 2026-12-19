package interpreter

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
		if !bytes.Equal(partial, []byte{0x30, 0x40}) {
			t.Fatalf("partial Get bytes = %v, want [48 64]", partial)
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

func TestRandomLocAndSeekUseRecordPositions(t *testing.T) {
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
	if got, err := ctx.Loc(5); err != nil || got != 1 {
		t.Fatalf("Loc after Seek #2 = %d, %v; want 1", got, err)
	}
	if got, err := ctx.SeekFileNumber(5, nil); err != nil || got != 2 {
		t.Fatalf("Seek() = %d, %v; want 2", got, err)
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
	if got, err := ctx.Loc(6); err != nil || got != 2 {
		t.Fatalf("Loc = %d, %v; want zero-based byte offset 2", got, err)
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

	t.Run("Random", func(t *testing.T) {
		ctx, _ := newFileIOContext()
		if err := ctx.OpenFileNumber(67, "invalid-random-put-count.dat", VBAFileRandom, VBAFileReadWrite); err != nil {
			t.Fatal(err)
		}
		if err := ctx.SetRandomRecordLength(67, 4); err != nil {
			t.Fatal(err)
		}
		file := ctx.openFiles[67]
		file.stream = invalidCountWriteVBAStream{VBAFileStream: file.stream, count: -1}
		err := ctx.PutFileRecord(67, 1, []byte{1, 2, 3})
		if err == nil || !strings.Contains(err.Error(), "invalid byte count -1") {
			t.Fatalf("PutFileRecord error = %v; want invalid provider count", err)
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
				ctx, _ := newFileIOContext()
				access := VBAFileRead
				if mode.put {
					access = VBAFileReadWrite
				}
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
			name:       "write at EOF extends only by payload and retains record-boundary cursor",
			initial:    []byte("AAAABBBB"),
			record:     3,
			payload:    []byte{9, 10},
			want:       []byte{'A', 'A', 'A', 'A', 'B', 'B', 'B', 'B', 9, 10},
			wantCursor: 12,
		},
		{
			name:       "sparse write beyond EOF leaves provider-created gap and aligns cursor",
			initial:    []byte("AAAA"),
			record:     3,
			payload:    []byte{9, 10},
			want:       []byte{'A', 'A', 'A', 'A', 0, 0, 0, 0, 9, 10},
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
	if got, err := ctx.Loc(85); err != nil || got != 1 {
		t.Fatalf("Loc at start of record 2 = %d, %v; want last completed record 1", got, err)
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
