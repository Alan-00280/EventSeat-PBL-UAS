package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Kode SQLSTATE PostgreSQL yang perlu dikenali aplikasi.
// Daftar lengkapnya ada di dokumentasi resmi PostgreSQL "Error Codes".
const (
	codeUniqueViolation      = "23505"
	codeForeignKeyViolation  = "23503"
	codeSerializationFailure = "40001"
	codeDeadlockDetected     = "40P01"
)

// DBTX adalah kemampuan minimum untuk menjalankan query.
//
// *pgxpool.Pool dan pgx.Tx sama-sama memenuhi interface ini. Karena itu
// repository yang hanya bergantung pada DBTX dapat bekerja di luar maupun
// di dalam transaction tanpa mengubah satu baris pun query-nya.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func pgErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func isUniqueViolation(err error) bool {
	return pgErrorCode(err) == codeUniqueViolation
}

// isForeignKeyViolation mendeteksi pelanggaran foreign key (23503).
// Kasus utamanya adalah penghapusan induk yang masih dirujuk anak dengan
// aturan ON DELETE RESTRICT, misalnya event/sesi yang sudah punya tiket.
func isForeignKeyViolation(err error) bool {
	return pgErrorCode(err) == codeForeignKeyViolation
}

// isRetryable menandai error yang aman dicoba ulang: serialization failure
// dan deadlock, dua kondisi yang memang bersifat sementara pada PostgreSQL.
func isRetryable(err error) bool {
	code := pgErrorCode(err)
	return code == codeSerializationFailure || code == codeDeadlockDetected
}
