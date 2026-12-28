package endpoint

import (
	"context"

	runtimecfg "github.com/gorundebug/servicelib/runtime/config"

	datasourcegrpc "github.com/gorundebug/servicelib/datasource/grpc"
	"github.com/gorundebug/servicelib/runtime"
	"github.com/gorundebug/servicelib/runtime/environment"
	"github.com/gorundebug/servicelib/runtime/environment/log"

	"github.com/gorundebug/inventory_service_api/pkg/generated/proto/inventoryserviceapi/processorderitem"
	"github.com/gorundebug/model_go/pkg/types"
)

// ProcessOrderItemSourceType is the typed handler function for the ProcessOrderItemSource gRPC endpoint.
type ProcessOrderItemSourceType = datasourcegrpc.UnaryHandler[*processorderitem.ProcessOrderItemRequest, *processorderitem.ProcessOrderItemResponse]

// processOrderItemHandler is a type alias for the EndpointHandler generic instantiation used throughout this file.
type processOrderItemHandler = datasourcegrpc.EndpointHandler[ProcessOrderItemSourceHandlerState, *processorderitem.ProcessOrderItemRequest, *processorderitem.ProcessOrderItemResponse, *types.OrderItem, *types.OrderItemResult, error]

var _ processOrderItemHandler = (*ProcessOrderItemSource)(nil)

func MakeEndpointConsumerProcessOrderItemSource(stream runtime.TypedInputStream[*types.OrderItem, *types.OrderItemResult, error], handler processOrderItemHandler) (runtime.Consumer[*types.OrderItem], ProcessOrderItemSourceType, error) {
	return datasourcegrpc.MakeGRPCNoStreamingEndpointConsumer[ProcessOrderItemSourceHandlerState, *processorderitem.ProcessOrderItemRequest, *processorderitem.ProcessOrderItemResponse, *types.OrderItem, *types.OrderItemResult, error](stream, handler)
}

// ProcessOrderItemSourceHandlerState holds per-request state created by BeginRequest for each incoming gRPC request.
type ProcessOrderItemSourceHandlerState struct {
}

// ProcessOrderItemSource has this behaviour:
//
// Reserve inventory for one order item using its order ID, item ID, SKU, and quantity.
// Return the available quantity, reservation outcome, and status. The caller combines this response with the original
// identity, requested quantity, and unit price.
// If the inventory call fails, the caller returns a non-reserved PROCESSING_ERROR result with the failure message.
type ProcessOrderItemSource struct{}

func (ep *ProcessOrderItemSource) BeginRequest(ctx context.Context, _ datasourcegrpc.StreamContext[*types.OrderItem, *types.OrderItemResult, error]) (context.Context, ProcessOrderItemSourceHandlerState, error) {
	return ctx, ProcessOrderItemSourceHandlerState{}, nil
}

func (ep *ProcessOrderItemSource) ConsumeMessage(ctx context.Context, sc datasourcegrpc.StreamContext[*types.OrderItem, *types.OrderItemResult, error], handlerState ProcessOrderItemSourceHandlerState, req *processorderitem.ProcessOrderItemRequest, resultCtx datasourcegrpc.ResultContext[ProcessOrderItemSourceHandlerState, *types.OrderItem, *processorderitem.ProcessOrderItemResponse, *types.OrderItemResult, error], sender datasourcegrpc.Sender[*types.OrderItemResult, *processorderitem.ProcessOrderItemResponse]) (context.Context, error) {
	item := &types.OrderItem{
		OrderID:  req.OrderId,
		ItemID:   req.ItemId,
		SKU:      req.Sku,
		Quantity: int(req.Quantity),
	}

	resultCtx.SetResultCallback(req.ItemId, func(ctx context.Context, sc datasourcegrpc.StreamContext[*types.OrderItem, *types.OrderItemResult, error], _ ProcessOrderItemSourceHandlerState, value *types.OrderItemResult, sender datasourcegrpc.Sender[*types.OrderItemResult, *processorderitem.ProcessOrderItemResponse]) bool {
		if err := sender.Send(ctx, &processorderitem.ProcessOrderItemResponse{
			AvailableQty: int32(value.AvailableQty),
			Reserved:     value.Reserved,
			Status:       value.Status,
		}); err != nil {
			sc.Logger.Error(ctx, "failed to send order item response", log.Err(err))
		}
		return true
	})

	sc.Collect(ctx, item)
	return ctx, nil
}

func (ep *ProcessOrderItemSource) GetMessageID(_ context.Context, _ datasourcegrpc.StreamContext[*types.OrderItem, *types.OrderItemResult, error], _ ProcessOrderItemSourceHandlerState, value *types.OrderItemResult) string {
	return value.ItemID
}

func (ep *ProcessOrderItemSource) Eof(_ context.Context, _ datasourcegrpc.StreamContext[*types.OrderItem, *types.OrderItemResult, error], _ ProcessOrderItemSourceHandlerState) {
}

func (ep *ProcessOrderItemSource) EndRequest(_ context.Context, _ datasourcegrpc.StreamContext[*types.OrderItem, *types.OrderItemResult, error], err error, _ ProcessOrderItemSourceHandlerState) error {
	return err
}

// ProcessOrderItemSourceDependencies contains application-owned dependencies for this maker.
type ProcessOrderItemSourceDependencies struct{}

// MakeProcessOrderItemSource implements the handler for the ProcessOrderItemSource gRPC source endpoint.
func MakeProcessOrderItemSource(ctx context.Context, cfg *runtimecfg.GrpcEndpointConfig, env environment.ServiceEnvironment, _ *ProcessOrderItemSourceDependencies) (*ProcessOrderItemSource, error) {
	return &ProcessOrderItemSource{}, nil
}
