package service

import (
	"errors"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
	"github.com/hibiken/asynq"
)

// QueueInspector mengabstraksikan *asynq.Inspector untuk pemantauan antrean Redis
// sehingga endpoint monitoring mudah diuji tanpa Redis aktif.
type QueueInspector interface {
	GetQueueInfo(queue string) (*asynq.QueueInfo, error)
}

var _ QueueInspector = (*asynq.Inspector)(nil)

type NotificationService struct {
	notifications repository.NotificationRepository
	outbox        repository.OutboxRepository
	inspector     QueueInspector
}

func NewNotificationService(
	notifications repository.NotificationRepository,
	outbox repository.OutboxRepository,
	inspector QueueInspector,
) *NotificationService {
	return &NotificationService{
		notifications: notifications,
		outbox:        outbox,
		inspector:     inspector,
	}
}

// ListMine godoc
//
// @Summary      Riwayat email notifikasi milik user login (urut outbox_id DESC)
// @Tags         notifications
// @Produce      json
// @Param        limit  query     int  false  "Jumlah maksimal baris (1-100)"  default(50)
// @Success      200    {object}  model.WebResponse{data=[]model.Notification}
// @Failure      401    {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Security     BearerAuth
// @Router       /notifications/mine [get]
func (s *NotificationService) ListMine(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	limit := c.QueryInt("limit", 50)

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	items, err := s.notifications.FindByUser(ctx, actor.UserID, limit)
	if err != nil {
		return helper.ErrInternal(err)
	}

	return helper.Success(c, "riwayat notifikasi berhasil diambil", items)
}

// GetQueueStatus godoc
//
// @Summary      Statistik backlog outbox PostgreSQL dan antrean Redis/Asynq (khusus admin)
// @Tags         admin
// @Produce      json
// @Success      200  {object}  model.WebResponse{data=model.AdminQueueStatusResponse}
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403  {object}  model.ErrorResponse  "FORBIDDEN"
// @Security     BearerAuth
// @Router       /admin/queue [get]
func (s *NotificationService) GetQueueStatus(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	outboxStats, err := s.outbox.Stats(ctx)
	if err != nil {
		return helper.ErrInternal(err)
	}

	sentCount, err := s.notifications.Count(ctx)
	if err != nil {
		return helper.ErrInternal(err)
	}

	resp := model.AdminQueueStatusResponse{
		Outbox:            outboxStats,
		NotificationsSent: sentCount,
	}

	if s.inspector == nil {
		resp.QueueError = "redis queue inspector tidak terkonfigurasi"
		return helper.Success(c, "status antrean berhasil diambil", resp)
	}

	info, err := s.inspector.GetQueueInfo(model.QueueNotifications)
	if err != nil {
		if errors.Is(err, asynq.ErrQueueNotFound) {
			resp.Queue = &model.QueueInfo{Queue: model.QueueNotifications}
			return helper.Success(c, "status antrean berhasil diambil", resp)
		}
		resp.QueueError = err.Error()
		return helper.Success(c, "status antrean berhasil diambil", resp)
	}

	if info != nil {
		resp.Queue = &model.QueueInfo{
			Queue:     info.Queue,
			Size:      info.Size,
			Pending:   info.Pending,
			Active:    info.Active,
			Scheduled: info.Scheduled,
			Retry:     info.Retry,
			Archived:  info.Archived,
			Completed: info.Completed,
			Processed: info.Processed,
			Failed:    info.Failed,
			Paused:    info.Paused,
			LatencyMs: info.Latency.Milliseconds(),
		}
	}

	return helper.Success(c, "status antrean berhasil diambil", resp)
}
