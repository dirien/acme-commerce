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
	ready       = "ready"
	orderPrefix = "ord_"
)

var _ api.StrictServerInterface = (*Server)(nil)

// Reserver takes stock out of inventory for one order line.
type Reserver interface {
	Reserve(ctx context.Context, item api.Item) error
}

// Healthchecker probes a downstream dependency for readiness.
type Healthchecker interface {
	CheckHealth(ctx context.Context) error
}

// Server keeps confirmed orders in memory and reserves stock for new ones.
type Server struct {
	mu        sync.Mutex
	orders    []api.Order
	inventory Reserver
	health    Healthchecker
	now       func() time.Time
}

// New returns a Server that reserves stock through inventory.
func New(inventory Reserver, now func() time.Time) *Server {
	return &Server{inventory: inventory, now: now, orders: []api.Order{}}
}

// WithHealthchecker attaches a Healthchecker used by GetReadyz.
func (s *Server) WithHealthchecker(h Healthchecker) *Server {
	s.health = h
	return s
}

// GetHealth reports that the service is up.
func (s *Server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: healthy, Service: ServiceName}, nil
}

// GetReadyz reports that the service is ready to accept traffic.
// It is not ready when the inventory service is unreachable.
func (s *Server) GetReadyz(ctx context.Context, _ api.GetReadyzRequestObject) (api.GetReadyzResponseObject, error) {
	if msg := s.inventoryHealthMsg(ctx); msg != "" {
		return api.GetReadyz503JSONResponse{Error: msg}, nil
	}

	return api.GetReadyz200JSONResponse{Status: ready, Service: ServiceName}, nil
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
	failure := s.reserveAll(ctx, req.Body.Items)
	if failure != nil {
		return api.CreateOrder409JSONResponse(*failure), nil
	}

	return api.CreateOrder201JSONResponse(s.confirm(*req.Body)), nil
}

// inventoryHealthMsg returns the error message from the inventory health check,
// or an empty string if the inventory is reachable or no checker is configured.
func (s *Server) inventoryHealthMsg(ctx context.Context) string {
	if s.health == nil {
		return ""
	}

	err := s.health.CheckHealth(ctx)
	if err != nil {
		return err.Error()
	}

	return ""
}

// reserveAll reserves every line in order and reports the first failure.
func (s *Server) reserveAll(ctx context.Context, items []api.Item) *api.Error {
	for _, item := range items {
		err := s.inventory.Reserve(ctx, item)
		if err != nil {
			return &api.Error{Error: err.Error()}
		}
	}

	return nil
}

func (s *Server) confirm(request api.OrderRequest) api.Order {
	s.mu.Lock()
	defer s.mu.Unlock()

	order := api.Order{
		Id:         fmt.Sprintf("%s%04d", orderPrefix, len(s.orders)+1),
		CustomerId: request.CustomerId,
		Items:      request.Items,
		Status:     api.Confirmed,
		CreatedAt:  s.now().UTC(),
	}
	s.orders = append(s.orders, order)

	return order
}
