// Package server implements the orders API defined in api/orders.yaml.
package server

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/dirien/acme-commerce/services/orders/internal/api"
)

// ServiceName is reported by the health endpoint.
const ServiceName = "orders"

const (
	healthy     = "ok"
	orderPrefix = "ord_"
)

var _ api.StrictServerInterface = (*Server)(nil)

// Reserver takes stock out of inventory for one order line.
// It returns the unit price in cents so the caller can compute the order total.
type Reserver interface {
	Reserve(ctx context.Context, item api.Item) (int, error)
}

// Server keeps confirmed orders in memory and reserves stock for new ones.
type Server struct {
	mu        sync.Mutex
	orders    []api.Order
	inventory Reserver
	now       func() time.Time
}

// New returns a Server that reserves stock through inventory.
func New(inventory Reserver, now func() time.Time) *Server {
	return &Server{inventory: inventory, now: now, orders: []api.Order{}}
}

// GetHealth reports that the service is up.
func (s *Server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: healthy, Service: ServiceName}, nil
}

// ListOrders returns every order, oldest first.
func (s *Server) ListOrders(context.Context, api.ListOrdersRequestObject) (api.ListOrdersResponseObject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return api.ListOrders200JSONResponse(append([]api.Order(nil), s.orders...)), nil
}

// CreateOrder reserves stock for every line and confirms the order.
func (s *Server) CreateOrder(
	ctx context.Context,
	req api.CreateOrderRequestObject,
) (api.CreateOrderResponseObject, error) {
	totalCents, failure := s.reserveAll(ctx, req.Body.Items)
	if failure != nil {
		return api.CreateOrder409JSONResponse(*failure), nil
	}

	return api.CreateOrder201JSONResponse(s.confirm(*req.Body, totalCents)), nil
}

// reserveAll reserves every line in order. It returns the total price in cents
// (sum of price × quantity) or the first reservation failure.
func (s *Server) reserveAll(ctx context.Context, items []api.Item) (int, *api.Error) {
	totalCents := 0

	for _, item := range items {
		priceCents, err := s.inventory.Reserve(ctx, item)
		if err != nil {
			return 0, &api.Error{Error: err.Error()}
		}

		totalCents += priceCents * item.Quantity
	}

	return totalCents, nil
}

func (s *Server) confirm(request api.OrderRequest, totalCents int) api.Order {
	s.mu.Lock()
	defer s.mu.Unlock()

	order := api.Order{
		Id:         fmt.Sprintf("%s%04d", orderPrefix, len(s.orders)+1),
		CustomerId: request.CustomerId,
		Items:      request.Items,
		Status:     api.Confirmed,
		CreatedAt:  s.now().UTC(),
		TotalCents: totalCents,
	}
	s.orders = append(s.orders, order)

	return order
}
