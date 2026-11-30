package server_test

import (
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
		name    string
		status  int
		wantErr error
	}{
		{name: "reserved", status: http.StatusCreated},
		{name: "conflict", status: http.StatusConflict, wantErr: server.ErrReservationFailed},
		{name: "unknown sku", status: http.StatusNotFound, wantErr: server.ErrReservationFailed},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				w.WriteHeader(testCase.status)
			}))
			t.Cleanup(upstream.Close)

			client, err := inventoryclient.NewClientWithResponses(upstream.URL,
				inventoryclient.WithHTTPClient(upstream.Client()))
			require.NoError(t, err)

			err = server.NewInventoryReserver(client).Reserve(t.Context(), api.Item{Sku: anvil, Quantity: 1})
			if testCase.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, testCase.wantErr)
		})
	}
}

func TestInventoryReserverPing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		status  int
		closed  bool
		wantErr bool
	}{
		{name: "healthy", status: http.StatusOK},
		{name: "unhealthy", status: http.StatusServiceUnavailable, wantErr: true},
		{name: "connection closed", closed: true, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/healthz", r.URL.Path)
				w.WriteHeader(testCase.status)
			}))
			t.Cleanup(upstream.Close)

			client, err := inventoryclient.NewClientWithResponses(upstream.URL,
				inventoryclient.WithHTTPClient(upstream.Client()))
			require.NoError(t, err)

			if testCase.closed {
				upstream.Close()
			}

			err = server.NewInventoryReserver(client).Ping(t.Context())
			if !testCase.wantErr {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, server.ErrInventoryUnavailable)
		})
	}
}
