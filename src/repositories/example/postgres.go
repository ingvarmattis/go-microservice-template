package example

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
)

var ErrNotFound = errors.New("not found")

var tracer = otel.Tracer("github.com/ingvarmattis/example/src/repositories/example")

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (p *Postgres) ServiceName(ctx context.Context) (string, error) {
	ctx, span := tracer.Start(ctx, "ServiceName")
	defer span.End()

	var name string
	err := p.pool.QueryRow(ctx, `
select service_name
from example.services
order by created_at
limit 1;`).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("select service | %w", err)
	}

	return name, nil
}

func (p *Postgres) RegisterService(ctx context.Context, name string) error {
	ctx, span := tracer.Start(ctx, "RegisterService")
	defer span.End()

	if _, err := p.pool.Exec(ctx, `
insert into example.services (service_name)
values ($1)
on conflict (service_name) do nothing;`, name); err != nil {
		return fmt.Errorf("insert service | %w", err)
	}

	return nil
}

func (p *Postgres) Exists(ctx context.Context, name string) (bool, error) {
	ctx, span := tracer.Start(ctx, "Exists")
	defer span.End()

	var exists bool
	if err := p.pool.QueryRow(ctx,
		`select exists (select 1 from example.services where service_name = $1);`, name,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("select service | %w", err)
	}

	return exists, nil
}
