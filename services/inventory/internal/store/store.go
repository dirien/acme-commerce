// Package store keeps Acme's product catalog and stock in memory.
package store

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
)

var (
	// ErrNotFound means the SKU is not in the catalog.
	ErrNotFound = errors.New("product not found")
	// ErrInsufficientStock means fewer units are left than requested.
	ErrInsufficientStock = errors.New("insufficient stock")
)

//go:embed catalog.json
var catalogJSON []byte

// Store keeps products in memory. A real deployment would use Postgres.
type Store struct {
	mu       sync.RWMutex
	products map[string]*api.Product
}

// New returns a store seeded with the given products.
func New(seed []api.Product) *Store {
	store := &Store{products: make(map[string]*api.Product, len(seed))}

	for i := range seed {
		product := seed[i]
		store.products[product.Sku] = &product
	}

	return store
}

// List returns all products sorted by SKU.
func (s *Store) List() []api.Product {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]api.Product, 0, len(s.products))
	for _, product := range s.products {
		out = append(out, *product)
	}

	slices.SortFunc(out, func(a, b api.Product) int { return strings.Compare(a.Sku, b.Sku) })

	return out
}

// Get returns one product.
func (s *Store) Get(sku string) (api.Product, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	product, ok := s.products[sku]
	if !ok {
		return api.Product{}, ErrNotFound
	}

	return *product, nil
}

// Reserve takes qty units of sku out of stock. The stock check and the
// decrement happen under one write lock, so concurrent reservations cannot
// oversell.
func (s *Store) Reserve(sku string, qty int) (api.Product, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	product, ok := s.products[sku]
	if !ok {
		return api.Product{}, ErrNotFound
	}

	if product.Stock < qty {
		return api.Product{}, ErrInsufficientStock
	}

	product.Stock -= qty

	return *product, nil
}

// DefaultCatalog is the demo catalog the service starts with (catalog.json).
func DefaultCatalog() ([]api.Product, error) {
	var products []api.Product

	err := json.Unmarshal(catalogJSON, &products)
	if err != nil {
		return nil, fmt.Errorf("decode embedded catalog: %w", err)
	}

	return products, nil
}
