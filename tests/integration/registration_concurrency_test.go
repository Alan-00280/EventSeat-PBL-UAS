//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
)

func TestRegisterSession_ConcurrencyNoOverbooking(t *testing.T) {
	ctx := context.Background()
	organizerID := seedUser(t, "staff")
	eventID := seedEvent(t, organizerID, model.EventStatusOpen)
	const seatLimit = 20
	const totalWorkers = 100

	sessionID := seedSession(t, eventID, "Sesi Rebutan", 48*time.Hour, 2*time.Hour, seatLimit, seatLimit)

	userIDs := make([]int, totalWorkers)
	for i := 0; i < totalWorkers; i++ {
		userIDs[i] = seedUser(t, "user")
	}

	repo := repository.NewRegistrationRepository(testPool)

	type outcome struct {
		detail model.RegistrationDetail
		err    error
	}
	outcomes := make([]outcome, totalWorkers)

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(totalWorkers)

	for i := 0; i < totalWorkers; i++ {
		go func(idx, uid int) {
			defer wg.Done()
			<-start
			detail, err := repo.RegisterSession(ctx, uid, sessionID)
			outcomes[idx] = outcome{detail: detail, err: err}
		}(i, userIDs[i])
	}

	close(start)
	wg.Wait()

	successCount := 0
	fullCount := 0
	for i, res := range outcomes {
		if res.err == nil {
			successCount++
			if res.detail.TicketCode == "" {
				t.Errorf("worker %d: ticket_code kosong saat registrasi sukses", i)
			}
			continue
		}
		if errors.Is(res.err, repository.ErrSessionFull) {
			fullCount++
			continue
		}
		t.Errorf("worker %d: error tak terduga: %v", i, res.err)
	}

	if successCount != seatLimit {
		t.Fatalf("sukses = %d, want %d (full=%d)", successCount, seatLimit, fullCount)
	}
	if fullCount != totalWorkers-seatLimit {
		t.Fatalf("ditolak SESSION_FULL = %d, want %d", fullCount, totalWorkers-seatLimit)
	}

	var availCap int
	if err := testPool.QueryRow(ctx, `SELECT available_capacity FROM sessions WHERE id = $1`, sessionID).Scan(&availCap); err != nil {
		t.Fatalf("cek available_capacity: %v", err)
	}
	if availCap != 0 {
		t.Fatalf("available_capacity = %d, want 0 (terjadi overbooking/underbooking)", availCap)
	}

	var activeRegs int
	if err := testPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM registrations WHERE session_id = $1 AND status = 'active'`,
		sessionID,
	).Scan(&activeRegs); err != nil {
		t.Fatalf("hitung registrasi aktif: %v", err)
	}
	if activeRegs != seatLimit {
		t.Fatalf("jumlah registrasi aktif = %d, want %d", activeRegs, seatLimit)
	}

	var outboxCount int
	if err := testPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox o
		 JOIN registrations r ON r.id = o.aggregate_id
		 WHERE o.aggregate_type = 'registration' AND r.session_id = $1`,
		sessionID,
	).Scan(&outboxCount); err != nil {
		t.Fatalf("hitung baris outbox: %v", err)
	}
	// Setiap pendaftaran menulis 2 event outbox: ticket.send & reminder.h1.
	if outboxCount != seatLimit*2 {
		t.Fatalf("jumlah baris outbox = %d, want %d", outboxCount, seatLimit*2)
	}
}

