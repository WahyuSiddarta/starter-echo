package model

import "github.com/jmoiron/sqlx"

// Models provides database access to the application's models.
type Models struct {
	db *sqlx.DB
}

// New injects the shared PostgreSQL pool for all models.
func New(db *sqlx.DB) *Models {
	return &Models{db: db}
}
