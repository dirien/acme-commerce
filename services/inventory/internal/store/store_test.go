package store_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
	"github.com/dirien/acme-commerce/services/inventory/internal/store"
)

func TestReserveConcurrent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		stock    int
		attempts int
		qty      int
		wantOK   int
	}{
		{name: "last unit", stock: 1, attempts: 50, qty: 1, wantOK: 1},
		{name: "partial oversubscription", stock: 10, attempts: 100, qty: 1, wantOK: 10},
		{name: "multi-unit requests", stock: 9, attempts: 20, qty: 2, wantOK: 4},
	}

	for _, scenario := range tests {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()

			const sku = "ACME-ANVIL"

			inventory := store.New([]api.Product{{Sku: sku, Name: "Anvil", PriceCents: 100, Stock: scenario.stock}})

			var (
				group      sync.WaitGroup
				succeeded  atomic.Int64
				rejected   atomic.Int64
				unexpected atomic.Int64
				start      = make(chan struct{})
			)

			for range scenario.attempts {
				group.Go(func() {
					<-start

					_, err := inventory.Reserve(sku, scenario.qty)
					switch {
					case err == nil:
						succeeded.Add(1)
					case errors.Is(err, store.ErrInsufficientStock):
						rejected.Add(1)
					default:
						unexpected.Add(1)
					}
				})
			}

			close(start)
			group.Wait()

			assert.Zero(t, unexpected.Load())
			assert.EqualValues(t, scenario.wantOK, succeeded.Load())
			assert.EqualValues(t, scenario.attempts-scenario.wantOK, rejected.Load())

			product, err := inventory.Get(sku)
			require.NoError(t, err)
			assert.Equal(t, scenario.stock-scenario.wantOK*scenario.qty, product.Stock)
			assert.GreaterOrEqual(t, product.Stock, 0)
		})
	}
}
