package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OutboxEntry struct {
	AggregateType string
	AggregateID   int
	EventType     string
	Payload       any
}

type RegistrationRepository interface {
	RegisterSession(ctx context.Context, userID, sessionID int) (model.RegistrationDetail, error)
	FindByUserID(ctx context.Context, userID int) ([]model.RegistrationDetail, error)
	FindDetailByID(ctx context.Context, id int) (model.RegistrationDetail, error)
	FindBySessionAndUser(ctx context.Context, sessionID, userID int) (model.Registration, error)
	MoveSession(ctx context.Context, registrationID, actorUserID, targetSessionID int) (model.RegistrationDetail, error)
	CancelRegistration(ctx context.Context, registrationID, actorUserID int) error
	CheckIn(ctx context.Context, ticketCode string) (model.RegistrationDetail, error)
	ListParticipantsBySession(ctx context.Context, sessionID int) ([]model.ParticipantRow, error)
}

type RegistrationPGRepository struct {
	pool *pgxpool.Pool
}

func NewRegistrationRepository(pool *pgxpool.Pool) RegistrationRepository {
	return &RegistrationPGRepository{pool: pool}
}

func generateTicketCode() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate random ticket code: %w", err)
	}
	return fmt.Sprintf("TCK-%s", strings.ToUpper(hex.EncodeToString(b))), nil
}

