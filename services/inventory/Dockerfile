# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build
WORKDIR /src
# Module files first, so dependency downloads are cached between builds.
COPY go.work go.work.sum ./
COPY pkg/httpx/go.mod pkg/httpx/go.sum pkg/httpx/
COPY services/inventory/go.mod services/inventory/go.sum services/inventory/
COPY services/orders/go.mod services/orders/go.sum services/orders/
COPY test/e2e/go.mod test/e2e/go.sum test/e2e/
RUN go mod download
COPY api ./api
COPY pkg ./pkg
COPY services ./services
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/inventory ./services/inventory

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/inventory /inventory
USER nonroot:nonroot
EXPOSE 8081
ENTRYPOINT ["/inventory"]
