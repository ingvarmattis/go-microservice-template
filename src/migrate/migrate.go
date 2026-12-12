package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const lockID = 7262_1312

func Up(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) (applied []string, err error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire connection | %w", err)
	}
	defer conn.Release()

	if _, err = conn.Exec(ctx, `select pg_advisory_lock($1)`, lockID); err != nil {
		return nil, fmt.Errorf("lock | %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `select pg_advisory_unlock($1)`, lockID)
	}()

	if _, err = conn.Exec(ctx, `
create table if not exists public.schema_migrations (
    version    text        primary key,
    applied_at timestamptz not null default now()
);`); err != nil {
		return nil, fmt.Errorf("create schema_migrations | %w", err)
	}

	names, err := fs.Glob(fsys, "*.up.sql")
	if err != nil {
		return nil, fmt.Errorf("list migrations | %w", err)
	}
	slices.Sort(names)

	for _, name := range names {
		version := strings.TrimSuffix(name, ".up.sql")

		var done bool
		if err = conn.QueryRow(ctx,
			`select exists (select 1 from public.schema_migrations where version = $1)`, version,
		).Scan(&done); err != nil {
			return applied, fmt.Errorf("check %s | %w", version, err)
		}
		if done {
			continue
		}

		sql, err := fs.ReadFile(fsys, name)
		if err != nil {
			return applied, fmt.Errorf("read %s | %w", name, err)
		}

		if err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}

			_, err := tx.Exec(ctx, `insert into public.schema_migrations (version) values ($1)`, version)

			return err
		}); err != nil {
			return applied, fmt.Errorf("apply %s | %w", version, err)
		}

		applied = append(applied, version)
	}

	return applied, nil
}
