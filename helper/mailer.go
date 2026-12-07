package helper

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

var (
	// ErrTemporaryDelivery menandai kegagalan sementara (mis. server sibuk/timeout)
	// sehingga task layak di-retry oleh Asynq.
	ErrTemporaryDelivery = errors.New("pengiriman email gagal sementara")

	// ErrPermanentDelivery menandai kegagalan pengiriman email yang bersifat permanen
	// (misalnya alamat tujuan invalid) sehingga worker tidak perlu melakukan retry.
	ErrPermanentDelivery = errors.New("pengiriman email gagal permanen")
)

// Mailer adalah kontrak pengiriman pesan notifikasi ke saluran eksternal (mis. SMTP).
type Mailer interface {
	Send(ctx context.Context, msg model.NotificationMessage) error
}

// LogMailer menyimulasikan pengiriman email di log terstruktur lengkap dengan
// latensi (MAILER_DELAY_MS), kegagalan sementara berkala (MAILER_FAIL_EVERY),
// dan penolakan permanen untuk alamat invalid.
type LogMailer struct {
	logger    *slog.Logger
	delay     time.Duration
	failEvery int
	counter   atomic.Int64
}

var _ Mailer = (*LogMailer)(nil)

// NewLogMailer wajib mengembalikan pointer *LogMailer karena method Send
// maupun atomic counter melekat pada pointer receiver.
func NewLogMailer(logger *slog.Logger, delay time.Duration, failEvery int) *LogMailer {
	if logger == nil {
		logger = slog.Default()
	}
	return &LogMailer{
		logger:    logger,
		delay:     delay,
		failEvery: failEvery,
	}
}

func (m *LogMailer) Send(ctx context.Context, msg model.NotificationMessage) error {
	if m.delay > 0 {
		timer := time.NewTimer(m.delay)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}

	addr := strings.TrimSpace(msg.Recipient)
	if addr == "" || !strings.Contains(addr, "@") || strings.HasSuffix(strings.ToLower(addr), ".invalid") {
		return fmt.Errorf("%w: alamat tujuan %q tidak valid", ErrPermanentDelivery, msg.Recipient)
	}

	attempt := m.counter.Add(1)
	if m.failEvery > 0 && attempt%int64(m.failEvery) == 0 {
		return fmt.Errorf("%w: simulasi kegagalan sementara mailer pada pengiriman ke-%d", ErrTemporaryDelivery, attempt)
	}

	m.logger.Info("email_sent",
		slog.String("channel", msg.Channel),
		slog.String("recipient", addr),
		slog.String("subject", msg.Subject),
	)

	return nil
}