func insertOutboxTx(ctx context.Context, tx pgx.Tx, entry OutboxEntry) error {
	raw, err := json.Marshal(entry.Payload)
	if err != nil {
		return fmt.Errorf("marshal payload outbox: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO outbox (aggregate_type, aggregate_id, event_type, payload)
		 VALUES ($1, $2, $3, $4::jsonb)`,
		entry.AggregateType,
		entry.AggregateID,
		entry.EventType,
		string(raw),
	)
	if err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}
	return nil
}

func (r *RegistrationPGRepository) RegisterSession(ctx context.Context, userID, sessionID int) (model.RegistrationDetail, error) {
	var detail model.RegistrationDetail

	err := WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		// 1. Row lock akun peserta untuk mencegah race condition dari user yang sama
		var userEmail, username string
		var isActive bool
		err := tx.QueryRow(ctx,
			`SELECT username, email, is_active FROM users WHERE id = $1 FOR UPDATE`,
			userID,
		).Scan(&username, &userEmail, &isActive)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock user: %w", err)
		}
		if !isActive {
			return ErrNotFound
		}

		// 2. Ambil metadata sesi + event
		var eventStatus string
		var availableCap int
		err = tx.QueryRow(ctx,
			`SELECT s.id, s.event_id, s.name, s.start_time, s.end_time, s.available_capacity,
			        e.title, e.venue, e.status
			 FROM sessions s
			 JOIN events e ON e.id = s.event_id
			 WHERE s.id = $1`,
			sessionID,
		).Scan(
			&detail.SessionID,
			&detail.EventID,
			&detail.SessionName,
			&detail.SessionStartTime,
			&detail.SessionEndTime,
			&availableCap,
			&detail.EventTitle,
			&detail.EventVenue,
			&eventStatus,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("ambil detail sesi: %w", err)
		}

		if eventStatus != model.EventStatusOpen {
			return ErrEventNotOpen
		}

		// 3. Cek apakah sudah terdaftar aktif pada sesi ini
		var alreadyActive bool
		err = tx.QueryRow(ctx,
			`SELECT EXISTS(
				SELECT 1 FROM registrations
				WHERE user_id = $1 AND session_id = $2 AND status IN ('active', 'checked_in')
			)`,
			userID, sessionID,
		).Scan(&alreadyActive)
		if err != nil {
			return fmt.Errorf("cek registrasi aktif: %w", err)
		}
		if alreadyActive {
			return ErrAlreadyRegistered
		}

		// 3b. Validasi BR-01 (anti-bentrok jadwal) & BR-02 (maks 3 sesi aktif per event)
		activeRows, err := tx.Query(ctx,
			`SELECT s.event_id, s.start_time, s.end_time
			 FROM registrations r
			 JOIN sessions s ON s.id = r.session_id
			 WHERE r.user_id = $1 AND r.status IN ('active', 'checked_in')`,
			userID,
		)
		if err != nil {
			return fmt.Errorf("ambil sesi aktif user: %w", err)
		}
		sameEventCount := 0
		for activeRows.Next() {
			var evID int
			var exStart, exEnd time.Time
			if err := activeRows.Scan(&evID, &exStart, &exEnd); err != nil {
				activeRows.Close()
				return fmt.Errorf("scan sesi aktif user: %w", err)
			}
			if evID == detail.EventID {
				sameEventCount++
				if sameEventCount >= 3 {
					activeRows.Close()
					return ErrMaxSessionsExceeded
				}
			}
			if detail.SessionStartTime.Before(exEnd) && detail.SessionEndTime.After(exStart) {
				activeRows.Close()
				return ErrScheduleOverlap
			}
		}
		if err := activeRows.Err(); err != nil {
			activeRows.Close()
			return fmt.Errorf("iterasi sesi aktif user: %w", err)
		}
		activeRows.Close()

		// 4. Atomic conditional decrement kuota sesi (anti check-then-act)
		tag, err := tx.Exec(ctx,
			`UPDATE sessions
			 SET available_capacity = available_capacity - 1,
			 	 version = version + 1,
			     updated_at = NOW()
			 WHERE id = $1 AND available_capacity > 0`,
			sessionID,
		)
		if err != nil {
			return fmt.Errorf("update kuota sesi: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrSessionFull
		}

		// 5. Terbitkan tiket baru
		ticketCode, err := generateTicketCode()
		if err != nil {
			return err
		}

		err = tx.QueryRow(ctx,
			`INSERT INTO registrations (user_id, session_id, ticket_code, status)
			 VALUES ($1, $2, $3, $4)
			 RETURNING id, user_id, session_id, ticket_code, status, checked_in_at, created_at, updated_at`,
			userID, sessionID, ticketCode, model.RegistrationStatusActive,
		).Scan(
			&detail.ID,
			&detail.UserID,
			&detail.SessionID,
			&detail.TicketCode,
			&detail.Status,
			&detail.CheckedInAt,
			&detail.CreatedAt,
			&detail.UpdatedAt,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return ErrAlreadyRegistered
			}
			return fmt.Errorf("insert registration: %w", err)
		}

		// 6. Rekam Transactional Outbox (ticket.send & reminder.h1)
		outboxPayload := map[string]any{
			"registration_id": detail.ID,
			"user_id":         userID,
			"username":        username,
			"email":           userEmail,
			"session_id":      sessionID,
			"session_name":    detail.SessionName,
			"event_title":     detail.EventTitle,
			"event_venue":     detail.EventVenue,
			"start_time":      detail.SessionStartTime,
			"ticket_code":     detail.TicketCode,
		}

		if err := insertOutboxTx(ctx, tx, OutboxEntry{
			AggregateType: model.OutboxAggregateRegistration,
			AggregateID:   detail.ID,
			EventType:     model.OutboxEventTicketSend,
			Payload:       outboxPayload,
		}); err != nil {
			return err
		}

		if err := insertOutboxTx(ctx, tx, OutboxEntry{
			AggregateType: model.OutboxAggregateRegistration,
			AggregateID:   detail.ID,
			EventType:     model.OutboxEventReminderH1,
			Payload:       outboxPayload,
		}); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return model.RegistrationDetail{}, err
	}

	return detail, nil
}

func (r *RegistrationPGRepository) FindByUserID(ctx context.Context, userID int) ([]model.RegistrationDetail, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT reg.id, reg.user_id, reg.session_id, reg.ticket_code, reg.status,
		        reg.checked_in_at, reg.created_at, reg.updated_at,
		        s.name, s.start_time, s.end_time,
		        e.id, e.title, e.venue
		 FROM registrations reg
		 JOIN sessions s ON s.id = reg.session_id
		 JOIN events e ON e.id = s.event_id
		 WHERE reg.user_id = $1
		 ORDER BY reg.created_at DESC, reg.id DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("ambil riwayat registrasi user: %w", err)
	}
	defer rows.Close()

	result := make([]model.RegistrationDetail, 0)
	for rows.Next() {
		var d model.RegistrationDetail
		if err := rows.Scan(
			&d.ID, &d.UserID, &d.SessionID, &d.TicketCode, &d.Status,
			&d.CheckedInAt, &d.CreatedAt, &d.UpdatedAt,
			&d.SessionName, &d.SessionStartTime, &d.SessionEndTime,
			&d.EventID, &d.EventTitle, &d.EventVenue,
		); err != nil {
			return nil, fmt.Errorf("scan riwayat registrasi: %w", err)
		}
		result = append(result, d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi riwayat registrasi: %w", err)
	}

	return result, nil
}

func (r *RegistrationPGRepository) FindDetailByID(ctx context.Context, id int) (model.RegistrationDetail, error) {
	var d model.RegistrationDetail

	err := r.pool.QueryRow(ctx,
		`SELECT reg.id, reg.user_id, reg.session_id, reg.ticket_code, reg.status,
		        reg.checked_in_at, reg.created_at, reg.updated_at,
		        s.name, s.start_time, s.end_time,
		        e.id, e.title, e.venue
		 FROM registrations reg
		 JOIN sessions s ON s.id = reg.session_id
		 JOIN events e ON e.id = s.event_id
		 WHERE reg.id = $1`,
		id,
	).Scan(
		&d.ID, &d.UserID, &d.SessionID, &d.TicketCode, &d.Status,
		&d.CheckedInAt, &d.CreatedAt, &d.UpdatedAt,
		&d.SessionName, &d.SessionStartTime, &d.SessionEndTime,
		&d.EventID, &d.EventTitle, &d.EventVenue,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.RegistrationDetail{}, ErrNotFound
		}
		return model.RegistrationDetail{}, fmt.Errorf("ambil detail registrasi: %w", err)
	}

	return d, nil
}

func (r *RegistrationPGRepository) FindBySessionAndUser(ctx context.Context, sessionID, userID int) (model.Registration, error) {
	var reg model.Registration

	err := r.pool.QueryRow(ctx,
		`SELECT id, user_id, session_id, ticket_code, status, checked_in_at, created_at, updated_at
		 FROM registrations
		 WHERE session_id = $1 AND user_id = $2
		 ORDER BY id DESC
		 LIMIT 1`,
		sessionID, userID,
	).Scan(
		&reg.ID, &reg.UserID, &reg.SessionID, &reg.TicketCode,
		&reg.Status, &reg.CheckedInAt, &reg.CreatedAt, &reg.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Registration{}, ErrNotFound
		}
		return model.Registration{}, fmt.Errorf("ambil registrasi user pada sesi: %w", err)
	}

	return reg, nil
}

func (r *RegistrationPGRepository) MoveSession(ctx context.Context, registrationID, actorUserID, targetSessionID int) (model.RegistrationDetail, error) {
	var updated model.RegistrationDetail

	err := WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		// 0. Kunci baris user terlebih dahulu (urutan lock seragam dengan RegisterSession)
		var userExists int
		if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, actorUserID).Scan(&userExists); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock user untuk pindah sesi: %w", err)
		}

		// 1. Kunci baris pendaftaran aktif milik user
		var currentSessionID int
		var currentStatus string
		var ticketCode string
		err := tx.QueryRow(ctx,
			`SELECT session_id, status, ticket_code
			 FROM registrations
			 WHERE id = $1 AND user_id = $2
			 FOR UPDATE`,
			registrationID, actorUserID,
		).Scan(&currentSessionID, &currentStatus, &ticketCode)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock registration untuk pindah sesi: %w", err)
		}

		if currentStatus != model.RegistrationStatusActive {
			return ErrTicketInvalid
		}

		// 2. Anti-Deadlock: kunci baris sesi lama & sesi baru berurutan berdasarkan ID terkecil
		rows, err := tx.Query(ctx,
			`SELECT s.id, s.event_id, s.name, s.start_time, s.end_time, s.available_capacity,
			        e.title, e.venue, e.status
			 FROM sessions s
			 JOIN events e ON e.id = s.event_id
			 WHERE s.id IN ($1, $2)
			 ORDER BY s.id ASC
			 FOR UPDATE OF s`,
			currentSessionID, targetSessionID,
		)
		if err != nil {
			return fmt.Errorf("lock sesi lama dan baru: %w", err)
		}

		type lockedSession struct {
			id           int
			eventID      int
			name         string
			startTime    time.Time
			endTime      time.Time
			availableCap int
			eventTitle   string
			eventVenue   string
			eventStatus  string
		}

		sessionsMap := make(map[int]lockedSession, 2)
		for rows.Next() {
			var ls lockedSession
			if err := rows.Scan(
				&ls.id, &ls.eventID, &ls.name, &ls.startTime, &ls.endTime,
				&ls.availableCap, &ls.eventTitle, &ls.eventVenue, &ls.eventStatus,
			); err != nil {
				rows.Close()
				return fmt.Errorf("scan locked session: %w", err)
			}
			sessionsMap[ls.id] = ls
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("iterasi locked session: %w", err)
		}
		rows.Close()

		targetSess, exists := sessionsMap[targetSessionID]
		if !exists {
			return ErrNotFound
		}
		if targetSess.eventStatus != model.EventStatusOpen {
			return ErrEventNotOpen
		}
		if targetSess.availableCap <= 0 {
			return ErrSessionFull
		}

		// 3. Cek apakah user sudah punya tiket aktif lain di sesi tujuan
		var dupActive bool
		err = tx.QueryRow(ctx,
			`SELECT EXISTS(
				SELECT 1 FROM registrations
				WHERE user_id = $1 AND session_id = $2 AND status = 'active' AND id <> $3
			)`,
			actorUserID, targetSessionID, registrationID,
		).Scan(&dupActive)
		if err != nil {
			return fmt.Errorf("cek duplikat sesi tujuan: %w", err)
		}
		if dupActive {
			return ErrAlreadyRegistered
		}

		// 3b. Validasi BR-01 (anti-bentrok jadwal) & BR-02 (maks 3 sesi aktif per event)
		activeRows, err := tx.Query(ctx,
			`SELECT s.event_id, s.start_time, s.end_time
			 FROM registrations r
			 JOIN sessions s ON s.id = r.session_id
			 WHERE r.user_id = $1 AND r.status IN ('active', 'checked_in') AND r.id <> $2`,
			actorUserID, registrationID,
		)
		if err != nil {
			return fmt.Errorf("ambil sesi aktif user untuk pindah sesi: %w", err)
		}
		sameEventCount := 0
		for activeRows.Next() {
			var evID int
			var exStart, exEnd time.Time
			if err := activeRows.Scan(&evID, &exStart, &exEnd); err != nil {
				activeRows.Close()
				return fmt.Errorf("scan sesi aktif user untuk pindah sesi: %w", err)
			}
			if evID == targetSess.eventID {
				sameEventCount++
				if sameEventCount >= 3 {
					activeRows.Close()
					return ErrMaxSessionsExceeded
				}
			}
			if targetSess.startTime.Before(exEnd) && targetSess.endTime.After(exStart) {
				activeRows.Close()
				return ErrScheduleOverlap
			}
		}
		if err := activeRows.Err(); err != nil {
			activeRows.Close()
			return fmt.Errorf("iterasi sesi aktif user untuk pindah sesi: %w", err)
		}
		activeRows.Close()

		// 4. Pulihkan kuota sesi lama & kurangi kuota sesi baru
		if _, err := tx.Exec(ctx,
			`UPDATE sessions SET available_capacity = available_capacity + 1, version = version + 1, updated_at = NOW() WHERE id = $1`,
			currentSessionID,
		); err != nil {
			return fmt.Errorf("pulihkan kuota sesi lama: %w", err)
		}

		if _, err := tx.Exec(ctx,
			`UPDATE sessions SET available_capacity = available_capacity - 1, version = version + 1, updated_at = NOW() WHERE id = $1`,
			targetSessionID,
		); err != nil {
			return fmt.Errorf("kurangi kuota sesi baru: %w", err)
		}

		// 5. Perbarui sesi pada tiket
		err = tx.QueryRow(ctx,
			`UPDATE registrations
			 SET session_id = $1, updated_at = NOW()
			 WHERE id = $2
			 RETURNING id, user_id, session_id, ticket_code, status, checked_in_at, created_at, updated_at`,
			targetSessionID, registrationID,
		).Scan(
			&updated.ID, &updated.UserID, &updated.SessionID, &updated.TicketCode,
			&updated.Status, &updated.CheckedInAt, &updated.CreatedAt, &updated.UpdatedAt,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return ErrAlreadyRegistered
			}
			return fmt.Errorf("update session_id registration: %w", err)
		}

		updated.SessionName = targetSess.name
		updated.SessionStartTime = targetSess.startTime
		updated.SessionEndTime = targetSess.endTime
		updated.EventID = targetSess.eventID
		updated.EventTitle = targetSess.eventTitle
		updated.EventVenue = targetSess.eventVenue

		// 6. Catat outbox pembaruan tiket
		var username, email string
		err = tx.QueryRow(ctx, `SELECT username, email FROM users WHERE id = $1`, actorUserID).Scan(&username, &email)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("mengambil username dan email untuk outbox: %w", err)
		}

		if err := insertOutboxTx(ctx, tx, OutboxEntry{
			AggregateType: model.OutboxAggregateRegistration,
			AggregateID:   updated.ID,
			EventType:     model.OutboxEventTicketSend,
			Payload: map[string]any{
				"registration_id": updated.ID,
				"user_id":         actorUserID,
				"username":        username,
				"email":           email,
				"session_id":      targetSessionID,
				"session_name":    updated.SessionName,
				"event_title":     updated.EventTitle,
				"event_venue":     updated.EventVenue,
				"start_time":      updated.SessionStartTime,
				"ticket_code":     updated.TicketCode,
				"moved_from":      currentSessionID,
			},
		}); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return model.RegistrationDetail{}, err
	}

	return updated, nil
}

func (r *RegistrationPGRepository) CancelRegistration(ctx context.Context, registrationID, actorUserID int) error {
	return WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var sessionID int
		var status, ticketCode string

		err := tx.QueryRow(ctx,
			`SELECT session_id, status, ticket_code
			 FROM registrations
			 WHERE id = $1 AND user_id = $2
			 FOR UPDATE`,
			registrationID, actorUserID,
		).Scan(&sessionID, &status, &ticketCode)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock registration untuk pembatalan: %w", err)
		}

		if status != model.RegistrationStatusActive {
			return ErrTicketInvalid
		}

		if _, err := tx.Exec(ctx,
			`UPDATE registrations
			 SET status = $1, updated_at = NOW()
			 WHERE id = $2`,
			model.RegistrationStatusCancelled, registrationID,
		); err != nil {
			return fmt.Errorf("ubah status registration ke cancelled: %w", err)
		}

		if _, err := tx.Exec(ctx,
			`UPDATE sessions
			 SET available_capacity = available_capacity + 1, version = version + 1, updated_at = NOW()
			 WHERE id = $1`,
			sessionID,
		); err != nil {
			return fmt.Errorf("pulihkan kuota sesi: %w", err)
		}

		var username, email, sessionName, eventTitle string
		err = tx.QueryRow(ctx,
			`SELECT u.username, u.email, s.name, e.title
			 FROM users u, sessions s
			 JOIN events e ON e.id = s.event_id
			 WHERE u.id = $1 AND s.id = $2`,
			actorUserID, sessionID,
		).Scan(&username, &email, &sessionName, &eventTitle)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("mengambil username dan email untuk outbox: %w", err)
		}

		if err := insertOutboxTx(ctx, tx, OutboxEntry{
			AggregateType: model.OutboxAggregateRegistration,
			AggregateID:   registrationID,
			EventType:     model.OutboxEventRegistrationCancelled,
			Payload: map[string]any{
				"registration_id": registrationID,
				"user_id":         actorUserID,
				"username":        username,
				"email":           email,
				"session_id":      sessionID,
				"session_name":    sessionName,
				"event_title":     eventTitle,
				"ticket_code":     ticketCode,
			},
		}); err != nil {
			return err
		}

		return nil
	})
}

func (r *RegistrationPGRepository) CheckIn(ctx context.Context, ticketCode string) (model.RegistrationDetail, error) {
	var detail model.RegistrationDetail

	err := r.pool.QueryRow(ctx,
		`WITH updated AS (
			UPDATE registrations
			SET status = 'checked_in',
			    checked_in_at = NOW(),
			    updated_at = NOW()
			WHERE ticket_code = $1
			  AND status = 'active'
			  AND checked_in_at IS NULL
			RETURNING id, user_id, session_id, ticket_code, status, checked_in_at, created_at, updated_at
		)
		SELECT u.id, u.user_id, u.session_id, u.ticket_code, u.status,
		       u.checked_in_at, u.created_at, u.updated_at,
		       s.name, s.start_time, s.end_time,
		       e.id, e.title, e.venue
		FROM updated u
		JOIN sessions s ON s.id = u.session_id
		JOIN events e ON e.id = s.event_id`,
		ticketCode,
	).Scan(
		&detail.ID, &detail.UserID, &detail.SessionID, &detail.TicketCode, &detail.Status,
		&detail.CheckedInAt, &detail.CreatedAt, &detail.UpdatedAt,
		&detail.SessionName, &detail.SessionStartTime, &detail.SessionEndTime,
		&detail.EventID, &detail.EventTitle, &detail.EventVenue,
	)

	if err == nil {
		return detail, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return model.RegistrationDetail{}, fmt.Errorf("eksekusi check-in tiket: %w", err)
	}

	// Diagnosa kenapa update 0 baris: tidak ditemukan vs sudah check-in vs sudah cancelled
	var existingStatus string
	var checkedInAt *time.Time
	errLookup := r.pool.QueryRow(ctx,
		`SELECT status, checked_in_at FROM registrations WHERE ticket_code = $1`,
		ticketCode,
	).Scan(&existingStatus, &checkedInAt)
	if errLookup != nil {
		if errors.Is(errLookup, pgx.ErrNoRows) {
			return model.RegistrationDetail{}, ErrNotFound
		}
		return model.RegistrationDetail{}, fmt.Errorf("cek status tiket check-in: %w", errLookup)
	}

	if existingStatus == model.RegistrationStatusCheckedIn || checkedInAt != nil {
		return model.RegistrationDetail{}, ErrTicketCheckedIn
	}

	return model.RegistrationDetail{}, ErrTicketInvalid
}

func (r *RegistrationPGRepository) ListParticipantsBySession(ctx context.Context, sessionID int) ([]model.ParticipantRow, error) {
	var sessionExists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id = $1)`, sessionID).Scan(&sessionExists); err != nil {
		return nil, fmt.Errorf("cek eksistensi sesi: %w", err)
	}
	if !sessionExists {
		return nil, ErrNotFound
	}

	rows, err := r.pool.Query(ctx,
		`SELECT reg.id, reg.ticket_code, u.id, u.username, u.email,
		        s.name, reg.status, reg.checked_in_at, reg.created_at
		 FROM registrations reg
		 JOIN users u ON u.id = reg.user_id
		 JOIN sessions s ON s.id = reg.session_id
		 WHERE reg.session_id = $1
		 ORDER BY reg.created_at ASC, reg.id ASC`,
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("ambil daftar peserta sesi: %w", err)
	}
	defer rows.Close()

	participants := make([]model.ParticipantRow, 0)
	for rows.Next() {
		var p model.ParticipantRow
		if err := rows.Scan(
			&p.RegistrationID, &p.TicketCode, &p.UserID, &p.Username, &p.Email,
			&p.SessionName, &p.Status, &p.CheckedInAt, &p.RegisteredAt,
		); err != nil {
			return nil, fmt.Errorf("scan data peserta: %w", err)
		}
		participants = append(participants, p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi data peserta: %w", err)
	}

	return participants, nil
}
