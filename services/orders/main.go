// Command orders accepts customer orders and reserves stock for them.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/dirien/acme-commerce/pkg/httpx"
	"github.com/go-chi/chi/v5"

	"github.com/dirien/acme-commerce/services/orders/internal/api"
	"github.com/dirien/acme-commerce/services/orders/internal/inventoryclient"
	"github.com/dirien/acme-commerce/services/orders/internal/server"
)

type config struct {
	Port             int           `env:"PORT"              envDefault:"8080"`
	InventoryURL     string        `env:"INVENTORY_URL"     envDefault:"http://localhost:8081"`
	InventoryTimeout time.Duration `env:"INVENTORY_TIMEOUT" envDefault:"5s"`
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	healthcheck := flag.Bool("healthcheck", false, "probe the local health endpoint and exit")

	flag.Parse()

	if *healthcheck {
		os.Exit(probe(log))
	}

	err := run(log)
	if err != nil {
		log.Error("orders stopped", "err", err)
		os.Exit(1)
	}
}

// probe is the Docker health check: the image has no curl.
func probe(log *slog.Logger) int {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		log.Error("parse config", "err", err)

		return 1
	}

	err = httpx.Probe(context.Background(), "http://"+net.JoinHostPort("localhost", strconv.Itoa(cfg.Port)))
	if err != nil {
		log.Error("health check failed", "err", err)

		return 1
	}

	return 0
}

func run(log *slog.Logger) error {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return fmt.Errorf("parse config: %w", err)
	}

	inventory, err := inventoryclient.NewClientWithResponses(cfg.InventoryURL,
		inventoryclient.WithHTTPClient(&http.Client{Timeout: cfg.InventoryTimeout}))
	if err != nil {
		return fmt.Errorf("create inventory client: %w", err)
	}

	spec, err := api.GetSpec()
	if err != nil {
		return fmt.Errorf("load OpenAPI spec: %w", err)
	}

	router := chi.NewRouter()

	validator, err := httpx.OpenAPI(router, spec)
	if err != nil {
		return fmt.Errorf("mount OpenAPI: %w", err)
	}

	reserver := server.NewInventoryReserver(inventory)
	svc := server.New(reserver, time.Now).WithHealthchecker(reserver)
	api.HandlerFromMux(api.NewStrictHandler(svc, nil), router.With(validator))

	handler := httpx.Logging(log, httpx.ServerHeader("acme-orders", router))
	srv := httpx.NewServer(net.JoinHostPort("", strconv.Itoa(cfg.Port)), handler)
	log.Info("orders listening", "addr", srv.Addr, "inventory", cfg.InventoryURL)

	err = srv.ListenAndServe()
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
