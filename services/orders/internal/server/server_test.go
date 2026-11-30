package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/dirien/acme-commerce/pkg/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/services/orders/internal/api"
	"github.com/dirien/acme-commerce/services/orders/internal/server"
)

const (
	ordersPath = "/orders"
	customer   = "cus_42"
	anvil      = "ACME-ANVIL"
	magnet     = "ACME-MAGNET"
	tnt        = "ACME-TNT"
)

var (
	errOutOfStock       = errors.New("out of stock")
	errInventoryDown    = errors.New("connection refused")
	errInventoryUnready = errors.New("inventory returned 503")
)

type fakeInventory struct {
	mu       sync.Mutex
	reserved []api.Item
	failSku  string
	pingErr  error
}

func (f *fakeInventory) Ping(context.Context) error {
	return f.pingErr
}

func (f *fakeInventory) Reserve(_ context.Context, item api.Item) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if item.Sku == f.failSku {
		return errOutOfStock
	}

	f.reserved = append(f.reserved, item)

	return nil
}

func fixedClock() time.Time {
	return time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
}

func newRouter(t *testing.T, svc *server.Server) http.Handler {
	t.Helper()

	spec, err := api.GetSpec()
	require.NoError(t, err)

	router := chi.NewRouter()
	validator, err := httpx.OpenAPI(router, spec)
	require.NoError(t, err)
	api.HandlerFromMux(api.NewStrictHandler(svc, nil), router.With(validator))

	return router
}

func do(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var payload bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&payload).Encode(body))
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), method, path, &payload)
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)

	return rec
}

func TestCreateOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		request      any
		failSku      string
		want         int
		wantReserved int
	}{
		{
			name: "confirmed",
			request: api.OrderRequest{CustomerId: customer, Items: []api.Item{
				{Sku: anvil, Quantity: 2},
				{Sku: magnet, Quantity: 1},
			}},
			want:         http.StatusCreated,
			wantReserved: 2,
		},
		{
			name:    "inventory refuses",
			request: api.OrderRequest{CustomerId: customer, Items: []api.Item{{Sku: tnt, Quantity: 1}}},
			failSku: tnt,
			want:    http.StatusConflict,
		},
		{
			name:    "missing customer is rejected by the spec",
			request: map[string][]api.Item{"items": {{Sku: anvil, Quantity: 1}}},
			want:    http.StatusBadRequest,
		},
		{
			name:    "missing items is rejected by the spec",
			request: map[string]string{"customer_id": customer},
			want:    http.StatusBadRequest,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			inventory := &fakeInventory{failSku: testCase.failSku}
			rec := do(t, newRouter(t, server.New(inventory, fixedClock)), http.MethodPost, ordersPath, testCase.request)

			require.Equal(t, testCase.want, rec.Code, rec.Body.String())
			assert.Len(t, inventory.reserved, testCase.wantReserved)
		})
	}
}

func TestReady(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		pingErr   error
		want      int
		wantError string
	}{
		{name: "ready", want: http.StatusOK},
		{
			name: "inventory down", pingErr: errInventoryDown, want: http.StatusServiceUnavailable,
			wantError: errInventoryDown.Error(),
		},
		{
			name: "inventory unhealthy", pingErr: errInventoryUnready, want: http.StatusServiceUnavailable,
			wantError: errInventoryUnready.Error(),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			handler := newRouter(t, server.New(&fakeInventory{pingErr: testCase.pingErr}, fixedClock))
			rec := do(t, handler, http.MethodGet, "/readyz", nil)
			require.Equal(t, testCase.want, rec.Code, rec.Body.String())

			if testCase.want == http.StatusOK {
				var health api.Health
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &health))
				assert.Equal(t, "ready", health.Status)
				assert.Equal(t, server.ServiceName, health.Service)

				return
			}

			var failure api.Error
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &failure))
			assert.Equal(t, testCase.wantError, failure.Error)
		})
	}
}

func TestListOrders(t *testing.T) {
	t.Parallel()

	handler := newRouter(t, server.New(&fakeInventory{}, fixedClock))
	created := do(t, handler, http.MethodPost, ordersPath, api.OrderRequest{
		CustomerId: customer,
		Items:      []api.Item{{Sku: anvil, Quantity: 1}},
	})
	require.Equal(t, http.StatusCreated, created.Code)

	rec := do(t, handler, http.MethodGet, ordersPath, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	var orders []api.Order
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &orders))
	require.Len(t, orders, 1)
	assert.Equal(t, "ord_0001", orders[0].Id)
	assert.Equal(t, api.Confirmed, orders[0].Status)
	assert.Equal(t, fixedClock(), orders[0].CreatedAt)
}

func TestServesOpenAPI(t *testing.T) {
	t.Parallel()

	handler := newRouter(t, server.New(&fakeInventory{}, fixedClock))
	for _, path := range []string{httpx.OpenAPIPath, httpx.SwaggerPath} {
		rec := do(t, handler, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusOK, rec.Code, path)
	}
}
