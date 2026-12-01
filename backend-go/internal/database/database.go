// Package database owns the PostgreSQL pool, the transaction helper and the migration runner.
//
// Repositories depend only on DBTX, so the same code runs on the pool or inside a transaction.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ApplicationName identifies Go connections in pg_stat_activity (TS uses controle-horas-fastify).
const ApplicationName = "controle-horas-go"

// DBTX is satisfied by *pgxpool.Pool, *pgxpool.Conn and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

// TxStarter is satisfied by *pgxpool.Pool and pgx.Tx (where Begin creates a SAVEPOINT).
type TxStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// DB is what a repository stores: it can query and open a transaction. *pgxpool.Pool and pgx.Tx
// both satisfy it, so a repository bound to a tx (Repository.WithDB(tx)) keeps working and its own
// WithTx calls become savepoints.
type DB interface {
	DBTX
	TxStarter
}

var (
	_ DB        = (*pgxpool.Pool)(nil)
	_ DB        = (pgx.Tx)(nil)
	_ DBTX      = (*pgxpool.Pool)(nil)
	_ DBTX      = (pgx.Tx)(nil)
	_ TxStarter = (*pgxpool.Pool)(nil)
	_ TxStarter = (pgx.Tx)(nil)
)

// NewPool mirrors createPool in pool.ts: max connections from DB_POOL_MAX, no minimum,
// 30 s idle timeout and 10 s connection timeout. It does not ping.
func NewPool(ctx context.Context, databaseURL string, maxConns int) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	config.MaxConns = int32(maxConns)
	config.MinConns = 0
	config.MaxConnIdleTime = 30 * time.Second
	config.ConnConfig.ConnectTimeout = 10 * time.Second
	config.ConnConfig.RuntimeParams["application_name"] = ApplicationName
	return pgxpool.NewWithConfig(ctx, config)
}

// WithTx runs fn inside a transaction: commit when fn returns nil, rollback otherwise (also on
// panic). Called with a pgx.Tx it opens a savepoint, which is how per-row savepoints are done.
func WithTx(ctx context.Context, db TxStarter, fn func(tx pgx.Tx) error) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			_ = tx.Rollback(ctx)
			panic(recovered)
		}
		if err != nil {
			if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("rollback: %w", rollbackErr))
			}
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
