package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/jackc/pgx/v5"
)

// EventRepository adalah kontrak penyimpanan data event pada PostgreSQL.
type EventRepository interface {
	// WithTx mengembalikan salinan repository yang menjalankan seluruh
	// query-nya di dalam transaction tx.
	WithTx(tx DBTX) EventRepository

	// FindAfterCursor mengambil satu halaman katalog event memakai keyset
	// pagination (created_at, id) < cursor. Hasil bisa berisi limit+1 baris;
	// baris tambahan dipakai service untuk menentukan has_more.
	FindAfterCursor(ctx context.Context, q model.CursorQuery) ([]model.Event, error)
	FindByID(ctx context.Context, id int) (model.Event, error)
	Create(ctx context.Context, e model.Event) (model.Event, error)
	Update(ctx context.Context, e model.Event) (model.Event, error)
	Delete(ctx context.Context, id int) error

	// HasRegistrations memeriksa apakah event memiliki riwayat pendaftaran
	// (termasuk yang sudah dibatalkan) pada salah satu sesinya. Service
	// memakai ini untuk menolak DELETE dengan 409 sebelum menyentuh DB.
	HasRegistrations(ctx context.Context, eventID int) (bool, error)
}

// eventColumns selalu memakai COALESCE untuk description karena kolomnya
// nullable di database, sedangkan model memakai string biasa.
const eventColumns = `id, organizer_id, title, COALESCE(description, '') AS description,
	venue, category, status, created_at, updated_at`

type eventPGRepository struct{ db DBTX }

// NewEventRepository menerima DBTX. Pada main.go yang dikirim adalah pool,
// sehingga repository bekerja di luar transaction sampai WithTx dipanggil.
func NewEventRepository(db DBTX) EventRepository {
	return &eventPGRepository{db: db}
}

func (r *eventPGRepository) WithTx(tx DBTX) EventRepository {
	return &eventPGRepository{db: tx}
}

func scanEvent(row pgx.Row) (model.Event, error) {
	var e model.Event
	err := row.Scan(
		&e.ID,
		&e.OrganizerID,
		&e.Title,
		&e.Description,
		&e.Venue,
		&e.Category,
		&e.Status,
		&e.CreatedAt,
		&e.UpdatedAt,
	)
	return e, err
}

// buildEventFilter menyusun klausa WHERE beserta argumennya. Semua nilai
// dari client selalu menjadi parameter ($1, $2, ...), tidak pernah
// disambung langsung ke dalam teks SQL.
func buildEventFilter(q model.CursorQuery) (string, []any) {
	where := " WHERE 1 = 1"
	args := []any{}

	if q.Search != "" {
		args = append(args, "%"+q.Search+"%")
		where += fmt.Sprintf(
			" AND (title ILIKE $%d OR venue ILIKE $%d)",
			len(args), len(args),
		)
	}

	if q.EventFilter != nil {
		if q.EventFilter.Status != "" {
			args = append(args, q.EventFilter.Status)
			where += fmt.Sprintf(" AND status = $%d", len(args))
		}
		if q.EventFilter.Category != "" {
			args = append(args, q.EventFilter.Category)
			where += fmt.Sprintf(" AND category = $%d", len(args))
		}
		if q.EventFilter.OrganizerID > 0 {
			args = append(args, q.EventFilter.OrganizerID)
			where += fmt.Sprintf(" AND organizer_id = $%d", len(args))
		}
	}

	return where, args
}

func (r *eventPGRepository) FindAfterCursor(
	ctx context.Context, q model.CursorQuery,
) ([]model.Event, error) {
	if q.Limit < 1 {
		q.Limit = 10
	}
	if q.Limit > 100 {
		q.Limit = 100
	}

	where, args := buildEventFilter(q)

	// id ikut dibandingkan karena created_at tidak dijamin unik. Tanpa id,
	// dua event yang dibuat pada waktu sama bisa terlewat atau terkirim dua kali.
	if q.After != nil {
		args = append(args, q.After.CreatedAt, q.After.ID)
		where += fmt.Sprintf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}

	args = append(args, q.Limit+1)
	query := fmt.Sprintf(
		"SELECT %s FROM events%s ORDER BY created_at DESC, id DESC LIMIT $%d",
		eventColumns, where, len(args),
	)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("mengambil daftar event: %w", err)
	}
	defer rows.Close()

	result := []model.Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, fmt.Errorf("membaca row event: %w", err)
		}
		result = append(result, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("membaca hasil query event: %w", err)
	}

	return result, nil
}

func (r *eventPGRepository) FindByID(ctx context.Context, id int) (model.Event, error) {
	query := fmt.Sprintf("SELECT %s FROM events WHERE id = $1", eventColumns)

	e, err := scanEvent(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Event{}, ErrNotFound
		}
		return model.Event{}, fmt.Errorf("mengambil event: %w", err)
	}

	return e, nil
}

func (r *eventPGRepository) Create(ctx context.Context, e model.Event) (model.Event, error) {
	if e.Status == "" {
		e.Status = model.EventStatusDraft
	}

	err := r.db.QueryRow(ctx,
		`INSERT INTO events (organizer_id, title, description, venue, category, status)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, created_at, updated_at`,
		e.OrganizerID, e.Title, e.Description, e.Venue, e.Category, e.Status,
	).Scan(&e.ID, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return model.Event{}, fmt.Errorf("menyimpan event: %w", err)
	}

	return e, nil
}

func (r *eventPGRepository) Update(ctx context.Context, e model.Event) (model.Event, error) {
	query := fmt.Sprintf(
		`UPDATE events
		 SET title = $1, description = $2, venue = $3, category = $4,
		     status = $5, updated_at = NOW()
		 WHERE id = $6
		 RETURNING %s`,
		eventColumns,
	)

	updated, err := scanEvent(r.db.QueryRow(ctx, query,
		e.Title, e.Description, e.Venue, e.Category, e.Status, e.ID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Event{}, ErrNotFound
		}
		return model.Event{}, fmt.Errorf("memperbarui event: %w", err)
	}

	return updated, nil
}

func (r *eventPGRepository) Delete(ctx context.Context, id int) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM events WHERE id = $1", id)
	if err != nil {
		// events -> sessions memakai CASCADE, tetapi sessions -> registrations
		// memakai RESTRICT. Event yang sudah punya tiket akan memicu 23503.
		if isForeignKeyViolation(err) {
			return ErrEventHasTickets
		}
		return fmt.Errorf("menghapus event: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *eventPGRepository) HasRegistrations(
	ctx context.Context, eventID int,
) (bool, error) {
	var exists bool

	err := r.db.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM registrations r
			JOIN sessions s ON s.id = r.session_id
			WHERE s.event_id = $1
		)`, eventID,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("memeriksa pendaftaran event: %w", err)
	}

	return exists, nil
}
