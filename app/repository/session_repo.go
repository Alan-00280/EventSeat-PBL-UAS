package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/jackc/pgx/v5"
)

// SessionRepository adalah kontrak penyimpanan data sesi pada PostgreSQL.
type SessionRepository interface {
	// WithTx mengembalikan salinan repository yang menjalankan seluruh
	// query-nya di dalam transaction tx.
	WithTx(tx DBTX) SessionRepository

	FindByID(ctx context.Context, id int) (model.Session, error)
	FindByEventID(ctx context.Context, eventID int) ([]model.Session, error)

	// FindRangesByEventID mengambil rentang waktu seluruh sesi pada satu
	// event. Dipakai service untuk menegakkan BR-01 (jadwal tidak bentrok).
	FindRangesByEventID(ctx context.Context, eventID int) ([]model.SessionRange, error)

	// CountByEventID menghitung seluruh sesi pada satu event. Dipakai
	// service untuk menegakkan BR-02 (maksimal 3 sesi aktif).
	CountByEventID(ctx context.Context, eventID int) (int, error)

	Create(ctx context.Context, s model.Session) (model.Session, error)

	// UpdateWithVersion menerapkan Optimistic Locking. expectedVersion
	// adalah version yang dipegang client; bila baris sudah berubah,
	// dikembalikan ErrVersionConflict, bukan menimpa perubahan orang lain.
	UpdateWithVersion(ctx context.Context, s model.Session, expectedVersion int) (model.Session, error)

	Delete(ctx context.Context, id int) error

	// HasRegistrations memeriksa apakah sesi memiliki riwayat pendaftaran
	// (termasuk yang sudah dibatalkan) sehingga tidak boleh dihapus fisik.
	HasRegistrations(ctx context.Context, sessionID int) (bool, error)
}

const sessionColumns = `id, event_id, name, start_time, end_time, total_capacity,
	available_capacity, version, created_at, updated_at`

type sessionPGRepository struct{ db DBTX }

// NewSessionRepository menerima DBTX. Pada main.go yang dikirim adalah pool,
// sehingga repository bekerja di luar transaction sampai WithTx dipanggil.
func NewSessionRepository(db DBTX) SessionRepository {
	return &sessionPGRepository{db: db}
}

func (r *sessionPGRepository) WithTx(tx DBTX) SessionRepository {
	return &sessionPGRepository{db: tx}
}

func scanSession(row pgx.Row) (model.Session, error) {
	var s model.Session
	err := row.Scan(
		&s.ID,
		&s.EventID,
		&s.Name,
		&s.StartTime,
		&s.EndTime,
		&s.TotalCapacity,
		&s.AvailableCapacity,
		&s.Version,
		&s.CreatedAt,
		&s.UpdatedAt,
	)
	return s, err
}

func (r *sessionPGRepository) FindByID(
	ctx context.Context, id int,
) (model.Session, error) {
	query := fmt.Sprintf("SELECT %s FROM sessions WHERE id = $1", sessionColumns)

	s, err := scanSession(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Session{}, ErrNotFound
		}
		return model.Session{}, fmt.Errorf("mengambil sesi: %w", err)
	}

	return s, nil
}

func (r *sessionPGRepository) FindByEventID(
	ctx context.Context, eventID int,
) ([]model.Session, error) {
	query := fmt.Sprintf(
		"SELECT %s FROM sessions WHERE event_id = $1 ORDER BY start_time ASC, id ASC",
		sessionColumns,
	)

	rows, err := r.db.Query(ctx, query, eventID)
	if err != nil {
		return nil, fmt.Errorf("mengambil daftar sesi: %w", err)
	}
	defer rows.Close()

	result := []model.Session{}
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("membaca row sesi: %w", err)
		}
		result = append(result, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca hasil query sesi: %w", err)
	}

	return result, nil
}

