//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var (
	testPool   *pgxpool.Pool
	seqCounter atomic.Uint64
)

func TestMain(m *testing.M) {
	_ = godotenv.Load(filepath.Join("..", "..", ".env.test"))

	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		// Skip bersih saat environment tidak menyediakan database integration test.
		os.Exit(0)
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "integration TestMain: gagal parse TEST_DATABASE_URL: %v\n", err)
		os.Exit(1)
	}

	// Guard wajib Modul 12: tolak keras jika target bukan database *_test.
	if !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		fmt.Fprintf(os.Stderr, "integration TestMain: nama database %q wajib berakhiran '_test'\n", cfg.ConnConfig.Database)
		os.Exit(1)
	}

	// Wajib > 1 agar uji konkurensi FOR UPDATE benar-benar berjalan paralel.
	if cfg.MaxConns < 15 {
		cfg.MaxConns = 15
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "integration TestMain: gagal membuat pgxpool: %v\n", err)
		os.Exit(1)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		fmt.Fprintf(os.Stderr, "integration TestMain: gagal ping database test: %v\n", err)
		os.Exit(1)
	}

	if err := applyMigrations(ctx, pool); err != nil {
		pool.Close()
		fmt.Fprintf(os.Stderr, "integration TestMain: gagal menjalankan migrasi: %v\n", err)
		os.Exit(1)
	}

	testPool = pool
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	pattern := filepath.Join("..", "..", "migrations", "*.sql")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("glob migrations: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("tidak ada file migrasi di %s", pattern)
	}
	sort.Strings(files)

	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("baca migrasi %s: %w", filepath.Base(file), err)
		}
		if _, err := pool.Exec(ctx, string(raw)); err != nil {
			return fmt.Errorf("eksekusi migrasi %s: %w", filepath.Base(file), err)
		}
	}
	return nil
}

func uniqueSuffix(t *testing.T) string {
	t.Helper()
	n := seqCounter.Add(1)
	return fmt.Sprintf("%d_%d", time.Now().UnixNano(), n)
}

func seedUser(t *testing.T, role string) int {
	t.Helper()
	suffix := uniqueSuffix(t)
	username := fmt.Sprintf("it_user_%s", suffix)
	email := fmt.Sprintf("it_%s@example.com", suffix)

	var id int
	err := testPool.QueryRow(context.Background(),
		`INSERT INTO users (username, email, password, role, is_active)
		 VALUES ($1, $2, $3, $4, TRUE)
		 RETURNING id`,
		username,
		email,
		"$2a$12$r5beRCkvZKslIfHMMco3Qe75elv6.L826UtL7AS4mZrVe6WnK1D5O",
		role,
	).Scan(&id)
	if err != nil {
		t.Fatalf("seedUser(%s): %v", role, err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = testPool.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, id)
		_, _ = testPool.Exec(ctx, `DELETE FROM outbox WHERE aggregate_type = 'registration' AND aggregate_id IN (SELECT id FROM registrations WHERE user_id = $1)`, id)
		_, _ = testPool.Exec(ctx, `DELETE FROM registrations WHERE user_id = $1`, id)
		_, _ = testPool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	})

	return id
}

func seedEvent(t *testing.T, organizerID int, status string) int {
	t.Helper()
	suffix := uniqueSuffix(t)

	var id int
	err := testPool.QueryRow(context.Background(),
		`INSERT INTO events (organizer_id, title, description, venue, category, status)
		 VALUES ($1, $2, $3, $4, 'seminar', $5)
		 RETURNING id`,
		organizerID,
		fmt.Sprintf("Integration Event %s", suffix),
		"Event untuk pengujian integrasi PostgreSQL",
		"Aula Kampus",
		status,
	).Scan(&id)
	if err != nil {
		t.Fatalf("seedEvent: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = testPool.Exec(ctx, `DELETE FROM events WHERE id = $1`, id)
	})

	return id
}

func seedSession(t *testing.T, eventID int, name string, startOffset, duration time.Duration, totalCap, availCap int) int {
	t.Helper()
	base := time.Now().UTC().Truncate(time.Second)
	startTime := base.Add(startOffset)
	endTime := startTime.Add(duration)

	var id int
	err := testPool.QueryRow(context.Background(),
		`INSERT INTO sessions (event_id, name, start_time, end_time, total_capacity, available_capacity)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id`,
		eventID, name, startTime, endTime, totalCap, availCap,
	).Scan(&id)
	if err != nil {
		t.Fatalf("seedSession(%s): %v", name, err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = testPool.Exec(ctx, `DELETE FROM outbox WHERE aggregate_type = 'registration' AND aggregate_id IN (SELECT id FROM registrations WHERE session_id = $1)`, id)
		_, _ = testPool.Exec(ctx, `DELETE FROM registrations WHERE session_id = $1`, id)
		_, _ = testPool.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, id)
	})

	return id
}
