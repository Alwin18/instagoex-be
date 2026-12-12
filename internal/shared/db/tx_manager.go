package db

import (
	"context"
	"fmt"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TxRunner defines the transaction boundary contract used by service layers.
type TxRunner interface {
	RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

// TxManager manages PostgreSQL transaction lifecycles via pgxpool.
type TxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager creates a TxManager backed by pool.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// RunInTx executes fn inside an atomic PostgreSQL transaction.
func (m *TxManager) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback(context.Background())
			panic(r)
		}
	}()

	txCtx := context.WithValue(ctx, constants.ContextKeyTx, tx)
	if err := fn(txCtx); err != nil {
		if rbErr := tx.Rollback(context.Background()); rbErr != nil {
			return fmt.Errorf("tx error (%w), rollback error: %v", err, rbErr)
		}
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// HelperTx returns a transaction-scoped Querier if ctx carries an active pgx.Tx.
func HelperTx(ctx context.Context, q sqlc.Querier) sqlc.Querier {
	if tx, ok := ctx.Value(constants.ContextKeyTx).(pgx.Tx); ok {
		if queries, ok := q.(*sqlc.Queries); ok {
			return queries.WithTx(tx)
		}
	}
	return q
}
