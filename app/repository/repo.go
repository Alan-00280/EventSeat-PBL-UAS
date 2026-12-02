package repository

import "errors"

// Sentinel error milik lapisan repository, bukan error milik pgx.
// Lapisan service cukup mengenal error-error ini dan tidak perlu tahu
// detail SQLSTATE yang dihasilkan PostgreSQL.
var (
	ErrNotFound  = errors.New("data tidak ditemukan")
	ErrDuplicate = errors.New("data sudah ada")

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

	// ErrSessionFull dipakai alur pendaftaran ketika kuota sesi habis.
	ErrSessionFull = errors.New("kuota sesi sudah penuh")
)
