package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/services/orders/internal/api"
	"github.com/dirien/acme-commerce/services/orders/internal/inventoryclient"
	"github.com/dirien/acme-commerce/services/orders/internal/server"
)

func TestInventoryReserver(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		status         int
		responseBody   any
		wantPriceCents int
		wantErr        error
	}{
		{
			name:   "reserved returns price",
			status: http.StatusCreated,
			responseBody: inventoryclient.Product{
				Sku: anvil, Name: "Anvil", PriceCents: 500, Stock: 9,
			},
			wantPriceCents: 500,
		},
		{name: "conflict", status: http.StatusConflict, wantErr: server.ErrReservationFailed},
		{name: "unknown sku", status: http.StatusNotFound, wantErr: server.ErrReservationFailed},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)

				if testCase.responseBody != nil {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(testCase.status)
					_ = json.NewEncoder(w).Encode(testCase.responseBody)
				} else {
					w.WriteHeader(testCase.status)
				}
			}))
			t.Cleanup(upstream.Close)

			client, err := inventoryclient.NewClientWithResponses(upstream.URL,
				inventoryclient.WithHTTPClient(upstream.Client()))
			require.NoError(t, err)

			priceCents, err := server.NewInventoryReserver(client).Reserve(t.Context(), api.Item{Sku: anvil, Quantity: 1})
			if testCase.wantErr == nil {
				require.NoError(t, err)
				assert.Equal(t, testCase.wantPriceCents, priceCents)

				return
			}

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}
