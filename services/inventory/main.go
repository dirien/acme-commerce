// Command inventory serves Acme's product catalog and stock reservations.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"

	"github.com/caarlos0/env/v11"
	"github.com/dirien/acme-commerce/pkg/httpx"
	"github.com/go-chi/chi/v5"

	"github.com/dirien/acme-commerce/services/inventory/internal/api"
	"github.com/dirien/acme-commerce/services/inventory/internal/server"
	"github.com/dirien/acme-commerce/services/inventory/internal/store"
)

type config struct {
	Port int `env:"PORT" envDefault:"8081"`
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
		log.Error("inventory stopped", "err", err)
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

	catalog, err := store.DefaultCatalog()
	if err != nil {
		return fmt.Errorf("load catalog: %w", err)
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

	api.HandlerFromMux(api.NewStrictHandler(server.New(store.New(catalog)), nil), router.With(validator))

	handler := httpx.Logging(log, httpx.ServerHeader("acme-inventory", router))
	srv := httpx.NewServer(net.JoinHostPort("", strconv.Itoa(cfg.Port)), handler)
	log.Info("inventory listening", "addr", srv.Addr)

	err = srv.ListenAndServe()
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
