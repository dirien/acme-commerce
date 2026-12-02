// Package server implements the inventory API defined in api/inventory.yaml.
package server

import (
	"context"
	"errors"
	"fmt"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
	"github.com/dirien/acme-commerce/services/inventory/internal/store"
)

// ServiceName is reported by the health endpoint.
const ServiceName = "inventory"

const healthy = "ok"

var _ api.StrictServerInterface = (*Server)(nil)

// Server serves the inventory API from a store.
type Server struct {
	store *store.Store
}

// New returns a Server backed by st.
func New(st *store.Store) *Server {
	return &Server{store: st}
}

// GetHealth reports that the service is up.
func (s *Server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: healthy, Service: ServiceName}, nil
}

// ListProducts returns the catalog, optionally filtered to in-stock items only.
func (s *Server) ListProducts(
	_ context.Context, req api.ListProductsRequestObject,
) (api.ListProductsResponseObject, error) {
	products := s.store.List()

	if req.Params.InStock != nil && *req.Params.InStock {
		filtered := products[:0]

		for _, p := range products {
			if p.Stock > 0 {
				filtered = append(filtered, p)
			}
		}

		products = filtered
	}

	return api.ListProducts200JSONResponse(products), nil
}

// GetProduct returns one product by SKU.
func (s *Server) GetProduct(_ context.Context, req api.GetProductRequestObject) (api.GetProductResponseObject, error) {
	product, err := s.store.Get(req.Sku)
	if errors.Is(err, store.ErrNotFound) {
		return api.GetProduct404JSONResponse{Error: err.Error()}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("get product %s: %w", req.Sku, err)
	}

	return api.GetProduct200JSONResponse(product), nil
}

// CreateReservation takes stock out of a product.
func (s *Server) CreateReservation(
	_ context.Context,
	req api.CreateReservationRequestObject,
) (api.CreateReservationResponseObject, error) {
	product, err := s.store.Reserve(req.Body.Sku, req.Body.Quantity)

	switch {
	case errors.Is(err, store.ErrNotFound):
		return api.CreateReservation404JSONResponse{Error: err.Error()}, nil
	case errors.Is(err, store.ErrInsufficientStock):
		return api.CreateReservation409JSONResponse{Error: err.Error()}, nil
	case err != nil:
		return nil, fmt.Errorf("reserve %s: %w", req.Body.Sku, err)
	default:
		return api.CreateReservation201JSONResponse(product), nil
	}
}
