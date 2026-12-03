package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
