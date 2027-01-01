// One-shot schema owner. Neither long-running process receives this credential.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/ashirzad313/Cloud-Resource/internal/settings"
	"github.com/ashirzad313/Cloud-Resource/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if !migrate() {
		slog.Error("migration failed, check database and role secrets")
		os.Exit(1)
	}
	slog.Info("schema and runtime roles ready")
}

func migrate() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var secrets []string
	for _, key := range []string{"DATABASE_URL", "API_PASSWORD", "WORKER_PASSWORD", "OPERATOR_PASSWORD"} {
		value, err := settings.Value(key)
		if err != nil || value == "" {
			return false
		}
		secrets = append(secrets, value)
	}
	pool, err := pgxpool.New(ctx, secrets[0])
	if err != nil {
		return false
	}
	defer pool.Close()
	if _, err = migrations.Apply(ctx, pool); err != nil {
		return false
	}
	return migrations.RuntimeRoles(ctx, pool, secrets[1], secrets[2], secrets[3]) == nil
}