func (r *sessionPGRepository) FindRangesByEventID(
	ctx context.Context, eventID int,
) ([]model.SessionRange, error) {
	rows, err := r.db.Query(ctx,
		"SELECT id, start_time, end_time FROM sessions WHERE event_id = $1 ORDER BY id",
		eventID,
	)
	if err != nil {
		return nil, fmt.Errorf("mengambil rentang sesi: %w", err)
	}
	defer rows.Close()

	result := []model.SessionRange{}
	for rows.Next() {
		var s model.SessionRange
		if err := rows.Scan(&s.ID, &s.StartTime, &s.EndTime); err != nil {
			return nil, fmt.Errorf("membaca rentang sesi: %w", err)
		}
		result = append(result, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca hasil query rentang sesi: %w", err)
	}

	return result, nil
}

func (r *sessionPGRepository) CountByEventID(
	ctx context.Context, eventID int,
) (int, error) {
	var total int

	if err := r.db.QueryRow(ctx,
		"SELECT COUNT(*) FROM sessions WHERE event_id = $1", eventID,
	).Scan(&total); err != nil {
		return 0, fmt.Errorf("menghitung sesi event: %w", err)
	}

	return total, nil
}

func (r *sessionPGRepository) Create(
	ctx context.Context, s model.Session,
) (model.Session, error) {
	// Sesi baru selalu dimulai dengan kapasitas penuh. Nilai nol dianggap
	// "belum diisi" agar pemanggil tidak perlu menghitung ulang.
	if s.AvailableCapacity == 0 {
		s.AvailableCapacity = s.TotalCapacity
	}

	err := r.db.QueryRow(ctx,
		`INSERT INTO sessions
		     (event_id, name, start_time, end_time, total_capacity, available_capacity, version)
		 VALUES ($1, $2, $3, $4, $5, $6, 1)
		 RETURNING id, version, created_at, updated_at`,
		s.EventID, s.Name, s.StartTime, s.EndTime, s.TotalCapacity, s.AvailableCapacity,
	).Scan(&s.ID, &s.Version, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return model.Session{}, fmt.Errorf("menyimpan sesi: %w", err)
	}

	return s, nil
}

func (r *sessionPGRepository) UpdateWithVersion(
	ctx context.Context, s model.Session, expectedVersion int,
) (model.Session, error) {
	query := fmt.Sprintf(
		`UPDATE sessions
		 SET name = $1, start_time = $2, end_time = $3,
		     total_capacity = $4, available_capacity = $5,
		     version = version + 1, updated_at = NOW()
		 WHERE id = $6 AND version = $7
		 RETURNING %s`,
		sessionColumns,
	)

	updated, err := scanSession(r.db.QueryRow(ctx, query,
		s.Name, s.StartTime, s.EndTime, s.TotalCapacity, s.AvailableCapacity,
		s.ID, expectedVersion,
	))
	if err == nil {
		return updated, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.Session{}, fmt.Errorf("memperbarui sesi: %w", err)
	}

	// Tidak ada baris yang berubah. Dua kemungkinan: sesinya tidak ada,
	// atau ada tetapi version-nya sudah bergeser. Bedakan keduanya agar
	// service bisa memilih 404 atau 409.
	if _, findErr := r.FindByID(ctx, s.ID); findErr != nil {
		return model.Session{}, findErr
	}

	return model.Session{}, ErrVersionConflict
}

func (r *sessionPGRepository) Delete(ctx context.Context, id int) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM sessions WHERE id = $1", id)
	if err != nil {
		// sessions -> registrations memakai ON DELETE RESTRICT, sehingga
		// sesi bertiket memicu pelanggaran foreign key 23503.
		if isForeignKeyViolation(err) {
			return ErrSessionHasTickets
		}
		return fmt.Errorf("menghapus sesi: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *sessionPGRepository) HasRegistrations(
	ctx context.Context, sessionID int,
) (bool, error) {
	var exists bool

	err := r.db.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM registrations WHERE session_id = $1)",
		sessionID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("memeriksa pendaftaran sesi: %w", err)
	}

	return exists, nil
}
