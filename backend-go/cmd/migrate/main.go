// Command migrate applies the embedded migrations to DATABASE_URL (port of `npm run migrate`).
package main

import (
	"context"
	"fmt"
	"os"

	"controle-horas/backend-go/internal/config"
	"controle-horas/backend-go/internal/database"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL, cfg.DatabasePoolMax)
	if err != nil {
		return err
	}
	defer pool.Close()
	return database.Migrate(ctx, pool, os.Stdout)
}
