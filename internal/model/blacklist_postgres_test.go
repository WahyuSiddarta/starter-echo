package model

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestBlacklistWritesPostgres(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	models, err := New(db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	mock.ExpectExec(regexp.QuoteMeta(revokeRefreshToken)).WithArgs("token-id").
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := models.RevokeRefreshToken(ctx, "token-id", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	// Cleanup repeats while a batch is full.
	lifetime := 31 * 24 * time.Hour
	cleanup := regexp.QuoteMeta(deleteExpiredBlacklistEntries)
	mock.ExpectExec(cleanup).WithArgs(lifetime.Seconds()).WillReturnResult(sqlmock.NewResult(0, expiredBlacklistBatch))
	mock.ExpectExec(cleanup).WithArgs(lifetime.Seconds()).WillReturnResult(sqlmock.NewResult(0, 3))
	if err := models.DeleteExpiredBlacklistEntries(ctx, lifetime); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
