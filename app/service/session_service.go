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

// SessionService menangani logika bisnis pengelolaan jadwal dan kapasitas sesi event.
type SessionService struct {
	sessionRepo repository.SessionRepository
	eventRepo   repository.EventRepository
	validator   *helper.AppValidator
}

// NewSessionService membuat instance SessionService dengan repository sesi, event, dan validator.
func NewSessionService(
	sessionRepo repository.SessionRepository,
	eventRepo repository.EventRepository,
	validator *helper.AppValidator,
) *SessionService {
	return &SessionService{
		sessionRepo: sessionRepo,
		eventRepo:   eventRepo,
		validator:   validator,
	}
}

func mapSessionRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("sesi atau event tidak ditemukan")
	case errors.Is(err, repository.ErrVersionConflict):
		return helper.NewAppError(
			http.StatusConflict,
			"VERSION_CONFLICT",
			"data telah diubah oleh pihak lain, silakan muat ulang",
			nil,
		)
	case errors.Is(err, repository.ErrSessionHasTickets):
		return helper.NewAppError(
			http.StatusConflict,
			"SESSION_HAS_REGISTRATIONS",
			"sesi memiliki tiket aktif dan tidak dapat dihapus fisik",
			nil,
		)
	default:
		return helper.ErrInternal(err)
	}
}

func (s *SessionService) validateStruct(req any, msg string) error {
	if s.validator == nil {
		return helper.ErrInternal(errors.New("validator belum diinisialisasi"))
	}
	if errs := helper.ValidateStruct(req, *s.validator); len(errs) > 0 {
		return helper.ErrValidation(msg, helper.ToValidationFields(errs))
	}
	return nil
}

// CreateSession godoc
//
// @Summary      Tambahkan sesi ke event (BR-01 anti-bentrok & BR-02 maks 3 sesi)
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Param        id    path      int                         true  "ID event"
// @Param        body  body      model.CreateSessionRequest  true  "Payload sesi baru"
// @Success      201   {object}  model.WebResponse{data=model.Session}
// @Header       201   {string}  Location  "URL resource sesi baru"
// @Failure      400   {object}  model.ErrorResponse  "INVALID_PARAMETER, BAD_REQUEST"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404   {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409   {object}  model.ErrorResponse  "EVENT_CANCELLED"
// @Failure      422   {object}  model.ErrorResponse  "SCHEDULE_OVERLAP, MAX_SESSIONS_EXCEEDED, INVALID_DATE_RANGE"
// @Security     BearerAuth
// @Router       /events/{id}/sessions [post]
func (s *SessionService) CreateSession(c *fiber.Ctx) error {
	eventID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	var req model.CreateSessionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	req.Name = strings.TrimSpace(req.Name)
	if err := s.validateStruct(req, "validasi pembuatan sesi gagal"); err != nil {
		return err
	}

	if err := ValidateEventDates(req.StartTime, req.EndTime); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	ev, err := s.eventRepo.FindByID(ctx, eventID)
	if err != nil {
		return mapSessionRepoError(err)
	}
	if ev.Status == model.EventStatusCancelled {
		return helper.NewAppError(
			http.StatusConflict,
			"EVENT_CANCELLED",
			"tidak dapat menambahkan sesi pada event yang sudah dibatalkan",
			nil,
		)
	}

	count, err := s.sessionRepo.CountByEventID(ctx, eventID)
	if err != nil {
		return mapSessionRepoError(err)
	}
	if err := ValidateMaxActiveSessions(count); err != nil {
		return err
	}

	ranges, err := s.sessionRepo.FindRangesByEventID(ctx, eventID)
	if err != nil {
		return mapSessionRepoError(err)
	}
	if err := CheckScheduleOverlap(ranges, req.StartTime, req.EndTime, 0); err != nil {
		return err
	}

	created, err := s.sessionRepo.Create(ctx, model.Session{
		EventID:           eventID,
		Name:              req.Name,
		StartTime:         req.StartTime,
		EndTime:           req.EndTime,
		TotalCapacity:     req.TotalCapacity,
		AvailableCapacity: req.TotalCapacity,
	})
	if err != nil {
		return mapSessionRepoError(err)
	}

	location := fmt.Sprintf("/api/v1/sessions/%d", created.ID)
	return helper.Created(c, "sesi berhasil ditambahkan", created, location)
}

