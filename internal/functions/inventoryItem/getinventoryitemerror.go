package inventoryItem

import (
	"context"

	runtimecfg "github.com/gorundebug/servicelib/runtime/config"

	"github.com/gorundebug/servicelib/runtime"
	"github.com/gorundebug/servicelib/runtime/environment"
	"github.com/gorundebug/servicelib/transformation"

	"github.com/gorundebug/model_go/pkg/types"

	inventorytypes "github.com/gorundebug/inventoryservice/internal/types"
)

var _ transformation.MapFunction[*inventorytypes.InventoryFailure, *types.OrderItemResult] = (*GetInventoryItemError)(nil)

// GetInventoryItemError has this behaviour:
//
// When inventory processing fails, return an OUT_OF_STOCK result with the available quantity reported by the
// inventory check.
// Preserve the order and item identity, requested quantity and unit price, and add the message that inventory is out
// of stock.
type GetInventoryItemError struct{}

func (f *GetInventoryItemError) Map(ctx context.Context, _ runtime.Stream, value *inventorytypes.InventoryFailure, out runtime.Collect[*types.OrderItemResult]) {
	item := value.Item
	out.Out(ctx, &types.OrderItemResult{
		OrderID:      item.OrderID,
		ItemID:       item.ItemID,
		SKU:          item.SKU,
		RequestedQty: item.Quantity,
		AvailableQty: value.AvailableQty,
		Reserved:     false,
		Status:       "OUT_OF_STOCK",
		UnitPrice:    item.UnitPrice,
		Error:        "inventory is out of stock",
	})
}

// GetInventoryItemErrorDependencies contains application-owned dependencies for this maker.
type GetInventoryItemErrorDependencies struct{}

// MakeGetInventoryItemError is instantiated once at application startup via its maker function.
// The returned instance has no built-in synchronization. Protect shared
// mutable state accessed by its handlers with external synchronization.
func MakeGetInventoryItemError(ctx context.Context, cfg *runtimecfg.MapStreamConfig, env environment.ServiceEnvironment, _ *GetInventoryItemErrorDependencies) (*GetInventoryItemError, error) {
	return &GetInventoryItemError{}, nil
}
