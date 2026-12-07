package helper

import (
	"context"
	"log/slog"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/gofiber/fiber/v2"
)

const activityLogTimeout = 2 * time.Second

// RecordActivity mencatat jejak audit ke MongoDB secara best-effort:
// kegagalan MongoDB hanya dicatat di log agar endpoint transaksional PostgreSQL
// tetap merespons sukses sesuai prinsip Polyglot Persistence (Modul 10).
func RecordActivity(
	repo repository.ActivityLogRepository,
	c *fiber.Ctx,
	userID int,
	action string,
	metadata map[string]any,
	startedAt time.Time,
) {
	if repo == nil || c == nil {
		return
	}

	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["execution_time_ms"] = time.Since(startedAt).Milliseconds()

	ctx, cancel := context.WithTimeout(c.UserContext(), activityLogTimeout)
	defer cancel()

	err := repo.Record(ctx, model.ActivityLog{
		UserID:    userID,
		Action:    action,
		IPAddress: c.IP(),
		UserAgent: c.Get("User-Agent"),
		Metadata:  metadata,
	})
	if err != nil {
		slog.Default().Warn("activity_log_record_failed",
			slog.String("action", action),
			slog.Int("user_id", userID),
			slog.String("error", err.Error()),
		)
	}
}
