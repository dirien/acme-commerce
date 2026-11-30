// Package httpx holds the HTTP plumbing every Acme service shares: request
// logging, OpenAPI spec serving and request validation, and a server with
// sane timeouts.
package httpx

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/go-chi/chi/v5"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

// Paths where every service publishes its OpenAPI document.
const (
	OpenAPIPath = "/openapi.json"
	SwaggerPath = "/swagger.json"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	writeTimeout      = 10 * time.Second
	idleTimeout       = 60 * time.Second
	contentTypeJSON   = "application/json"
	headerContentType = "Content-Type"
	headerServer      = "Server"
)

type statusRecorder struct {
	http.ResponseWriter

	status int
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.status = code
	rec.ResponseWriter.WriteHeader(code)
}

// ServerHeader sets the Server response header to name on every response. It
// sets the header before next runs, so it is present whatever status next
// writes. Wrap the outermost handler so routing and validation errors carry it.
func ServerHeader(name string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(headerServer, name)
		next.ServeHTTP(w, r)
	})
}

// Logging logs method, path, status and duration for every request.
func Logging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
		)
	})
}

// OpenAPI publishes spec on OpenAPIPath and SwaggerPath and returns a
// middleware that validates requests against the spec. Mount the generated
// API handler on router.With(validator).
func OpenAPI(router chi.Router, spec *openapi3.T) (func(http.Handler) http.Handler, error) {
	doc, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("encode OpenAPI spec: %w", err)
	}

	serveSpec := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(headerContentType, contentTypeJSON)

		_, writeErr := w.Write(doc)
		if writeErr != nil {
			slog.Default().Error("write OpenAPI spec", "err", writeErr)
		}
	}

	router.Get(OpenAPIPath, serveSpec)
	router.Get(SwaggerPath, serveSpec)

	// Match requests on paths only, whatever host the service runs on.
	spec.Servers = nil

	return middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		SilenceServersWarning: true,
	}), nil
}

// NewServer returns an http.Server with read, write and idle timeouts set.
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}
