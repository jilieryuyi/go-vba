package interpreter

import (
    "errors"
    "testing"

    "github.com/jilieryuyi/go-vba/internal/semantic"
    "github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEvaluationContextCloseDefersEarlierQueueWorkRegisteredByLaterPhase(t *testing.T) {
    tests := []struct {
        name string
        seed func(*EvaluationContext, *int, *int)
        wantEarlier string
    }{
        {
            name: "enumerator callback registers Host lease cleanup",
            seed: func(ctx *EvaluationContext, enumeratorRuns, earlierRuns *int) {
                ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error {
                    *enumeratorRuns++
                    ctx.retainPendingHostLeaseCleanup(func() error {
                        *earlierRuns++
                        return nil
                    })
                    return nil
                }))
            },
            wantEarlier: "Host lease",
        },
        {
            name: "transaction callback registers enumerator cleanup",
            seed: func(ctx *EvaluationContext, transactionRuns, earlierRuns *int) {
                ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
                    *transactionRuns++
                    ctx.retainPendingEnumeratorCleanup(func() error {
                        *earlierRuns++
                        return nil
                    })
                    return nil
                }))
            },
            wantEarlier: "enumerator",
        },
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            ctx := NewEvaluationContext(semantic.ModuleOptions{})
            laterRuns := 0
            earlierRuns := 0
            test.seed(ctx, &laterRuns, &earlierRuns)

            err := ctx.Close()
            if !errors.Is(err, ErrHostCleanupPending) {
                t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
            }
            if laterRuns != 1 || earlierRuns != 0 {
                t.Fatalf("first Close callback counts: later=%d earlier=%d, want 1/0", laterRuns, earlierRuns)
            }
            if ctx.closed {
                t.Fatal("context closed while an earlier-phase obligation remained pending")
            }

            if err := ctx.Close(); err != nil {
                t.Fatalf("second Close should drain earlier-phase work and finish: %v", err)
            }
            if laterRuns != 1 || earlierRuns != 1 {
                t.Fatalf("final callback counts: later=%d earlier=%d, want 1/1", laterRuns, earlierRuns)
            }
            if !ctx.closed {
                t.Fatal("context did not close after the handed-off earlier-phase work drained")
            }
        })
    }
}

func TestEvaluationContextCloseStopsAfterFrameCallbackRegistersHostLease(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{})
    state := &cleanupHandoffState{context: ctx}
    frame := NewEnvironment()
    if err := frame.Declare("frameOwned", runtime.ObjectValue(&cleanupHandoffObject{state: state}), false); err != nil {
        t.Fatal(err)
    }
    ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

    err := ctx.Close()
    if !errors.Is(err, ErrHostCleanupPending) {
        t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
    }
    if state.closeRuns != 1 || state.callbackRuns != 0 {
        t.Fatalf("frame callback counts after first Close: release=%d host=%d, want 1/0", state.closeRuns, state.callbackRuns)
    }
    if len(ctx.pendingHostLeaseCleanup) != 1 {
        t.Fatalf("pending Host lease callbacks = %d, want 1", len(ctx.pendingHostLeaseCleanup))
    }
    if ctx.closed {
        t.Fatal("context closed while frame callback had transferred a Host lease obligation")
    }

    if err := ctx.Close(); err != nil {
        t.Fatalf("second Close should drain Host lease and finish teardown: %v", err)
    }
    if state.closeRuns != 1 || state.callbackRuns != 1 {
        t.Fatalf("final callback counts: release=%d host=%d, want 1/1", state.closeRuns, state.callbackRuns)
    }
    if !ctx.closed {
        t.Fatal("context did not close after Host lease cleanup")
    }
}

