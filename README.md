# go-microservice-template

Template for Go microservices: gRPC (`:8000`) and the same API as REST through grpc-gateway (`:8001`),
Prometheus metrics on `:8002/metrics`, OpenTelemetry tracing, Postgres with embedded migrations,
an optional Telegram bot, and CI/CD that tests, builds a distroless image and deploys to k3s.

## New service

1. Create a repository from this template (**Use this template** on GitHub) and clone it.
2. Rename everything (Go module, packages, proto package, env prefix, schema, k8s names):

   ```bash
   make rename MODULE=github.com/mattis-infra/billing NAME=billing
   ```

   `NAME` is lowercase letters and digits. The script regenerates the code with `buf`, points CI at the shared
   workflow from this repository and removes itself.
3. Replace the `ServiceName`/`Status` example in [gen/protos](gen/protos) and `src/*/example` with real methods, then `make generate`.
4. Set up the deploy (below).

## Example API

| Method | REST | |
|---|---|---|
| `ServiceName` | `GET /v1/service/name` → `{"Name"}` | first registered service name |
| `Status` | `POST /v1/service/status` `{"ServiceName"}` → `{"Status"}` | `REGISTERED` / `NOT_REGISTERED` |

Errors use gRPC codes (`InvalidArgument`, `NotFound`, `Internal` without details); REST maps them to HTTP statuses.
gRPC health (`grpc.health.v1`) and server reflection are always on.

## Configuration

| Variable | Default | |
|---|---|---|
| `EXAMPLE_POSTGRES_URL` | – | required, pgx URL (pool settings like `pool_max_conns` go here) |
| `EXAMPLE_SERVICE_NAME` | `example` | metrics namespace, health service name |
| `EXAMPLE_GRPC_SERVER_LISTEN_PORT` | `8000` | |
| `EXAMPLE_HTTP_SERVER_LISTEN_PORT` | `8001` | |
| `EXAMPLE_HTTP_METRICS_SERVER_LISTEN_PORT` | `8002` | |
| `EXAMPLE_DEBUG` | `false` | debug logs with request bodies |
| `EXAMPLE_OPENTELEMETRY_COLLECTOR_URL` | empty | OTLP gRPC endpoint; tracing is off when empty |
| `EXAMPLE_OPENTELEMETRY_USE_TLS` | `false` | |
| `EXAMPLE_TELEGRAM_TOKEN` | empty | bot is off when empty |
| `EXAMPLE_TELEGRAM_ALLOWED_CHAT_IDS` | – | comma-separated, required with a token; `Bot.Notify` sends to all of them |
| `EXAMPLE_TELEGRAM_POLL_TIMEOUT` | `10s` | |

## Development

```bash
make run        # Postgres 19 in Docker (port 55432) + the service with build/local/.env
make test       # go test -race
make lint       # golangci-lint v2
make generate   # buf generate: protobuf, gRPC, vtprotobuf, gateway, OpenAPI
```

- Protos live in [gen/protos](gen/protos); generated code in `gen/servergrpc/example`, OpenAPI in `gen/docs`.
- Migrations in [build/app/migrations](build/app/migrations) are embedded and applied on start under an advisory lock
  (`public.schema_migrations`); add `<timestamp>_<name>.up.sql` files there.
- Layers: `src/rpctransport` validates requests, `src/services` holds the logic, `src/repositories` talks to Postgres;
  `gen/servergrpc/server` maps errors to gRPC codes.

## Performance

- gRPC uses a vtprotobuf codec (generated marshal/unmarshal, pooled buffers): ~2.5× faster than the default proto codec.
- Stream workers instead of a goroutine per RPC, 64 KiB max message, keepalive limits.
- No reflection-based validation; the tracing interceptor is added only when a collector is configured.
- The image is a static binary on `distroless/static:nonroot`; CI builds the binary outside Docker.

## CI/CD

[.github/workflows/go-service.yml](.github/workflows/go-service.yml) is a reusable workflow; a service repository calls it:

```yaml
jobs:
  service:
    uses: ingvarmattis/go-microservice-template/.github/workflows/go-service.yml@main
    permissions:
      contents: read
      packages: write
      id-token: write
    with:
      name: billing
      tailscale-client-id: ${{ vars.TS_CLIENT_ID }}
      tailscale-audience: ${{ vars.TS_AUDIENCE }}
    secrets:
      KUBECONFIG: ${{ secrets.KUBECONFIG }}
```

| Event | Lint | Vet, tests, build | Image `ghcr.io/<owner>/<repo>` | Deploy |
|---|---|---|---|---|
| pull request | yes | yes | built, not pushed | no |
| push to `main` | no | yes | `:<sha>`, `:latest` | yes, unless `deploy: false` |

Deploy applies every `*.yaml` in `deploy/k8s` with `IMAGE_PLACEHOLDER` replaced by the image and waits for
`deployment/<name>` in namespace `<name>` (`namespace` input to override). This repository passes `deploy: false`;
`make rename` removes it. Other inputs: `main-package`, `manifests`,
`environment`, `cluster-host`, `rollout-timeout`, `golangci-lint-version`, `kubectl-version`.

To deploy a new service to the k3s cluster:

1. In [k3s-infra](https://github.com/mattis-infra/k3s-infra): the namespace, a Postgres database and role,
   and the repository in `deploy_repositories` (Tailscale federated identity for GitHub OIDC).
2. In the namespace: secrets `<name>-env` (the variables above) and `ghcr-pull`.
3. In the repository: variables `TS_CLIENT_ID`, `TS_AUDIENCE` and secret `KUBECONFIG`.

Changes to `go-service.yml` reach every service on its next run, because callers use `@main`.

## Questions and feedback

Contact ingvar@mattis.dev.