func TestMoveSession_ConcurrentBidirectionalDeadlockFree(t *testing.T) {
	ctx := context.Background()
	organizerID := seedUser(t, "staff")
	eventID := seedEvent(t, organizerID, model.EventStatusOpen)

	sessA := seedSession(t, eventID, "Sesi Pagi", 48*time.Hour, 2*time.Hour, 2, 2)
	sessB := seedSession(t, eventID, "Sesi Siang", 52*time.Hour, 2*time.Hour, 2, 2)

	user1 := seedUser(t, "user")
	user2 := seedUser(t, "user")

	repo := repository.NewRegistrationRepository(testPool)

	reg1, err := repo.RegisterSession(ctx, user1, sessA)
	if err != nil {
		t.Fatalf("register user1 ke sessA: %v", err)
	}
	reg2, err := repo.RegisterSession(ctx, user2, sessB)
	if err != nil {
		t.Fatalf("register user2 ke sessB: %v", err)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)

	var (
		moved1, moved2 model.RegistrationDetail
		err1, err2     error
	)

	go func() {
		defer wg.Done()
		<-start
		moved1, err1 = repo.MoveSession(ctx, reg1.ID, user1, sessB)
	}()

	go func() {
		defer wg.Done()
		<-start
		moved2, err2 = repo.MoveSession(ctx, reg2.ID, user2, sessA)
	}()

	close(start)
	wg.Wait()

	if err1 != nil {
		t.Fatalf("MoveSession user1 (A -> B) gagal: %v", err1)
	}
	if err2 != nil {
		t.Fatalf("MoveSession user2 (B -> A) gagal: %v", err2)
	}
	if moved1.SessionID != sessB {
		t.Errorf("user1 session_id = %d, want %d", moved1.SessionID, sessB)
	}
	if moved2.SessionID != sessA {
		t.Errorf("user2 session_id = %d, want %d", moved2.SessionID, sessA)
	}

	var capA, capB int
	if err := testPool.QueryRow(ctx, `SELECT available_capacity FROM sessions WHERE id = $1`, sessA).Scan(&capA); err != nil {
		t.Fatalf("cek capA: %v", err)
	}
	if err := testPool.QueryRow(ctx, `SELECT available_capacity FROM sessions WHERE id = $1`, sessB).Scan(&capB); err != nil {
		t.Fatalf("cek capB: %v", err)
	}
	if capA != 1 || capB != 1 {
		t.Fatalf("kapasitas setelah swap: capA=%d capB=%d, want 1 dan 1", capA, capB)
	}
}

func TestRegisterSession_CancelAndReRegisterPartialUniqueIndex(t *testing.T) {
	ctx := context.Background()
	organizerID := seedUser(t, "staff")
	eventID := seedEvent(t, organizerID, model.EventStatusOpen)
	sessionID := seedSession(t, eventID, "Sesi Ulang", 48*time.Hour, 2*time.Hour, 5, 5)
	userID := seedUser(t, "user")

	repo := repository.NewRegistrationRepository(testPool)

	firstReg, err := repo.RegisterSession(ctx, userID, sessionID)
	if err != nil {
		t.Fatalf("registrasi pertama gagal: %v", err)
	}

	if _, err := repo.RegisterSession(ctx, userID, sessionID); !errors.Is(err, repository.ErrAlreadyRegistered) {
		t.Fatalf("registrasi ganda saat masih aktif: got %v, want ErrAlreadyRegistered", err)
	}

	if err := repo.CancelRegistration(ctx, firstReg.ID, userID); err != nil {
		t.Fatalf("pembatalan tiket gagal: %v", err)
	}

	var capAfterCancel int
	if err := testPool.QueryRow(ctx, `SELECT available_capacity FROM sessions WHERE id = $1`, sessionID).Scan(&capAfterCancel); err != nil {
		t.Fatalf("cek kuota pasca batal: %v", err)
	}
	if capAfterCancel != 5 {
		t.Fatalf("available_capacity pasca batal = %d, want 5", capAfterCancel)
	}

	secondReg, err := repo.RegisterSession(ctx, userID, sessionID)
	if err != nil {
		t.Fatalf("daftar ulang pasca batal gagal: %v", err)
	}
	if secondReg.ID == firstReg.ID || secondReg.TicketCode == firstReg.TicketCode {
		t.Fatalf("daftar ulang harus menghasilkan registration ID & ticket_code baru")
	}

	var capAfterReReg int
	if err := testPool.QueryRow(ctx, `SELECT available_capacity FROM sessions WHERE id = $1`, sessionID).Scan(&capAfterReReg); err != nil {
		t.Fatalf("cek kuota pasca daftar ulang: %v", err)
	}
	if capAfterReReg != 4 {
		t.Fatalf("available_capacity pasca daftar ulang = %d, want 4", capAfterReReg)
	}
}