// PatchSession godoc
//
// @Summary      Perbarui jadwal atau kapasitas sesi dengan Optimistic Locking
// @Tags         sessions
// @Accept       json
// @Produce      json
// @Param        id    path      int                        true  "ID sesi"
// @Param        body  body      model.PatchSessionRequest  true  "Payload pembaruan sesi beserta version"
// @Success      200   {object}  model.WebResponse{data=model.Session}
// @Failure      400   {object}  model.ErrorResponse  "INVALID_PARAMETER, EMPTY_PATCH"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404   {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409   {object}  model.ErrorResponse  "VERSION_CONFLICT"
// @Failure      422   {object}  model.ErrorResponse  "SCHEDULE_OVERLAP, CAPACITY_BELOW_REGISTERED, INVALID_CAPACITY"
// @Security     BearerAuth
// @Router       /sessions/{id} [patch]
func (s *SessionService) PatchSession(c *fiber.Ctx) error {
	sessionID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	var req model.PatchSessionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	if IsEmptySessionPatch(req) {
		return helper.ErrBadRequest("EMPTY_PATCH", "minimal satu field harus dikirim untuk pembaruan")
	}

	if err := s.validateStruct(req, "validasi pembaruan sesi gagal"); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	current, err := s.sessionRepo.FindByID(ctx, sessionID)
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

	updatedPayload := ApplySessionPatch(current, req)
	if err := ValidateEventDates(updatedPayload.StartTime, updatedPayload.EndTime); err != nil {
		return err
	}

	if req.StartTime != nil || req.EndTime != nil {
		ranges, err := s.sessionRepo.FindRangesByEventID(ctx, current.EventID)
		if err != nil {
			return mapSessionRepoError(err)
		}
		if err := CheckScheduleOverlap(ranges, updatedPayload.StartTime, updatedPayload.EndTime, sessionID); err != nil {
			return err
		}
	}

	updated, err := s.sessionRepo.UpdateWithVersion(ctx, updatedPayload, req.Version)
	if err != nil {
		return mapSessionRepoError(err)
	}

	return helper.Success(c, "sesi berhasil diperbarui", updated)
}

// DeleteSession godoc
//
// @Summary      Hapus sesi (ditolak 409 jika sudah ada pendaftaran)
// @Tags         sessions
// @Produce      json
// @Param        id   path  int  true  "ID sesi"
// @Success      204  "No Content"
// @Failure      400  {object}  model.ErrorResponse  "INVALID_PARAMETER"
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403  {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404  {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409  {object}  model.ErrorResponse  "SESSION_HAS_REGISTRATIONS"
// @Security     BearerAuth
// @Router       /sessions/{id} [delete]
func (s *SessionService) DeleteSession(c *fiber.Ctx) error {
	sessionID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	if _, err := s.sessionRepo.FindByID(ctx, sessionID); err != nil {
		return mapSessionRepoError(err)
	}

	hasReg, err := s.sessionRepo.HasRegistrations(ctx, sessionID)
	if err != nil {
		return mapSessionRepoError(err)
	}
	if hasReg {
		return helper.NewAppError(
			http.StatusConflict,
			"SESSION_HAS_REGISTRATIONS",
			"sesi memiliki tiket aktif dan tidak dapat dihapus fisik",
			nil,
		)
	}

	if err := s.sessionRepo.Delete(ctx, sessionID); err != nil {
		return mapSessionRepoError(err)
	}

	return helper.NoContent(c)
}
