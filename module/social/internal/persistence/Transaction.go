package persistence

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// Each callback is database-only and is rebuilt on a serialization/deadlock retry.
func Transaction(ctx context.Context, db *gorm.DB, readOnly bool, run func(*gorm.DB) error) error {
	if db == nil {
		return errors.New("social database unavailable")
	}
	var err error
	for range 3 {
		err = db.WithContext(ctx).Transaction(run, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: readOnly})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "40001" && pgErr.Code != "40P01") {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return err
}
