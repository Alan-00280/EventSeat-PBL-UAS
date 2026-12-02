package repository

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Setinel Errs
var (
	ErrNotFound         = errors.New("data not found")
	ErrDuplicate        = errors.New("data already exists")
	ErrNotEnrolled      = errors.New("tidak terdaftar di kelas ini")
	ErrCourseFull       = errors.New("kuota kelas sudah penuh")
	ErrVersionConflict  = errors.New("data sudah diubah pihak lain")
	ErrQuotaBelowFilled = errors.New("kuota lebih kecil dari jumlah peserta")
	ErrSessionFull       = errors.New("kuota sesi telah habis")
	ErrEventNotOpen      = errors.New("event tidak dalam status open")
	ErrAlreadyRegistered = errors.New("peserta sudah terdaftar pada sesi ini")
	ErrTicketCheckedIn   = errors.New("tiket sudah pernah digunakan untuk check-in")
	ErrTicketInvalid     = errors.New("tiket tidak aktif atau sudah dibatalkan")
)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
