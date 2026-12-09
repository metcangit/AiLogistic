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
	return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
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
