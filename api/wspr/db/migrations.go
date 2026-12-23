// Package db holds Wspr's goose migrations (migrations/) and sqlc's
// queries (queries/). The API never runs the migrations: `just migrate
// wspr` does, or `wspr-server migrate` where there's only the program. It
// also embeds them to warn at boot when the database is behind them.
package db

import "embed"

// Migrations are db/migrations, embedded.
//
//go:embed all:migrations
var Migrations embed.FS
