package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/dirien/acme-commerce/services/orders/internal/api"
	"github.com/dirien/acme-commerce/services/orders/internal/inventoryclient"
)

// ErrReservationFailed means inventory did not reserve the stock.
var ErrReservationFailed = errors.New("reservation failed")

// InventoryReserver reserves stock through the generated inventory client.
type InventoryReserver struct {
	client inventoryclient.ClientWithResponsesInterface
}

// NewInventoryReserver returns a Reserver backed by the inventory API.
func NewInventoryReserver(client inventoryclient.ClientWithResponsesInterface) *InventoryReserver {
	return &InventoryReserver{client: client}
}

// Reserve asks inventory to take item.Quantity units of item.Sku out of stock.
// It returns the unit price in cents from the inventory response so the caller
// can compute the order total.
func (r *InventoryReserver) Reserve(ctx context.Context, item api.Item) (int, error) {
	res, err := r.client.CreateReservationWithResponse(ctx, inventoryclient.ReservationRequest{
		Sku:      item.Sku,
		Quantity: item.Quantity,
	})
	if err != nil {
		return 0, fmt.Errorf("reserve %s: %w", item.Sku, err)
	}

	if res.StatusCode() != http.StatusCreated {
		return 0, fmt.Errorf("%w: %s: inventory returned %d", ErrReservationFailed, item.Sku, res.StatusCode())
	}

	if res.JSON201 != nil {
		return res.JSON201.PriceCents, nil
	}

	return 0, nil
}
