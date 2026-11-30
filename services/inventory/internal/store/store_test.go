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
		name      string
		stock     int
		qty       int
		attempts  int
		wantOK    int
		wantStock int
	}{
		{name: "last unit goes to exactly one caller", stock: 1, qty: 1, attempts: 50, wantOK: 1, wantStock: 0},
		{name: "never oversells", stock: 10, qty: 1, attempts: 50, wantOK: 10, wantStock: 0},
		{name: "partial stock left over", stock: 5, qty: 2, attempts: 20, wantOK: 2, wantStock: 1},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			inventory := store.New([]api.Product{
				{Sku: "ACME-TNT", Name: "Dynamite kit", PriceCents: 1999, Stock: testCase.stock},
			})

			var (
				group   sync.WaitGroup
				ok      atomic.Int64
				noStock atomic.Int64
				other   atomic.Int64
				start   = make(chan struct{})
			)

			for range testCase.attempts {
				group.Go(func() {
					<-start

					_, err := inventory.Reserve("ACME-TNT", testCase.qty)

					switch {
					case err == nil:
						ok.Add(1)
					case errors.Is(err, store.ErrInsufficientStock):
						noStock.Add(1)
					default:
						other.Add(1)
					}
				})
			}

			close(start)
			group.Wait()

			require.Zero(t, other.Load(), "unexpected error from Reserve")
			assert.EqualValues(t, testCase.wantOK, ok.Load())
			assert.EqualValues(t, testCase.attempts-testCase.wantOK, noStock.Load())

			product, err := inventory.Get("ACME-TNT")
			require.NoError(t, err)
			assert.Equal(t, testCase.wantStock, product.Stock)
		})
	}
}
