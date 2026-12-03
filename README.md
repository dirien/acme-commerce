# Acme Commerce

A small, fictional e-commerce backend: two Go microservices in one repository, built
API-first with OpenAPI and used as the demo repository for background coding agents.

| Service | Port | API | Spec |
|---|---|---|---|
| inventory | 8081 | Product catalog, stock reservations | [`api/inventory.yaml`](api/inventory.yaml) |
| orders | 8080 | Orders; reserves stock in inventory | [`api/orders.yaml`](api/orders.yaml) |

Both services publish their spec at `/openapi.json` (and `/swagger.json`) and reject
requests that don't match it.

## Endpoints

### inventory (port 8081)

| Method | Path | Description |
|---|---|---|
| `GET` | `/healthz` | Service health check |
| `GET` | `/products` | List all products, sorted by SKU |
| `GET` | `/products/{sku}` | Get a single product by SKU |
| `POST` | `/reservations` | Reserve stock for a SKU |

### orders (port 8080)

| Method | Path | Description |
|---|---|---|
| `GET` | `/healthz` | Service health check |
| `GET` | `/orders` | List all orders, oldest first |
| `POST` | `/orders` | Create and confirm a new order |

## Run it

```bash
docker compose up --build
curl localhost:8081/products
curl -X POST localhost:8080/orders -H 'Content-Type: application/json' \
  -d '{"customer_id":"cus_42","items":[{"sku":"ACME-ANVIL","quantity":2}]}'
```

## Develop

```bash
make hooks             # pre-commit runs `make check`
make check             # generate, lint (golangci-lint, strict), test
make test-integration  # docker compose + end-to-end tests
```

Agents and humans follow [AGENTS.md](AGENTS.md).
