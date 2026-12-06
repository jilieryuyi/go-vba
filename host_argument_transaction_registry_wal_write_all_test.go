package govba

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type walShortWriter struct {
	maxWrite int
}

func (w walShortWriter) Write(data []byte) (int, error) {
	if len(data) > w.maxWrite {
		data = data[:w.maxWrite]
	}
	return len(data), nil
}

type walZeroWriter struct{}

func (walZeroWriter) Write([]byte) (int, error) { return 0, nil }

type walErrorWriter struct {
	err error
}

func (w walErrorWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteAllHandlesShortWrites(t *testing.T) {
	payload := []byte("short writes must be completed")
	var output bytes.Buffer
	writer := &walBufferWriter{buffer: &output, maxWrite: 3}
	if err := writeAll(writer, payload); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(output.Bytes(), payload) {
		t.Fatalf("written bytes = %q, want %q", output.Bytes(), payload)
	}
}

func TestWriteAllRejectsZeroProgress(t *testing.T) {
	if err := writeAll(walZeroWriter{}, []byte("x")); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("writeAll error = %v, want io.ErrShortWrite", err)
	}
}

func TestWriteAllReturnsUnderlyingError(t *testing.T) {
	want := errors.New("injected write failure")
	if err := writeAll(walErrorWriter{err: want}, []byte("x")); !errors.Is(err, want) {
		t.Fatalf("writeAll error = %v, want %v", err, want)
	}
}

type walBufferWriter struct {
	buffer *bytes.Buffer
	maxWrite int
}

func (w *walBufferWriter) Write(data []byte) (int, error) {
	if len(data) > w.maxWrite {
		data = data[:w.maxWrite]
	}
	return w.buffer.Write(data)
}
