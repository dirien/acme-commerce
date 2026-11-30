package store_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
	"github.com/dirien/acme-commerce/services/inventory/internal/store"
)

func TestConcurrentReservations(t *testing.T) {
	t.Parallel()

	// Create a store with one product that has limited stock
	products := []api.Product{
		{
			Sku:   "TEST-SKU",
			Name:  "Test Product",
			Stock: 10,
		},
	}

	s := store.New(products)

	// Track successful reservations and errors
	var successCount int32
	var errorCount int32
	var wg sync.WaitGroup

	// Launch 20 goroutines that each try to reserve 1 unit
	// Since we only have 10 units, we expect 10 to succeed and 10 to fail
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Reserve("TEST-SKU", 1)
			if err == nil {
				atomic.AddInt32(&successCount, 1)
			} else {
				atomic.AddInt32(&errorCount, 1)
			}
		}()
	}

	wg.Wait()

	// Verify that we didn't oversell
	successReservations := atomic.LoadInt32(&successCount)
	errorReservations := atomic.LoadInt32(&errorCount)

	// We expect exactly 10 successful reservations (we had 10 units)
	assert.Equal(t, int32(10), successReservations, "expected 10 successful reservations")
	assert.Equal(t, int32(10), errorReservations, "expected 10 failed reservations")

	// Verify final stock is 0 (not negative, which would indicate overselling)
	product, err := s.Get("TEST-SKU")
	require.NoError(t, err)
	assert.Equal(t, 0, product.Stock, "stock should not be negative or over-reserved")
}

func TestConcurrentReservationsWithDifferentQuantities(t *testing.T) {
	t.Parallel()

	// Create a store with one product that has 50 units
	products := []api.Product{
		{
			Sku:   "TEST-SKU",
			Name:  "Test Product",
			Stock: 50,
		},
	}

	s := store.New(products)

	// Track successful reservations and errors
	var successCount int32
	var totalReserved int32
	var wg sync.WaitGroup

	// Launch 10 goroutines that each try to reserve 6 units
	// Total requested: 60 units, available: 50 units
	// So we expect some to succeed (until stock is exhausted) and some to fail
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(goroutineID int) {
			defer wg.Done()
			product, err := s.Reserve("TEST-SKU", 6)
			if err == nil {
				atomic.AddInt32(&successCount, 1)
				atomic.AddInt32(&totalReserved, int32(product.Stock))
			}
		}(i)
	}

	wg.Wait()

	// Verify final stock is not negative
	product, err := s.Get("TEST-SKU")
	require.NoError(t, err)
	assert.GreaterOrEqual(t, product.Stock, 0, fmt.Sprintf("stock should not be negative (stock=%d)", product.Stock))

	// Verify that total successful reservations didn't exceed what was available
	// (10 goroutines * 6 units each = 60 units requested, but only 50 available)
	successReservations := atomic.LoadInt32(&successCount)
	assert.LessOrEqual(t, int(successReservations)*6, 50, "total reservations should not exceed available stock")
}
