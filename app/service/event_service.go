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

// EventService menangani endpoint katalog dan pengelolaan event (/api/v1/events).
type EventService struct {
	events    repository.EventRepository
	sessions  repository.SessionRepository
	validator *helper.AppValidator
}

func NewEventService(
	events repository.EventRepository,
	sessions repository.SessionRepository,
	validator *helper.AppValidator,
) *EventService {
	return &EventService{
		events:    events,
		sessions:  sessions,
		validator: validator,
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
			"event masih memiliki pendaftaran; gunakan PATCH status menjadi cancelled",
			nil,
		)
	default:
		return helper.ErrInternal(err)
	}
}

// buildEventCursorMeta memotong hasil limit+1 menjadi limit dan menyusun meta.
func buildEventCursorMeta(limit int, items []model.Event) ([]model.Event, *model.CursorMeta) {
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	meta := &model.CursorMeta{
		Limit:   limit,
		HasMore: hasMore,
	}

	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		meta.NextCursor = helper.EncodeCursor(last.CreatedAt, last.ID)
	}

	return items, meta
}

// List menangani GET /api/v1/events (publik) dengan keyset cursor pagination.
func (s *EventService) List(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	q, err := helper.ParseCursorQuery(c)
	if err != nil {
		return err
	}

	if q.Limit < 1 {
		q.Limit = 10
	}

	items, err := s.events.FindAfterCursor(ctx, q)
	if err != nil {
		return helper.ErrInternal(err)
	}

	items, meta := buildEventCursorMeta(q.Limit, items)

	return helper.SuccessCursor(c, "katalog event berhasil diambil", items, meta)
}

// GetByID menangani GET /api/v1/events/:id (publik) beserta daftar sesinya.
func (s *EventService) GetByID(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id event harus berupa bilangan bulat positif")
	}

	event, err := s.events.FindByID(ctx, id)
	if err != nil {
		return mapEventRepoError(err)
	}

	sessions, err := s.sessions.FindByEventID(ctx, id)
	if err != nil {
		return helper.ErrInternal(err)
	}

	detail := model.EventDetail{
		Event:    event,
		Sessions: sessions,
	}

	return helper.Success(c, "detail event berhasil diambil", detail)
}

// Create menangani POST /api/v1/events.
func (s *EventService) Create(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	var req model.CreateEventRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Venue = strings.TrimSpace(req.Venue)
	req.Category = strings.TrimSpace(req.Category)
	req.Status = strings.TrimSpace(req.Status)

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data event tidak valid", helper.ToValidationFields(errs))
	}

	if req.Status == "" {
		req.Status = model.EventStatusDraft
	}
	if !IsValidEventStatus(req.Status) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"INVALID_STATUS",
			"status event tidak valid",
			nil,
		)
	}

	event, err := s.events.Create(ctx, model.Event{
		OrganizerID: actor.UserID,
		Title:       req.Title,
		Description: req.Description,
		Venue:       req.Venue,
		Category:    req.Category,
		Status:      req.Status,
	})
	if err != nil {
		return helper.ErrInternal(err)
	}

	location := fmt.Sprintf("/api/v1/events/%d", event.ID)

	return helper.Created(c, "event berhasil dibuat", event, location)
}

// Replace menangani PUT /api/v1/events/:id.
func (s *EventService) Replace(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id event harus berupa bilangan bulat positif")
	}

	var req model.ReplaceEventRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Venue = strings.TrimSpace(req.Venue)
	req.Category = strings.TrimSpace(req.Category)
	req.Status = strings.TrimSpace(req.Status)

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data event tidak valid", helper.ToValidationFields(errs))
	}

	existing, err := s.events.FindByID(ctx, id)
	if err != nil {
		return mapEventRepoError(err)
	}

	if !CanTransitionEventStatus(existing.Status, req.Status) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"INVALID_STATUS_TRANSITION",
			fmt.Sprintf("status event tidak dapat berubah dari %s ke %s", existing.Status, req.Status),
			nil,
		)
	}

	existing.Title = req.Title
	existing.Description = req.Description
	existing.Venue = req.Venue
	existing.Category = req.Category
	existing.Status = req.Status

	updated, err := s.events.Update(ctx, existing)
	if err != nil {
		return mapEventRepoError(err)
	}

	return helper.Success(c, "event berhasil diperbarui", updated)
}

// Patch menangani PATCH /api/v1/events/:id.
func (s *EventService) Patch(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id event harus berupa bilangan bulat positif")
	}

	var req model.PatchEventRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	if IsEmptyEventPatch(req) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"EMPTY_PATCH",
			"minimal satu field harus diubah",
			nil,
		)
	}

	if req.Title != nil {
		v := strings.TrimSpace(*req.Title)
		req.Title = &v
	}
	if req.Description != nil {
		v := strings.TrimSpace(*req.Description)
		req.Description = &v
	}
	if req.Venue != nil {
		v := strings.TrimSpace(*req.Venue)
		req.Venue = &v
	}
	if req.Category != nil {
		v := strings.TrimSpace(*req.Category)
		req.Category = &v
	}
	if req.Status != nil {
		v := strings.TrimSpace(*req.Status)
		req.Status = &v
	}

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data event tidak valid", helper.ToValidationFields(errs))
	}

	existing, err := s.events.FindByID(ctx, id)
	if err != nil {
		return mapEventRepoError(err)
	}

	candidate := ApplyEventPatch(existing, req)

	if candidate.Status != existing.Status && !CanTransitionEventStatus(existing.Status, candidate.Status) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"INVALID_STATUS_TRANSITION",
			fmt.Sprintf("status event tidak dapat berubah dari %s ke %s", existing.Status, candidate.Status),
			nil,
		)
	}

	updated, err := s.events.Update(ctx, candidate)
	if err != nil {
		return mapEventRepoError(err)
	}

	return helper.Success(c, "event berhasil diperbarui", updated)
}

// Delete menangani DELETE /api/v1/events/:id dengan proteksi 409.
func (s *EventService) Delete(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id event harus berupa bilangan bulat positif")
	}

	hasRegistrations, err := s.events.HasRegistrations(ctx, id)
	if err != nil {
		return helper.ErrInternal(err)
	}
	if hasRegistrations {
		return helper.NewAppError(
			http.StatusConflict,
			"EVENT_HAS_REGISTRATIONS",
			"event masih memiliki pendaftaran; gunakan PATCH status menjadi cancelled",
			nil,
		)
	}

	if err := s.events.Delete(ctx, id); err != nil {
		return mapEventRepoError(err)
	}

	return helper.NoContent(c)
}
