package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transactionKey struct{}

// InTransaction lets cooperating modules use the same transaction through their service ports.
func InTransaction(ctx context.Context, pool *pgxpool.Pool, run func(context.Context) error) error {
	return inTransaction(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, run)
}

func InReadSnapshot(ctx context.Context, pool *pgxpool.Pool, run func(context.Context) error) error {
	return inTransaction(ctx, pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, run)
}

func inTransaction(ctx context.Context, pool *pgxpool.Pool, options pgx.TxOptions, run func(context.Context) error) error {
	return pgx.BeginTxFunc(ctx, pool, options, func(tx pgx.Tx) error {
		return run(context.WithValue(ctx, transactionKey{}, tx))
	})
}

func Transaction(ctx context.Context) (pgx.Tx, error) {
	tx, ok := ctx.Value(transactionKey{}).(pgx.Tx)
	if !ok {
		return nil, errors.New("operation requires a database transaction")
	}
	return tx, nil
}

// InSavepoint runs work inside an existing transaction without committing its caller's work.
func InSavepoint(ctx context.Context, run func(context.Context) error) error {
	tx, err := Transaction(ctx)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, tx, func(savepoint pgx.Tx) error {
		return run(context.WithValue(ctx, transactionKey{}, savepoint))
	})
}
