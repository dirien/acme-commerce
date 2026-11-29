package main

// internal/api (the orders server) and internal/inventoryclient (the typed
// inventory client) are generated from the specs in api/. Do not edit them by
// hand: change the spec and run `go generate ./...`.
//go:generate go tool oapi-codegen -config internal/api/oapi-codegen.yaml ../../api/orders.yaml
//go:generate go tool oapi-codegen -config internal/inventoryclient/oapi-codegen.yaml ../../api/inventory.yaml
