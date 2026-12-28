package endpoint

import (
	"context"
	"errors"
	"testing"

	"github.com/gorundebug/inventory_service_api/pkg/generated/proto/inventoryserviceapi/processorderitem"
	"github.com/gorundebug/model_go/pkg/types"
	grpc "github.com/gorundebug/servicelib/datasource/grpc"
	"github.com/gorundebug/servicelib/runtime"
	cfg "github.com/gorundebug/servicelib/runtime/config"
	"github.com/gorundebug/servicelib/runtime/environment"
	"github.com/gorundebug/servicelib/runtime/environment/log"
	"github.com/stretchr/testify/require"
)

type mappingEnvironment struct{ environment.ServiceEnvironment }

func (mappingEnvironment) Log() log.Logger { return log.NoopLogger{} }

type mappingStream struct {
	runtime.TypedSerializedStream[*types.OrderItem]
}

func (mappingStream) GetEnvironment() environment.ServiceEnvironment { return mappingEnvironment{} }

type itemResult struct {
	key      string
	callback grpc.ResultCallback[ProcessOrderItemSourceHandlerState, *types.OrderItem, *processorderitem.ProcessOrderItemResponse, *types.OrderItemResult, error]
}

func (r *itemResult) SetResultCallback(key string, callback grpc.ResultCallback[ProcessOrderItemSourceHandlerState, *types.OrderItem, *processorderitem.ProcessOrderItemResponse, *types.OrderItemResult, error]) {
	r.key, r.callback = key, callback
}
func (*itemResult) Done() {}

type itemSender func(context.Context, *processorderitem.ProcessOrderItemResponse) error

func (s itemSender) Send(ctx context.Context, value *processorderitem.ProcessOrderItemResponse) error {
	return s(ctx, value)
}

func TestProcessOrderItemSourceLifecycle(t *testing.T) {
	ctx := runtime.WithStreamId(t.Context(), "request-1")
	stream := mappingStream{}
	handler, err := MakeProcessOrderItemSource(ctx, &cfg.GrpcEndpointConfig{}, stream.GetEnvironment(), nil)
	require.NoError(t, err)
	for _, reserved := range []bool{true, false} {
		var values []*types.OrderItem
		var responses []*processorderitem.ProcessOrderItemResponse
		sc := runtime.MakeStreamContext[*types.OrderItem, *types.OrderItemResult, error](stream, nil, runtime.CollectFunc[*types.OrderItem](func(actual context.Context, value *types.OrderItem) {
			require.Equal(t, ctx, actual)
			values = append(values, value)
		}), runtime.CollectFunc[error](func(context.Context, error) { t.Fatal("unexpected error") }))
		result := &itemResult{}
		sender := itemSender(func(actual context.Context, value *processorderitem.ProcessOrderItemResponse) error {
			require.Equal(t, ctx, actual)
			responses = append(responses, value)
			return nil
		})
		work, state, err := handler.BeginRequest(ctx, sc)
		require.NoError(t, err)
		work, err = handler.ConsumeMessage(work, sc, state, &processorderitem.ProcessOrderItemRequest{
			OrderId:  "order-1",
			ItemId:   "item-1",
			Sku:      "SKU-001",
			Quantity: 2,
		}, result, sender)
		require.NoError(t, err)
		require.Equal(t, []*types.OrderItem{{OrderID: "order-1", ItemID: "item-1", SKU: "SKU-001", Quantity: 2}}, values)
		require.Empty(t, responses)
		require.NotNil(t, result.callback)
		status := "OUT_OF_STOCK"
		if reserved {
			status = "CONFIRMED"
		}
		graphResult := &types.OrderItemResult{
			ItemID:       "item-1",
			AvailableQty: 1,
			Reserved:     reserved,
			Status:       status,
		}
		require.Equal(t, result.key, handler.GetMessageID(work, sc, state, graphResult))
		require.True(t, result.callback(work, sc, state, graphResult, sender))
		handler.Eof(work, sc, state)
		require.NoError(t, handler.EndRequest(work, sc, nil, state))
		require.Len(t, responses, 1)
		require.EqualValues(t, 1, responses[0].AvailableQty)
		require.Equal(t, reserved, responses[0].Reserved)
		require.Equal(t, status, responses[0].Status)
		fault := errors.New("transport cancelled")
		work, state, err = handler.BeginRequest(ctx, sc)
		require.NoError(t, err)
		require.ErrorIs(t, handler.EndRequest(work, sc, fault, state), fault)
		require.Len(t, responses, 1)
	}
}
