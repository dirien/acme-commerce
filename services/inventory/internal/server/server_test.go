package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dirien/acme-commerce/pkg/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
	"github.com/dirien/acme-commerce/services/inventory/internal/server"
	"github.com/dirien/acme-commerce/services/inventory/internal/store"
)

const (
	anvil   = "ACME-ANVIL"
	magnet  = "ACME-MAGNET"
	tnt     = "ACME-TNT"
	unknown = "ACME-NOPE"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()

	catalog, err := store.DefaultCatalog()
	require.NoError(t, err)

	return store.New(catalog)
}

func do(t *testing.T, inventory *store.Store, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()

	var payload bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&payload).Encode(body))
	}

	spec, err := api.GetSpec()
	require.NoError(t, err)

	router := chi.NewRouter()
	validator, err := httpx.OpenAPI(router, spec)
	require.NoError(t, err)
	api.HandlerFromMux(api.NewStrictHandler(server.New(inventory), nil), router.With(validator))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), method, path, &payload)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)

	return rec
}

func TestHealth(t *testing.T) {
	t.Parallel()

	rec := do(t, newStore(t), http.MethodGet, "/healthz", nil)
	require.Equal(t, http.StatusOK, rec.Code)

	var health api.Health
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &health))
	assert.Equal(t, server.ServiceName, health.Service)
}

func TestReady(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		wantCode    int
		wantStatus  string
		wantService string
	}{
		{name: "ready", wantCode: http.StatusOK, wantStatus: "ready", wantService: "inventory"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rec := do(t, newStore(t), http.MethodGet, "/readyz", nil)
			require.Equal(t, testCase.wantCode, rec.Code, rec.Body.String())

			var health api.Health
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &health))
			assert.Equal(t, testCase.wantStatus, health.Status)
			assert.Equal(t, testCase.wantService, health.Service)
		})
	}
}

func TestListProducts(t *testing.T) {
	t.Parallel()

	rec := do(t, newStore(t), http.MethodGet, "/products", nil)
	require.Equal(t, http.StatusOK, rec.Code)

	var products []api.Product
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &products))

	catalog, err := store.DefaultCatalog()
	require.NoError(t, err)
	assert.Len(t, products, len(catalog))
	assert.Equal(t, anvil, products[0].Sku, "products are sorted by SKU")
}

func TestGetProduct(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sku  string
		want int
	}{
		{name: "known", sku: magnet, want: http.StatusOK},
		{name: "unknown", sku: unknown, want: http.StatusNotFound},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rec := do(t, newStore(t), http.MethodGet, "/products/"+testCase.sku, nil)
			assert.Equal(t, testCase.want, rec.Code)
		})
	}
}

func TestCreateReservation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		request   api.ReservationRequest
		want      int
		wantStock int
	}{
		{
			name:      "reserves stock",
			request:   api.ReservationRequest{Sku: anvil, Quantity: 5},
			want:      http.StatusCreated,
			wantStock: 20,
		},
		{
			name:      "out of stock",
			request:   api.ReservationRequest{Sku: tnt, Quantity: 1},
			want:      http.StatusConflict,
			wantStock: 0,
		},
		{
			name:      "unknown sku",
			request:   api.ReservationRequest{Sku: unknown, Quantity: 1},
			want:      http.StatusNotFound,
			wantStock: -1,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			inventory := newStore(t)
			rec := do(t, inventory, http.MethodPost, "/reservations", testCase.request)
			require.Equal(t, testCase.want, rec.Code, rec.Body.String())

			if testCase.wantStock < 0 {
				return
			}

			product, err := inventory.Get(testCase.request.Sku)
			require.NoError(t, err)
			assert.Equal(t, testCase.wantStock, product.Stock)
		})
	}
}

func TestServesOpenAPI(t *testing.T) {
	t.Parallel()

	for _, path := range []string{httpx.OpenAPIPath, httpx.SwaggerPath} {
		rec := do(t, newStore(t), http.MethodGet, path, nil)
		require.Equal(t, http.StatusOK, rec.Code, path)

		var doc map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
		assert.Contains(t, doc, "paths")
	}
}

func TestRejectsRequestsOutsideTheSpec(t *testing.T) {
	t.Parallel()

	rec := do(t, newStore(t), http.MethodPost, "/reservations", map[string]int{"quantity": 1})
	assert.Equal(t, http.StatusBadRequest, rec.Code, "sku is required by the spec")
}
