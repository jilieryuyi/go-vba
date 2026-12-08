package govba

import (
	"context"
	"fmt"
)

// HostArgumentTransactionPayloadStageFunc executes VBA and returns a
// serialization produced by the Host adapter plus an in-process publisher.
// The payload is durably stored before Execute can record CommitDecided.
type HostArgumentTransactionPayloadStageFunc func(context.Context) ([]byte, HostArgumentTransactionPublishFunc, error)

// ExecuteWithStagingStore is the durable-payload variant of Execute. It
// persists the opaque adapter payload before allowing the commit decision.
// The adapter must ensure the payload contains everything needed to publish
// without rerunning VBA.
func (c *HostArgumentTransactionOperationCoordinator) ExecuteWithStagingStore(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	store HostArgumentTransactionStagingStore,
	stage HostArgumentTransactionPayloadStageFunc,
) (HostArgumentTransactionResolution, error) {
	if isNilInterface(store) || stage == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: staging store and payload stage callback are required", ErrInvalidHostArgumentTransaction)
	}
	return c.Execute(ctx, request, func(ctx context.Context) (HostArgumentTransactionPublishFunc, error) {
		payload, publish, err := callHostArgumentTransactionPayloadStage(stage, ctx)
		if err != nil { return nil, err }
		if publish == nil { return nil, fmt.Errorf("%w: payload stage returned nil publisher", ErrInvalidHostArgumentTransaction) }
		if err := store.Save(ctx, request, payload); err != nil { return nil, err }
		return publish, nil
	})
}

func callHostArgumentTransactionPayloadStage(stage HostArgumentTransactionPayloadStageFunc, ctx context.Context) (payload []byte, publish HostArgumentTransactionPublishFunc, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			payload = nil
			publish = nil
			err = fmt.Errorf("govba: Host argument transaction payload staging panicked: %v", recovered)
		}
	}()
	return stage(ctx)
}

// HostArgumentTransactionStoredPayloadPublishFunc publishes decoded adapter
// payload bytes. It must be idempotent for the operation ID across processes.
type HostArgumentTransactionStoredPayloadPublishFunc func(context.Context, HostArgumentTransactionOperationRequest, []byte) (string, error)

// RecoverStoredCommitDecision loads the durable staged payload and publishes
// it without invoking VBA or a staging callback.
func (c *HostArgumentTransactionOperationRecoveryCoordinator) RecoverStoredCommitDecision(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	store HostArgumentTransactionStagingStore,
	publish HostArgumentTransactionStoredPayloadPublishFunc,
) (HostArgumentTransactionResolution, error) {
	if isNilInterface(store) || publish == nil {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: staging store and stored-payload publisher are required", ErrInvalidHostArgumentTransaction)
	}
	return c.RecoverCommitDecision(ctx, request, func(ctx context.Context, request HostArgumentTransactionOperationRequest) (string, error) {
		payload, err := store.Load(ctx, request)
		if err != nil { return "", err }
		return callHostArgumentTransactionStoredPayloadPublish(publish, ctx, request, payload)
	})
}

func callHostArgumentTransactionStoredPayloadPublish(
	publish HostArgumentTransactionStoredPayloadPublishFunc,
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	payload []byte,
) (token string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			token = ""
			err = fmt.Errorf("govba: Host argument transaction stored-payload publisher panicked: %v", recovered)
		}
	}()
	return publish(ctx, request, payload)
}