func TestTxManager_RollbackIncludesOutboxAndClaimIdempotency(t *testing.T) {
	ctx := context.Background()
	txMgr := repository.NewTxManager(testPool)
	notifRepo := repository.NewNotificationRepository(testPool)

	// 1. Verifikasi rollback atomik ikut membatalkan baris outbox.
	userID := seedUser(t, "user")
	simulatedErr := errors.New("simulasi kegagalan bisnis sebelum commit")
	markerAggregateID := userID + 900000

	err := txMgr.WithTxOnce(ctx, func(tx repository.DBTX) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO outbox (aggregate_type, aggregate_id, event_type, payload)
			 VALUES ('registration', $1, 'ticket.send', '{"test":true}'::jsonb)`,
			markerAggregateID,
		); err != nil {
			return err
		}
		return simulatedErr
	})
	if !errors.Is(err, simulatedErr) {
		t.Fatalf("WithTxOnce error = %v, want %v", err, simulatedErr)
	}

	var rolledBackOutbox int
	if err := testPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_type = 'registration' AND aggregate_id = $1`,
		markerAggregateID,
	).Scan(&rolledBackOutbox); err != nil {
		t.Fatalf("cek baris outbox pasca rollback: %v", err)
	}
	if rolledBackOutbox != 0 {
		t.Fatalf("outbox masih tersisa %d baris setelah rollback, want 0", rolledBackOutbox)
	}

	// 2. Verifikasi rollback Claim saat pengiriman mailer gagal, lalu idempotency Claim saat sukses.
	var outboxID int64
	err = testPool.QueryRow(ctx,
		`INSERT INTO outbox (aggregate_type, aggregate_id, event_type, payload)
		 VALUES ('registration', $1, 'ticket.send', $2::jsonb)
		 RETURNING id`,
		markerAggregateID,
		fmt.Sprintf(`{"user_id":%d}`, userID),
	).Scan(&outboxID)
	if err != nil {
		t.Fatalf("seed outbox row: %v", err)
	}
	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = testPool.Exec(cleanCtx, `DELETE FROM notifications WHERE outbox_id = $1`, outboxID)
		_, _ = testPool.Exec(cleanCtx, `DELETE FROM outbox WHERE id = $1`, outboxID)
	})

	notif := model.Notification{
		OutboxID:  outboxID,
		UserID:    userID,
		Channel:   "email",
		Recipient: "it@example.com",
		Subject:   "E-Tiket Test",
		Body:      "Isi tiket test",
		Status:    "sent",
	}

	// Percobaan 1 gagal kirim -> Claim wajib ter-rollback.
	mailFailErr := errors.New("smtp timeout sementara")
	err = txMgr.WithTxOnce(ctx, func(tx repository.DBTX) error {
		claimed, err := notifRepo.WithTx(tx).Claim(ctx, notif)
		if err != nil {
			return err
		}
		if !claimed {
			return errors.New("claim pertama seharusnya true")
		}
		return mailFailErr
	})
	if !errors.Is(err, mailFailErr) {
		t.Fatalf("simulasi gagal mailer = %v, want %v", err, mailFailErr)
	}

	// Percobaan 2 (retry) berhasil -> Claim wajib true.
	var secondClaim bool
	err = txMgr.WithTxOnce(ctx, func(tx repository.DBTX) error {
		var err error
		secondClaim, err = notifRepo.WithTx(tx).Claim(ctx, notif)
		return err
	})
	if err != nil {
		t.Fatalf("claim retry gagal: %v", err)
	}
	if !secondClaim {
		t.Fatalf("claim setelah rollback = false, want true")
	}

	// Percobaan 3 (duplikat at-least-once) -> Claim wajib (false, nil).
	var dupClaim bool
	err = txMgr.WithTxOnce(ctx, func(tx repository.DBTX) error {
		var err error
		dupClaim, err = notifRepo.WithTx(tx).Claim(ctx, notif)
		return err
	})
	if err != nil {
		t.Fatalf("claim duplikat error: %v", err)
	}
	if dupClaim {
		t.Fatalf("claim duplikat = true, want false (ON CONFLICT DO NOTHING)")
	}

	var notifCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE outbox_id = $1`, outboxID).Scan(&notifCount); err != nil {
		t.Fatalf("hitung notifikasi: %v", err)
	}
	if notifCount != 1 {
		t.Fatalf("jumlah notifikasi = %d, want 1", notifCount)
	}
}
