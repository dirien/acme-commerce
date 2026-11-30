package httpx_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dirien/acme-commerce/pkg/httpx"
)

const (
	pingPath   = "/ping"
	countField = "count"

	inventoryName = "acme-inventory"
	ordersName    = "acme-orders"
)

func testSpec(t *testing.T) *openapi3.T {
	t.Helper()

	spec := &openapi3.T{
		OpenAPI: "3.0.3",
		Info:    &openapi3.Info{Title: "test", Version: "1.0.0"},
		Paths: openapi3.NewPaths(openapi3.WithPath(pingPath, &openapi3.PathItem{
			Post: &openapi3.Operation{
				OperationID: "ping",
				RequestBody: &openapi3.RequestBodyRef{Value: openapi3.NewRequestBody().
					WithRequired(true).
					WithJSONSchema(openapi3.NewObjectSchema().
						WithProperty(countField, openapi3.NewIntegerSchema().WithMin(1)).
						WithRequired([]string{countField}))},
				Responses: openapi3.NewResponses(openapi3.WithStatus(http.StatusNoContent,
					&openapi3.ResponseRef{Value: openapi3.NewResponse().WithDescription("pong")})),
			},
		})),
	}
	require.NoError(t, spec.Validate(t.Context()))

	return spec
}

func newRouter(t *testing.T) http.Handler {
	t.Helper()

	router := chi.NewRouter()
	validator, err := httpx.OpenAPI(router, testSpec(t))
	require.NoError(t, err)

	router.With(validator).Post(pingPath, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	return router
}

func request(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)

	return rec
}

func TestServesSpec(t *testing.T) {
	t.Parallel()

	for _, path := range []string{httpx.OpenAPIPath, httpx.SwaggerPath} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			rec := request(t, newRouter(t), http.MethodGet, path, "")
			require.Equal(t, http.StatusOK, rec.Code)

			var doc openapi3.T
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
			assert.Equal(t, "test", doc.Info.Title)
		})
	}
}

func TestValidatesRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body map[string]int
		want int
	}{
		{name: "valid", body: map[string]int{countField: 1}, want: http.StatusNoContent},
		{name: "below minimum", body: map[string]int{countField: 0}, want: http.StatusBadRequest},
		{name: "missing field", body: map[string]int{}, want: http.StatusBadRequest},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			payload, err := json.Marshal(testCase.body)
			require.NoError(t, err)

			rec := request(t, newRouter(t), http.MethodPost, pingPath, string(payload))
			assert.Equal(t, testCase.want, rec.Code, rec.Body.String())
		})
	}
}

func TestLoggingKeepsStatus(t *testing.T) {
	t.Parallel()

	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	rec := request(t, httpx.Logging(slog.New(slog.DiscardHandler), inner), http.MethodGet, "/", "")
	assert.Equal(t, http.StatusTeapot, rec.Code)
}

func TestServerHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		serverName string
		handler    http.HandlerFunc
		wantStatus int
	}{
		{
			name:       "ok",
			serverName: inventoryName,
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "error status",
			serverName: inventoryName,
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "writes nothing",
			serverName: inventoryName,
			handler:    func(http.ResponseWriter, *http.Request) {},
			wantStatus: http.StatusOK,
		},
		{
			name:       "follows the name argument",
			serverName: ordersName,
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			},
			wantStatus: http.StatusNoContent,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rec := request(t, httpx.ServerHeader(testCase.serverName, testCase.handler), http.MethodGet, "/", "")
			assert.Equal(t, testCase.wantStatus, rec.Code)
			assert.Equal(t, testCase.serverName, rec.Header().Get("Server"))
		})
	}
}

func TestServerHeaderOnRouterErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "validation 400", method: http.MethodPost, path: pingPath, body: `{"count":0}`, want: http.StatusBadRequest},
		{name: "unknown path 404", method: http.MethodGet, path: "/nope", want: http.StatusNotFound},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			handler := httpx.ServerHeader(ordersName, newRouter(t))

			rec := request(t, handler, testCase.method, testCase.path, testCase.body)
			require.Equal(t, testCase.want, rec.Code, rec.Body.String())
			assert.Equal(t, ordersName, rec.Header().Get("Server"))
		})
	}
}

func TestNewServerHasTimeouts(t *testing.T) {
	t.Parallel()

	srv := httpx.NewServer(":0", http.NotFoundHandler())
	assert.NotZero(t, srv.ReadHeaderTimeout)
	assert.NotZero(t, srv.WriteTimeout)
	assert.NotZero(t, srv.IdleTimeout)
}
