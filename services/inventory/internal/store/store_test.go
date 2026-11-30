package store_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
	"github.com/dirien/acme-commerce/services/inventory/internal/store"
)

func TestReserveRaceCondition(t *testing.T) {
	t.Parallel()

	const numGoroutines = 2

	const quantityPerReserve = 6

	products := []api.Product{
		{Sku: "TEST-ITEM", Stock: 10},
	}

	testStore := store.New(products)

	// Launch multiple goroutines that try to reserve 6 units each.
	// Without proper locking, two goroutines can both see stock >= 6
	// and both perform the decrement, resulting in negative stock.
	var waitGroup sync.WaitGroup

	var resultMu sync.Mutex

	var totalReserved int

	var errors int

	for range numGoroutines {
		waitGroup.Go(func() {
			_, err := testStore.Reserve("TEST-ITEM", quantityPerReserve)

			resultMu.Lock()
			defer resultMu.Unlock()

			if err == nil {
				totalReserved += quantityPerReserve
			} else {
				errors++
			}
		})
	}

	waitGroup.Wait()

	// Only one reservation should succeed (6 units left).
	// The second should fail with ErrInsufficientStock.
	assert.Equal(t, 1, errors, "exactly one reservation should fail due to insufficient stock")
	assert.Equal(t, quantityPerReserve, totalReserved, "only 6 units should have been reserved")

	// Verify the final stock is correct (should be 4, not negative)
	product, err := testStore.Get("TEST-ITEM")
	require.NoError(t, err)
	assert.Equal(t, 4, product.Stock, "stock should be 4, not negative or oversold")
}

func TestReserveSuccess(t *testing.T) {
	t.Parallel()

	products := []api.Product{
		{Sku: "ITEM", Stock: 10},
	}

	testStore := store.New(products)

	product, err := testStore.Reserve("ITEM", 5)
	require.NoError(t, err)
	assert.Equal(t, 5, product.Stock)

	// Verify the stock was updated in the store
	updated, err := testStore.Get("ITEM")
	require.NoError(t, err)
	assert.Equal(t, 5, updated.Stock)
}

func TestReserveInsufficientStock(t *testing.T) {
	t.Parallel()

	products := []api.Product{
		{Sku: "LIMITED", Stock: 3},
	}

	testStore := store.New(products)

	_, err := testStore.Reserve("LIMITED", 5)
	assert.Equal(t, store.ErrInsufficientStock, err)

	// Verify the stock was not changed
	product, err := testStore.Get("LIMITED")
	require.NoError(t, err)
	assert.Equal(t, 3, product.Stock)
}

func TestReserveNotFound(t *testing.T) {
	t.Parallel()

	testStore := store.New([]api.Product{})

	_, err := testStore.Reserve("NONEXISTENT", 1)
	assert.Equal(t, store.ErrNotFound, err)
}
