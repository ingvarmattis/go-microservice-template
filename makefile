.PHONY: rename lint test generate deps-up deps-down run

rename:
	scripts/rename.sh $(MODULE) $(NAME)

lint:
	golangci-lint run ./...

test:
	go test -race ./...

generate:
	buf generate

deps-up:
	docker compose -f build/local/docker-compose.yaml up -d --wait

deps-down:
	docker compose -f build/local/docker-compose.yaml down

run: deps-up
	set -a && . build/local/.env && set +a && go run ./cmd
