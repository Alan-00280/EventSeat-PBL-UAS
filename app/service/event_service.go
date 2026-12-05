package service

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
)

// EventService menangani logika bisnis katalog dan pengelolaan event.
type EventService struct {
	eventRepo   repository.EventRepository
	sessionRepo repository.SessionRepository
	validator   *helper.AppValidator
}

// NewEventService membuat instance EventService dengan repository event, sesi, dan validator.
func NewEventService(
	eventRepo repository.EventRepository,
	sessionRepo repository.SessionRepository,
	validator *helper.AppValidator,
) *EventService {
	return &EventService{
		eventRepo:   eventRepo,
		sessionRepo: sessionRepo,
		validator:   validator,
	}
}

func mapEventRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("event tidak ditemukan")
	case errors.Is(err, repository.ErrEventHasTickets):
		return helper.NewAppError(
			http.StatusConflict,
			"EVENT_HAS_REGISTRATIONS",
			"event memiliki tiket aktif, batalkan event alih-alih menghapus fisik",
			nil,
		)
	default:
		return helper.ErrInternal(err)
	}
}

func (s *EventService) validateStruct(req any, msg string) error {
	if s.validator == nil {
		return helper.ErrInternal(errors.New("validator belum diinisialisasi"))
	}
	if errs := helper.ValidateStruct(req, *s.validator); len(errs) > 0 {
		return helper.ErrValidation(msg, helper.ToValidationFields(errs))
	}
	return nil
}

// ListEvents menangani GET /api/v1/events dengan keyset cursor pagination dan filter opsional.
func (s *EventService) ListEvents(c *fiber.Ctx) error {
	q, err := helper.ParseCursorQuery(c)
	if err != nil {
		return err
	}

	if q.EventFilter != nil {
		if q.EventFilter.Status != "" && !IsValidEventStatus(q.EventFilter.Status) {
			return helper.ErrBadRequest("INVALID_FILTER", "filter status event tidak valid")
		}
		if q.EventFilter.Category != "" && !IsValidEventCategory(q.EventFilter.Category) {
			return helper.ErrBadRequest("INVALID_FILTER", "filter kategori event tidak valid")
		}
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	rows, err := s.eventRepo.FindAfterCursor(ctx, q)
	if err != nil {
		return mapEventRepoError(err)
	}

	hasMore := len(rows) > q.Limit
	if hasMore {
		rows = rows[:q.Limit]
	}

	var nextCursor string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		nextCursor = helper.EncodeCursor(last.CreatedAt, last.ID)
	}

	meta := model.CursorMeta{
		Limit:      q.Limit,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}

	return helper.SuccessCursor(c, "daftar event berhasil diambil", rows, &meta)
}

// GetEventByID menangani GET /api/v1/events/:id dan mengembalikan detail event beserta daftar sesinya.
func (s *EventService) GetEventByID(c *fiber.Ctx) error {
	eventID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	ev, err := s.eventRepo.FindByID(ctx, eventID)
	if err != nil {
		return mapEventRepoError(err)
	}

	sessions, err := s.sessionRepo.FindByEventID(ctx, eventID)
	if err != nil {
		return mapEventRepoError(err)
	}

	detail := model.EventDetail{
		Event:    ev,
		Sessions: sessions,
	}

	return helper.Success(c, "detail event berhasil diambil", detail)
}

// CreateEvent menangani POST /api/v1/events dengan organizer_id diambil dari JWT actor.
func (s *EventService) CreateEvent(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	var req model.CreateEventRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Venue = strings.TrimSpace(req.Venue)
	req.Category = strings.TrimSpace(req.Category)
	req.Status = strings.TrimSpace(req.Status)

	if err := s.validateStruct(req, "validasi pembuatan event gagal"); err != nil {
		return err
	}

	status := req.Status
	if status == "" {
		status = model.EventStatusDraft
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	created, err := s.eventRepo.Create(ctx, model.Event{
		OrganizerID: actor.UserID,
		Title:       req.Title,
		Description: req.Description,
		Venue:       req.Venue,
		Category:    req.Category,
		Status:      status,
	})
	if err != nil {
		return mapEventRepoError(err)
	}

	location := fmt.Sprintf("/api/v1/events/%d", created.ID)
	return helper.Created(c, "event berhasil dibuat", created, location)
}

// ReplaceEvent menangani PUT /api/v1/events/:id untuk mengganti seluruh metadata event.
func (s *EventService) ReplaceEvent(c *fiber.Ctx) error {
	eventID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	var req model.ReplaceEventRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Venue = strings.TrimSpace(req.Venue)
	req.Category = strings.TrimSpace(req.Category)
	req.Status = strings.TrimSpace(req.Status)

	if err := s.validateStruct(req, "validasi pembaruan event gagal"); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	current, err := s.eventRepo.FindByID(ctx, eventID)
	if err != nil {
		return mapEventRepoError(err)
	}

	if !CanTransitionEventStatus(current.Status, req.Status) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"INVALID_STATUS_TRANSITION",
			"transisi status event tidak diperbolehkan",
			nil,
		)
	}

	updated, err := s.eventRepo.Update(ctx, model.Event{
		ID:          current.ID,
		OrganizerID: current.OrganizerID,
		Title:       req.Title,
		Description: req.Description,
		Venue:       req.Venue,
		Category:    req.Category,
		Status:      req.Status,
	})
	if err != nil {
		return mapEventRepoError(err)
	}

	return helper.Success(c, "event berhasil diperbarui", updated)
}

// PatchEvent menangani PATCH /api/v1/events/:id dengan partial update pointer DTO.
func (s *EventService) PatchEvent(c *fiber.Ctx) error {
	eventID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	var req model.PatchEventRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	if IsEmptyEventPatch(req) {
		return helper.ErrBadRequest("EMPTY_PATCH", "minimal satu field harus dikirim untuk pembaruan")
	}

	if err := s.validateStruct(req, "validasi pembaruan event gagal"); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	current, err := s.eventRepo.FindByID(ctx, eventID)
	if err != nil {
		return mapEventRepoError(err)
	}

	if req.Status != nil && !CanTransitionEventStatus(current.Status, *req.Status) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"INVALID_STATUS_TRANSITION",
			"transisi status event tidak diperbolehkan",
			nil,
		)
	}

	updatedPayload := ApplyEventPatch(current, req)
	updated, err := s.eventRepo.Update(ctx, updatedPayload)
	if err != nil {
		return mapEventRepoError(err)
	}

	return helper.Success(c, "event berhasil diperbarui", updated)
}

// DeleteEvent menangani DELETE /api/v1/events/:id dan menolak 409 jika event memiliki riwayat pendaftaran.
func (s *EventService) DeleteEvent(c *fiber.Ctx) error {
	eventID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	if _, err := s.eventRepo.FindByID(ctx, eventID); err != nil {
		return mapEventRepoError(err)
	}

	hasReg, err := s.eventRepo.HasRegistrations(ctx, eventID)
	if err != nil {
		return mapEventRepoError(err)
	}
	if hasReg {
		return helper.NewAppError(
			http.StatusConflict,
			"EVENT_HAS_REGISTRATIONS",
			"event memiliki tiket aktif, batalkan event alih-alih menghapus fisik",
			nil,
		)
	}

	if err := s.eventRepo.Delete(ctx, eventID); err != nil {
		return mapEventRepoError(err)
	}

	return helper.NoContent(c)
}
