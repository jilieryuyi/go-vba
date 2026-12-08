package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type retryCloseVBAStream struct {
	*memoryVBAStream
	failures int
	attempts int
}

func (s *retryCloseVBAStream) Close() error {
	s.attempts++
	if s.failures > 0 {
		s.failures--
		return errors.New("injected stream close failure")
	}
	return s.memoryVBAStream.Close()
}

func TestCloseAllFilesAggregatesFailuresAndRetainsOnlyFailedStreams(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(1, "first.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	if err := ctx.OpenFileNumber(2, "second.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	first := &retryCloseVBAStream{memoryVBAStream: &memoryVBAStream{}, failures: 1}
	second := &retryCloseVBAStream{memoryVBAStream: &memoryVBAStream{}}
	ctx.openFiles[1].stream = first
	ctx.openFiles[2].stream = second

	if err := ctx.CloseAllFiles(); err == nil {
		t.Fatal("CloseAllFiles should report the failed stream")
	}
	if first.attempts != 1 || ctx.openFiles[1] == nil {
		t.Fatalf("failed stream attempts=%d registered=%v, want retained after one attempt", first.attempts, ctx.openFiles[1] != nil)
	}
	if second.attempts != 1 || ctx.openFiles[2] != nil || !second.closed {
		t.Fatalf("successful independent stream was not closed: attempts=%d registered=%v closed=%v", second.attempts, ctx.openFiles[2] != nil, second.closed)
	}
	if err := ctx.CloseAllFiles(); err != nil {
		t.Fatalf("retry CloseAllFiles: %v", err)
	}
	if first.attempts != 2 || ctx.openFiles[1] != nil || !first.closed {
		t.Fatalf("retry did not close retained stream: attempts=%d registered=%v closed=%v", first.attempts, ctx.openFiles[1] != nil, first.closed)
	}
}

func TestEvaluationContextRetainsFramesAndEnvironmentsUntilFilesClose(t *testing.T) {
	ctx, _ := newFileIOContext()
	if err := ctx.OpenFileNumber(1, "dependent.txt", VBAFileOutput, VBAFileWrite); err != nil {
		t.Fatal(err)
	}
	stream := &retryCloseVBAStream{memoryVBAStream: &memoryVBAStream{}, failures: 1}
	ctx.openFiles[1].stream = stream

	state := &environmentOwnedObjectState{}
	moduleEnvironment := newCleanupTestEnvironment(t, state)
	ctx.modules["probe"] = &moduleRuntime{module: &ast.Module{Name: "FileCloseDependency"}, variables: moduleEnvironment}
	ctx.rootVariables = NewEnvironment()
	ctx.Variables = ctx.rootVariables

	frame := NewEnvironment()
	if err := frame.Declare("frameObject", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report injected file close failure")
	}
	if stream.attempts != 1 || ctx.openFiles[1] == nil {
		t.Fatal("failed file stream was not retained for retry")
	}
	if state.releases != 0 {
		t.Fatalf("dependent object references released before file close succeeded: %d", state.releases)
	}
	if ctx.modules["probe"].variables != moduleEnvironment {
		t.Fatal("module environment was discarded while file close remained pending")
	}
	if len(ctx.pendingFrameCleanup) != 1 || ctx.pendingFrameCleanup[0] != frame {
		t.Fatal("pending procedure frame was cleaned before file close succeeded")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if stream.attempts != 2 || ctx.openFiles[1] != nil {
		t.Fatalf("file close retry state: attempts=%d registered=%v", stream.attempts, ctx.openFiles[1] != nil)
	}
	if !ctx.closed || state.releases != 2 {
		t.Fatalf("teardown did not finish after file close: closed=%v releases=%d, want 2", ctx.closed, state.releases)
	}
}
