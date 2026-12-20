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

Errors use gRPC codes (`InvalidArgument`, `NotFound`, `Unauthenticated`, `Internal` without details); REST maps them to HTTP statuses.
gRPC health (`grpc.health.v1`) and server reflection are always on.

## Authentication

With `EXAMPLE_JWKS_URL` set, every method except health checks and the ones listed in `unaryInterceptors`
(`cmd/main.go`; here `ServiceName`) needs `Authorization: Bearer <JWT>` with an access token of the
[user](https://github.com/mattis-infra/user) service. The token is checked locally against the service's Ed25519 key
from its JWKS (fetched on the first request, refetched on an unknown `kid` at most once a minute); handlers get the caller
with `interceptors.IdentityFromContext(ctx)` → `UserID`, `SessionID`. In the cluster the URL is
`http://user.user.svc:8001/.well-known/jwks.json`.

## Health

The liveness probe checks the process (`grpc.health.v1`, empty service). The readiness probe checks the service name,
which turns `NOT_SERVING` while Postgres doesn't answer a ping (every 5 s), so the pod leaves the Service instead of restarting.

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
| `EXAMPLE_JWKS_URL` | empty | user service JWKS; authentication is off when empty |
| `EXAMPLE_JWT_ISSUER` | `user` | expected `iss` claim |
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

- Protos live in `gen/protos/mattis/services/example/v1` (buf requires the directory to match the package);
  generated code in `gen/servergrpc/example`, OpenAPI in `gen/docs`.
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
    uses: ingvarmattis/go-microservice-template/.github/workflows/go-service.yml@v1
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

| Event | golangci-lint, buf | Vet, tests, build | Image `ghcr.io/<owner>/<repo>` | Deploy |
|---|---|---|---|---|
| pull request | yes | yes | built, not pushed | no |
| push to `main` | no | yes | pushed as `:<sha>`, `:latest` | yes |

`deploy: false` turns off both the push and the deploy; this repository passes it and `make rename` removes it.
On pull requests buf runs lint, format and breaking-change checks (`WIRE_JSON`: what gRPC and REST clients see;
label a PR `buf skip breaking` to allow a break) and fails if the committed generated code differs from `buf generate`.

Deploy applies every `*.yaml` in `deploy/k8s` with `IMAGE_PLACEHOLDER` replaced by the image and waits for
`deployment/<name>` in namespace `<name>` (`namespace` input to override). `cgo: true` builds a static binary with cgo (still
`distroless/static`). Other inputs: `main-package`, `manifests`,
`environment`, `cluster-host`, `rollout-timeout`, `golangci-lint-version`, `buf-version`, `kubectl-version`.

To deploy a new service to the k3s cluster:

1. In [k3s-infra](https://github.com/mattis-infra/k3s-infra): the namespace, a Postgres database and role,
   and the repository in `deploy_repositories` (Tailscale federated identity for GitHub OIDC).
2. In the namespace: secrets `<name>-env` (the variables above) and `ghcr-pull`.
3. In the repository: variables `TS_CLIENT_ID`, `TS_AUDIENCE` and secret `KUBECONFIG`.

Services call the `v1` tag, so a change to `go-service.yml` reaches them only when the tag moves:
merge, check this repository's CI, then `git tag -f v1 && git push -f origin v1`. A breaking change to the inputs gets `v2`.

Dependabot ([.github/dependabot.yml](.github/dependabot.yml)) opens weekly grouped PRs for Go modules, actions and
Docker images. It doesn't see the tool versions in `go-service.yml` inputs and `buf.gen.yaml` plugins; bump those by hand.

## Questions and feedback

Contact ingvar@mattis.dev.
