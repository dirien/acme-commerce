package httpx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// HealthPath is where every service reports liveness.
const HealthPath = "/healthz"

const probeTimeout = 2 * time.Second

// ErrUnhealthy means the health endpoint did not answer 200 OK.
var ErrUnhealthy = errors.New("service unhealthy")

// Probe calls baseURL+HealthPath and fails unless it answers 200 OK. The
// distroless images have no curl, so each binary runs this for its Docker
// health check (`<binary> -healthcheck`).
func Probe(ctx context.Context, baseURL string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+HealthPath, http.NoBody)
	if err != nil {
		return fmt.Errorf("build health request: %w", err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("call health endpoint: %w", err)
	}

	defer func() {
		err = errors.Join(err, res.Body.Close())
	}()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", ErrUnhealthy, res.StatusCode)
	}

	return nil
}
