//go:build e2e

// Package e2e runs against the services started by `docker compose up`.
// Run it with `make test-integration`.
package e2e_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type config struct {
	OrdersURL    string `env:"ORDERS_URL"    envDefault:"http://localhost:8080"`
	InventoryURL string `env:"INVENTORY_URL" envDefault:"http://localhost:8081"`
}

type product struct {
	Sku   string `json:"sku"`
	Stock int    `json:"stock"`
}

type item struct {
	Sku      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

type orderRequest struct {
	CustomerID string `json:"customer_id"`
	Items      []item `json:"items"`
}

func load(t *testing.T) config {
	t.Helper()

	cfg, err := env.ParseAs[config]()
	require.NoError(t, err)

	return cfg
}

func getJSON(t *testing.T, url string, out any) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	require.NoError(t, err)

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	t.Cleanup(func() { require.NoError(t, res.Body.Close()) })
	require.Equal(t, http.StatusOK, res.StatusCode, url)
	require.NoError(t, json.NewDecoder(res.Body).Decode(out))
}

func postJSON(t *testing.T, url string, body any) int {
	t.Helper()

	var payload bytes.Buffer
	require.NoError(t, json.NewEncoder(&payload).Encode(body))

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, &payload)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())

	return res.StatusCode
}

// An order reserves stock in the inventory service. Only this test touches
// ACME-MAGNET, so it can run in parallel with the others.
func TestOrderReservesStock(t *testing.T) {
	t.Parallel()

	cfg := load(t)

	var before product
	getJSON(t, cfg.InventoryURL+"/products/ACME-MAGNET", &before)

	status := postJSON(t, cfg.OrdersURL+"/orders", orderRequest{
		CustomerID: "cus_e2e",
		Items:      []item{{Sku: "ACME-MAGNET", Quantity: 2}},
	})
	require.Equal(t, http.StatusCreated, status)

	var after product
	getJSON(t, cfg.InventoryURL+"/products/ACME-MAGNET", &after)
	assert.Equal(t, before.Stock-2, after.Stock)
}

// Ordering something that is out of stock fails and confirms nothing.
func TestOutOfStockOrderIsRejected(t *testing.T) {
	t.Parallel()

	cfg := load(t)

	status := postJSON(t, cfg.OrdersURL+"/orders", orderRequest{
		CustomerID: "cus_e2e",
		Items:      []item{{Sku: "ACME-TNT", Quantity: 1}},
	})
	assert.Equal(t, http.StatusConflict, status)
}

// Both services publish their OpenAPI document.
func TestServicesPublishOpenAPI(t *testing.T) {
	t.Parallel()

	cfg := load(t)

	for _, base := range []string{cfg.OrdersURL, cfg.InventoryURL} {
		for _, path := range []string{"/openapi.json", "/swagger.json"} {
			var doc map[string]any
			getJSON(t, base+path, &doc)
			assert.Contains(t, doc, "openapi", base+path)
		}
	}
}

// Every response names the service that produced it.
func TestServicesSetServerHeader(t *testing.T) {
	t.Parallel()

	cfg := load(t)

	tests := map[string]string{
		cfg.InventoryURL: "acme-inventory",
		cfg.OrdersURL:    "acme-orders",
	}

	for base, want := range tests {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/openapi.json", http.NoBody)
			require.NoError(t, err)

			res, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())

			assert.Equal(t, want, res.Header.Get("Server"))
		})
	}
}
