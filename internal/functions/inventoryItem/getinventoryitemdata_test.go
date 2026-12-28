package inventoryItem

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gorundebug/servicelib/runtime"

	"github.com/gorundebug/model_go/pkg/types"

	inventorytypes "github.com/gorundebug/inventoryservice/internal/types"
)

// Inventory reservations must not overdraw stock. Accepted reservations return the requested quantity;
// rejected reservations return the current available quantity through the alternate result.

func makeTestInventory() *GetInventoryItemData {
	return &GetInventoryItemData{
		stock: map[string]*atomic.Int64{
			"SKU-001": atomicInt64(10),
			"SKU-002": atomicInt64(0),
		},
	}
}

func TestGetInventoryItemData_Process_Confirmed(t *testing.T) {
	f := makeTestInventory()
	var results []*types.OrderItemResult
	out := runtime.CollectFunc[*types.OrderItemResult](func(_ context.Context, v *types.OrderItemResult) {
		results = append(results, v)
	})
	var errs []*inventorytypes.InventoryFailure
	rout := runtime.CollectFunc[*inventorytypes.InventoryFailure](func(_ context.Context, v *inventorytypes.InventoryFailure) {
		errs = append(errs, v)
	})
	value := &types.OrderItem{OrderID: "order-1", ItemID: "item-1", SKU: "SKU-001", Quantity: 3, UnitPrice: 2.5}
	f.Process(context.Background(), nil, value, out, rout)
	assert.Empty(t, errs)
	assert.Equal(t, []*types.OrderItemResult{{
		OrderID: "order-1", ItemID: "item-1", SKU: "SKU-001",
		RequestedQty: 3, AvailableQty: 3, UnitPrice: 2.5,
		Reserved: true, Status: "CONFIRMED",
	}}, results)
	assert.EqualValues(t, 7, f.stock["SKU-001"].Load())
}

func TestGetInventoryItemData_Process_OutOfStock(t *testing.T) {
	f := makeTestInventory()
	var results []*types.OrderItemResult
	out := runtime.CollectFunc[*types.OrderItemResult](func(_ context.Context, v *types.OrderItemResult) {
		results = append(results, v)
	})
	var errs []*inventorytypes.InventoryFailure
	rout := runtime.CollectFunc[*inventorytypes.InventoryFailure](func(_ context.Context, v *inventorytypes.InventoryFailure) {
		errs = append(errs, v)
	})
	value := &types.OrderItem{OrderID: "order-2", ItemID: "item-2", SKU: "SKU-002", Quantity: 1}
	f.Process(context.Background(), nil, value, out, rout)
	assert.Empty(t, results)
	assert.Len(t, errs, 1)
	failure := errs[0]
	assert.Equal(t, "order-2", failure.Item.OrderID)
	assert.Equal(t, 0, failure.AvailableQty)
}

func TestGetInventoryItemData_Process_InsufficientStock(t *testing.T) {
	f := makeTestInventory()
	var results []*types.OrderItemResult
	out := runtime.CollectFunc[*types.OrderItemResult](func(_ context.Context, v *types.OrderItemResult) {
		results = append(results, v)
	})
	var errs []*inventorytypes.InventoryFailure
	rout := runtime.CollectFunc[*inventorytypes.InventoryFailure](func(_ context.Context, v *inventorytypes.InventoryFailure) {
		errs = append(errs, v)
	})
	value := &types.OrderItem{OrderID: "order-3", ItemID: "item-3", SKU: "SKU-001", Quantity: 100}
	f.Process(context.Background(), nil, value, out, rout)
	assert.Empty(t, results)
	assert.Len(t, errs, 1)
	failure := errs[0]
	assert.Same(t, value, failure.Item)
	assert.Equal(t, 10, failure.AvailableQty)
	assert.EqualValues(t, 10, f.stock["SKU-001"].Load())
}

func TestGetInventoryItemData_Process_UnknownSKU(t *testing.T) {
	f := makeTestInventory()
	var failures []*inventorytypes.InventoryFailure
	out := runtime.CollectFunc[*types.OrderItemResult](func(context.Context, *types.OrderItemResult) {
		t.Error("an unknown SKU must not be reserved")
	})
	rout := runtime.CollectFunc[*inventorytypes.InventoryFailure](func(_ context.Context, v *inventorytypes.InventoryFailure) {
		failures = append(failures, v)
	})
	value := &types.OrderItem{SKU: "missing", Quantity: 1}
	f.Process(t.Context(), nil, value, out, rout)
	assert.Equal(t, []*inventorytypes.InventoryFailure{{Item: value, AvailableQty: 0}}, failures)
}

func TestGetInventoryItemData_ConcurrentOrdersDoNotOverdraw(t *testing.T) {
	f, err := MakeGetInventoryItemData(t.Context(), nil, nil, nil)
	require.NoError(t, err)
	assert.Len(t, f.stock, 3)
	assert.EqualValues(t, 100, f.stock["SKU-001"].Load())
	assert.EqualValues(t, 50, f.stock["SKU-002"].Load())
	assert.EqualValues(t, 25, f.stock["SKU-003"].Load())

	var reserved, rejected atomic.Int64
	out := runtime.CollectFunc[*types.OrderItemResult](func(context.Context, *types.OrderItemResult) { reserved.Add(1) })
	rout := runtime.CollectFunc[*inventorytypes.InventoryFailure](func(context.Context, *inventorytypes.InventoryFailure) { rejected.Add(1) })
	var orders sync.WaitGroup
	for range 40 {
		orders.Go(func() {
			f.Process(t.Context(), nil, &types.OrderItem{SKU: "SKU-003", Quantity: 1}, out, rout)
		})
	}
	orders.Wait()
	assert.EqualValues(t, 25, reserved.Load())
	assert.EqualValues(t, 15, rejected.Load())
	assert.Zero(t, f.stock["SKU-003"].Load())
}
