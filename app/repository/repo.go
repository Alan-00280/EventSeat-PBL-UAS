package repository

import (
	"errors"
	"time"
)

// Sentinel error milik lapisan repository, bukan error milik pgx.
// Lapisan service cukup mengenal error-error ini dan tidak perlu tahu
// detail SQLSTATE yang dihasilkan PostgreSQL.
var (
	ErrNotFound  = errors.New("data tidak ditemukan")
	ErrDuplicate = errors.New("data sudah ada")
	ErrInvalidID = errors.New("format id tidak valid")

	// ErrVersionConflict dipakai Optimistic Locking: baris ada, tetapi
	// kolom version sudah berubah karena pihak lain menyimpan lebih dulu.
	ErrVersionConflict = errors.New("data sudah diubah pihak lain")

	// ErrEventHasTickets menandai event yang masih memiliki riwayat
	// pendaftaran. Penghapusan fisik ditolak (409 Conflict); gunakan
	// soft cancellation lewat PATCH status = 'cancelled'.
	ErrEventHasTickets = errors.New("event masih memiliki pendaftaran")

	// ErrSessionHasTickets menandai sesi yang masih memiliki riwayat
	// pendaftaran sehingga tidak boleh dihapus fisik.
	ErrSessionHasTickets = errors.New("sesi masih memiliki pendaftaran")

	// --- Sentinel domain registrasi (dipakai registration_repo) ---

	// ErrSessionFull dipakai alur pendaftaran ketika kuota sesi habis.
	ErrSessionFull = errors.New("kuota sesi telah habis")

	// ErrEventNotOpen menolak pendaftaran pada event yang statusnya bukan open.
	ErrEventNotOpen = errors.New("event tidak dalam status open")

	// ErrAlreadyRegistered mencegah satu user memiliki dua tiket aktif
	// pada sesi yang sama.
	ErrAlreadyRegistered = errors.New("peserta sudah terdaftar pada sesi ini")

	// ErrTicketCheckedIn menandai tiket yang sudah pernah dipakai check-in.
	ErrTicketCheckedIn = errors.New("tiket sudah pernah digunakan untuk check-in")

	// ErrTicketInvalid menandai tiket yang tidak aktif atau sudah dibatalkan.
	ErrTicketInvalid = errors.New("tiket tidak aktif atau sudah dibatalkan")

	// ErrScheduleOverlap menandai jadwal sesi bertabrakan dengan sesi aktif lain milik peserta (BR-01).
	ErrScheduleOverlap = errors.New("jadwal sesi bertabrakan dengan sesi lain yang sudah didaftari")

	// ErrMaxSessionsExceeded menandai batas maksimal 3 sesi aktif per event bagi peserta (BR-02).
	ErrMaxSessionsExceeded = errors.New("maksimal 3 sesi aktif diperbolehkan dalam satu event")
	ErrNotCheckedIn        = errors.New("hanya peserta yang hadir (checked-in) yang dapat memberikan feedback")
	ErrReplyLimitReached   = errors.New("batas maksimal 50 balasan panitia telah tercapai")
	ErrSelfVoteForbidden   = errors.New("tidak dapat memberikan vote pada feedback sendiri")
	ErrAlreadyVoted        = errors.New("anda sudah memberikan vote pada feedback ini")
)

func nowUTC() time.Time {
	return time.Now().UTC().Truncate(time.Millisecond)
}
