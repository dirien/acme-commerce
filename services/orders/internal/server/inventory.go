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

// ErrInventoryUnreachable means the health check against inventory failed.
var ErrInventoryUnreachable = errors.New("inventory unreachable")

// InventoryReserver reserves stock through the generated inventory client.
type InventoryReserver struct {
	client inventoryclient.ClientWithResponsesInterface
}

// NewInventoryReserver returns a Reserver backed by the inventory API.
func NewInventoryReserver(client inventoryclient.ClientWithResponsesInterface) *InventoryReserver {
	return &InventoryReserver{client: client}
}

// CheckHealth calls inventory's /healthz to verify it is reachable.
func (r *InventoryReserver) CheckHealth(ctx context.Context) error {
	res, err := r.client.GetHealthWithResponse(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInventoryUnreachable, err)
	}

	if res.StatusCode() != http.StatusOK {
		return fmt.Errorf("%w: inventory returned %d", ErrInventoryUnreachable, res.StatusCode())
	}

	return nil
}

// Reserve asks inventory to take item.Quantity units of item.Sku out of stock.
func (r *InventoryReserver) Reserve(ctx context.Context, item api.Item) error {
	res, err := r.client.CreateReservationWithResponse(ctx, inventoryclient.ReservationRequest{
		Sku:      item.Sku,
		Quantity: item.Quantity,
	})
	if err != nil {
		return fmt.Errorf("reserve %s: %w", item.Sku, err)
	}

	if res.StatusCode() != http.StatusCreated {
		return fmt.Errorf("%w: %s: inventory returned %d", ErrReservationFailed, item.Sku, res.StatusCode())
	}

	return nil
}
