// Command seed populates the disposable load-test database (port of backend/src/load/seed.ts).
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/config"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/ids"
)

const (
	loadDatabaseName = "controle_horas_load"
	defaultUserCount = 100
	loadPassword     = "LoadTestPassword123"
	workDays         = "MONDAY,TUESDAY,WEDNESDAY,THURSDAY,FRIDAY"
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
	if err := assertDisposableDatabase(cfg.DatabaseURL); err != nil {
		return err
	}
	count, err := userCount()
	if err != nil {
		return err
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(loadPassword), 10)
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL, 1)
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		TRUNCATE auth_refresh_tokens, password_reset_tokens, work_logs, user_work_schedule_versions, users CASCADE
	`); err != nil {
		return err
	}

	for index := 1; index <= count; index++ {
		userID := ids.New()
		email := fmt.Sprintf("load-user-%03d@load.invalid", index)
		name := fmt.Sprintf("Load User %d", index)
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (
				id, name, email, password_hash, role, manager_id, created_by_id, work_start_date,
				daily_workload_minutes, standard_entry_time, standard_exit_time,
				lunch_enabled, lunch_duration_minutes, work_days, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, 'USER', NULL, NULL, '2026-01-01',
				480, '08:00', '17:00', false, 0, $5, NOW(), NOW()
			)
		`, userID, name, email, string(passwordHash), workDays); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_work_schedule_versions(user_id, effective_from, work_days)
			VALUES ($1, DATE '0001-01-01', $2)
		`, userID, workDays); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO work_logs(id, user_id, entry_at, exit_at, close_reason, created_at, updated_at)
			VALUES ($1, $2, '2026-08-05T11:00:00.000Z', '2026-08-05T20:00:00.000Z', 'EXIT', NOW(), NOW())
		`, ids.New(), userID); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Seeded %d disposable load-test users.\n", count)
	return nil
}

func assertDisposableDatabase(databaseURL string) error {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return fmt.Errorf("DATABASE_URL is invalid: %w", err)
	}
	if parsed.Path != "/"+loadDatabaseName || os.Getenv("LOAD_TEST_CONFIRM") != "seed" {
		return fmt.Errorf("Load fixtures only run against %s with LOAD_TEST_CONFIRM=seed", loadDatabaseName)
	}
	return nil
}

func userCount() (int, error) {
	raw := strings.TrimSpace(os.Getenv("LOAD_TEST_USER_COUNT"))
	if raw == "" {
		return defaultUserCount, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 10 || value > 100 {
		return 0, fmt.Errorf("LOAD_TEST_USER_COUNT must be an integer between 10 and 100")
	}
	return value, nil
}