func TestEvaluationContextCloseStopsVariantAndLValueBackEdges(t *testing.T) {
    tests := []struct {
        name string
        enqueue func(*EvaluationContext, runtime.Variant)
    }{
        {
            name: "Variant callback registers Host lease",
            enqueue: func(ctx *EvaluationContext, value runtime.Variant) {
                ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(value))
            },
        },
        {
            name: "LValue callback registers Host lease",
            enqueue: func(ctx *EvaluationContext, value runtime.Variant) {
                ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(value))
            },
        },
    }

    for _, test := range tests {
        t.Run(test.name, func(t *testing.T) {
            ctx := NewEvaluationContext(semantic.ModuleOptions{})
            state := &cleanupHandoffState{context: ctx}
            test.enqueue(ctx, ownedLValueCleanupValue(t, &cleanupHandoffObject{state: state}))

            err := ctx.Close()
            if !errors.Is(err, ErrHostCleanupPending) {
                t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
            }
            if state.closeRuns != 1 || state.callbackRuns != 0 {
                t.Fatalf("first Close counts: object release=%d lease=%d, want 1/0", state.closeRuns, state.callbackRuns)
            }
            if len(ctx.pendingHostLeaseCleanup) != 1 || ctx.closed {
                t.Fatalf("Host lease queue=%d context.closed=%v; want 1/false", len(ctx.pendingHostLeaseCleanup), ctx.closed)
            }

            if err := ctx.Close(); err != nil {
                t.Fatalf("second Close should drain Host lease and finish: %v", err)
            }
            if state.closeRuns != 1 || state.callbackRuns != 1 || !ctx.closed {
                t.Fatalf("final state: release=%d lease=%d closed=%v, want 1/1/true", state.closeRuns, state.callbackRuns, ctx.closed)
            }
        })
    }
}

func TestEvaluationContextCloseStopsCloneRetryWhenReleaseRegistersHostLease(t *testing.T) {
    ctx := NewEvaluationContext(semantic.ModuleOptions{})
    state, source := newPartialCloneCleanupSource()
    state.context = ctx

    if _, err := ctx.cloneOwnedObjectReferences(source); !errors.Is(err, errPartialCloneForEnvironment) || !errors.Is(err, errPartialCloneRelease) {
        t.Fatalf("initial clone error = %v, want clone and rollback Release errors", err)
    }
    if len(ctx.pendingCloneCleanup) != 1 {
        t.Fatalf("pending Clone cleanup handles = %d, want 1", len(ctx.pendingCloneCleanup))
    }

    err := ctx.Close()
    if !errors.Is(err, ErrHostCleanupPending) {
        t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
    }
    if state.attempts != 2 || len(ctx.pendingHostLeaseCleanup) != 1 {
        t.Fatalf("after Clone retry: Release attempts=%d pending Host leases=%d, want 2/1", state.attempts, len(ctx.pendingHostLeaseCleanup))
    }
    if ctx.closed {
        t.Fatal("context closed while Clone retry had registered a Host lease")
    }

    if err := ctx.Close(); err != nil {
        t.Fatalf("second Close should drain Host lease and finish: %v", err)
    }
    if state.attempts != 2 || len(ctx.pendingCloneCleanup) != 0 || len(ctx.pendingHostLeaseCleanup) != 0 || !ctx.closed {
        t.Fatalf("final state: releases=%d Clone=%d Host=%d closed=%v, want 2/0/0/true", state.attempts, len(ctx.pendingCloneCleanup), len(ctx.pendingHostLeaseCleanup), ctx.closed)
    }
}

type lvalueToFrameHandoffObject struct { context *EvaluationContext; frame *Environment; closeRuns *int }

func (o *lvalueToFrameHandoffObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &lvalueToFrameHandoffObject{context: o.context, frame: o.frame, closeRuns: o.closeRuns}, nil
}

func (o *lvalueToFrameHandoffObject) Close() error {
	*o.closeRuns++
	o.context.pendingFrameCleanup = append(o.context.pendingFrameCleanup, o.frame)
	return nil
}

func TestEvaluationContextCloseDefersFrameRegisteredByLValueCleanup(t *testing.T) {
 ctx := NewEvaluationContext(semantic.ModuleOptions{})
 frame := NewEnvironment()
 closeRuns := 0
 value := ownedLValueCleanupValue(t, &lvalueToFrameHandoffObject{context:ctx, frame:frame, closeRuns:&closeRuns})
 ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(value))
 if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) { t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err) }
 if closeRuns != 1 || len(ctx.pendingFrameCleanup) != 1 || frame.closed { t.Fatalf("after first Close: callback=%d frame queue=%d frame.closed=%v, want 1/1/false", closeRuns, len(ctx.pendingFrameCleanup), frame.closed) }
 if ctx.closed { t.Fatal("context closed while LValue callback handed off a Frame obligation") }
 if err := ctx.Close(); err != nil { t.Fatalf("second Close: %v", err) }
 if closeRuns != 1 || len(ctx.pendingFrameCleanup) != 0 || !frame.closed || !ctx.closed { t.Fatalf("final state: callback=%d frame queue=%d frame.closed=%v context.closed=%v", closeRuns, len(ctx.pendingFrameCleanup), frame.closed, ctx.closed) }
}
