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

// SessionService menangani endpoint pengelolaan sesi (/api/v1/sessions).
type SessionService struct {
	events    repository.EventRepository
	sessions  repository.SessionRepository
	validator *helper.AppValidator
}

func NewSessionService(
	events repository.EventRepository,
	sessions repository.SessionRepository,
	validator *helper.AppValidator,
) *SessionService {
	return &SessionService{
		events:    events,
		sessions:  sessions,
		validator: validator,
	}
}

func mapSessionRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("sesi tidak ditemukan")
	case errors.Is(err, repository.ErrVersionConflict):
		return helper.NewAppError(
			http.StatusConflict,
			"VERSION_CONFLICT",
			"sesi sudah diubah oleh pengguna lain; silakan muat ulang data terbaru",
			nil,
		)
	case errors.Is(err, repository.ErrSessionHasTickets):
		return helper.NewAppError(
			http.StatusConflict,
			"SESSION_HAS_REGISTRATIONS",
			"sesi masih memiliki pendaftaran sehingga tidak dapat dihapus",
			nil,
		)
	default:
		return helper.ErrInternal(err)
	}
}

// CreateForEvent menangani POST /api/v1/events/:id/sessions.
func (s *SessionService) CreateForEvent(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	eventID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id event harus berupa bilangan bulat positif")
	}

	var req model.CreateSessionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.Name = strings.TrimSpace(req.Name)

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data sesi tidak valid", helper.ToValidationFields(errs))
	}

	if err := ValidateEventDates(req.StartTime, req.EndTime); err != nil {
		return err
	}

	if _, err := s.events.FindByID(ctx, eventID); err != nil {
		return mapEventRepoError(err)
	}

	ranges, err := s.sessions.FindRangesByEventID(ctx, eventID)
	if err != nil {
		return helper.ErrInternal(err)
	}
	if err := CheckScheduleOverlap(ranges, req.StartTime, req.EndTime, 0); err != nil {
		return err
	}

	activeCount, err := s.sessions.CountByEventID(ctx, eventID)
	if err != nil {
		return helper.ErrInternal(err)
	}
	if err := ValidateMaxActiveSessions(activeCount); err != nil {
		return err
	}

	session, err := s.sessions.Create(ctx, model.Session{
		EventID:           eventID,
		Name:              req.Name,
		StartTime:         req.StartTime,
		EndTime:           req.EndTime,
		TotalCapacity:     req.TotalCapacity,
		AvailableCapacity: req.TotalCapacity,
	})
	if err != nil {
		return helper.ErrInternal(err)
	}

	location := fmt.Sprintf("/api/v1/sessions/%d", session.ID)

	return helper.Created(c, "sesi berhasil ditambahkan", session, location)
}

// Patch menangani PATCH /api/v1/sessions/:id dengan Optimistic Locking.
func (s *SessionService) Patch(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id sesi harus berupa bilangan bulat positif")
	}

	var req model.PatchSessionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	if IsEmptySessionPatch(req) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"EMPTY_PATCH",
			"minimal satu field harus diubah selain version",
			nil,
		)
	}

	if req.Name != nil {
		v := strings.TrimSpace(*req.Name)
		req.Name = &v
	}

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data sesi tidak valid", helper.ToValidationFields(errs))
	}

	current, err := s.sessions.FindByID(ctx, id)
	if err != nil {
		return mapSessionRepoError(err)
	}

	registered := current.TotalCapacity - current.AvailableCapacity
	if registered < 0 {
		registered = 0
	}

	if req.TotalCapacity != nil {
		if err := ValidateSessionCapacity(*req.TotalCapacity, registered); err != nil {
			return err
		}
	}

	candidate := ApplySessionPatch(current, req)

	if err := ValidateEventDates(candidate.StartTime, candidate.EndTime); err != nil {
		return err
	}

	ranges, err := s.sessions.FindRangesByEventID(ctx, current.EventID)
	if err != nil {
		return helper.ErrInternal(err)
	}
	if err := CheckScheduleOverlap(ranges, candidate.StartTime, candidate.EndTime, candidate.ID); err != nil {
		return err
	}

	updated, err := s.sessions.UpdateWithVersion(ctx, candidate, req.Version)
	if err != nil {
		return mapSessionRepoError(err)
	}

	return helper.Success(c, "sesi berhasil diperbarui", updated)
}

// Delete menangani DELETE /api/v1/sessions/:id dengan proteksi 409.
func (s *SessionService) Delete(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id sesi harus berupa bilangan bulat positif")
	}

	hasRegistrations, err := s.sessions.HasRegistrations(ctx, id)
	if err != nil {
		return helper.ErrInternal(err)
	}
	if hasRegistrations {
		return helper.NewAppError(
			http.StatusConflict,
			"SESSION_HAS_REGISTRATIONS",
			"sesi masih memiliki pendaftaran sehingga tidak dapat dihapus",
			nil,
		)
	}

	if err := s.sessions.Delete(ctx, id); err != nil {
		return mapSessionRepoError(err)
	}

	return helper.NoContent(c)
}
