FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/app ./cmd

FROM gcr.io/distroless/static-debian13:nonroot AS runtime
USER 65532:65532
ENTRYPOINT ["/app"]

# CI builds the binary outside Docker.
FROM runtime AS prebuilt
COPY dist/app /app

FROM runtime
COPY --from=builder /out/app /app
