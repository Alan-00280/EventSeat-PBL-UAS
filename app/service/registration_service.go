package service

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
)

type RegistrationService struct {
	repo         repository.RegistrationRepository
	perms        *helper.PermissionSet
	validator    *helper.AppValidator
	activityLogs repository.ActivityLogRepository
}

func NewRegistrationService(
	repo repository.RegistrationRepository,
	perms *helper.PermissionSet,
	validator *helper.AppValidator,
	activityLogs repository.ActivityLogRepository,
) *RegistrationService {
	return &RegistrationService{
		repo:         repo,
		perms:        perms,
		validator:    validator,
		activityLogs: activityLogs,
	}
}

func parsePositiveIntParam(c *fiber.Ctx, name string) (int, error) {
	raw := strings.TrimSpace(c.Params(name))
	id, err := strconv.Atoi(raw)
	if err != nil || id < 1 {
		return 0, helper.ErrBadRequest("INVALID_PARAMETER", fmt.Sprintf("parameter %s harus berupa bilangan bulat positif", name))
	}
	return id, nil
}

func mapRegistrationRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("data sesi atau pendaftaran tidak ditemukan")
	case errors.Is(err, repository.ErrEventNotOpen):
		return helper.NewAppError(http.StatusConflict, "EVENT_NOT_OPEN", "pendaftaran hanya dibuka untuk event yang berstatus open", nil)
	case errors.Is(err, repository.ErrSessionFull):
		return helper.NewAppError(http.StatusConflict, "SESSION_FULL", "kuota sesi telah habis", nil)
	case errors.Is(err, repository.ErrAlreadyRegistered):
		return helper.NewAppError(http.StatusConflict, "ALREADY_REGISTERED", "anda sudah terdaftar aktif pada sesi ini", nil)
	case errors.Is(err, repository.ErrTicketCheckedIn):
		return helper.NewAppError(http.StatusConflict, "TICKET_ALREADY_CHECKED_IN", "tiket sudah pernah digunakan untuk check-in", nil)
	case errors.Is(err, repository.ErrTicketInvalid):
		return helper.NewAppError(http.StatusBadRequest, "TICKET_INVALID", "tiket tidak aktif atau sudah dibatalkan", nil)
	case errors.Is(err, repository.ErrScheduleOverlap):
		return helper.NewAppError(http.StatusUnprocessableEntity, "SCHEDULE_OVERLAP", "jadwal sesi bertabrakan dengan sesi lain yang sudah didaftari", nil)
	case errors.Is(err, repository.ErrMaxSessionsExceeded):
		return helper.NewAppError(http.StatusUnprocessableEntity, "MAX_SESSIONS_EXCEEDED", "maksimal 3 sesi aktif diperbolehkan dalam satu event", nil)
	default:
		return helper.ErrInternal(err)
	}
}

// RegisterSession godoc
//
// @Summary      Daftar ke sesi event (ACID Tx + outbox)
// @Tags         registrations
// @Produce      json
// @Param        id   path      int  true  "ID sesi"
// @Success      201  {object}  model.WebResponse{data=model.RegistrationDetail}
// @Header       201  {string}  Location  "URL resource tiket registrasi baru"
// @Failure      400  {object}  model.ErrorResponse  "INVALID_PARAMETER"
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      404  {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409  {object}  model.ErrorResponse  "SESSION_FULL, EVENT_NOT_OPEN, ALREADY_REGISTERED"
// @Failure      422  {object}  model.ErrorResponse  "SCHEDULE_OVERLAP, MAX_SESSIONS_EXCEEDED"
// @Security     BearerAuth
// @Router       /sessions/{id}/register [post]
func (s *RegistrationService) RegisterSession(c *fiber.Ctx) error {
	startedAt := time.Now()
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	sessionID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	detail, err := s.repo.RegisterSession(ctx, actor.UserID, sessionID)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	helper.RecordActivity(s.activityLogs, c, actor.UserID, model.ActivityActionRegisterSession, map[string]any{
		"registration_id": detail.ID,
		"session_id":      detail.SessionID,
		"ticket_code":     detail.TicketCode,
	}, startedAt)

	location := fmt.Sprintf("/api/v1/registrations/%d", detail.ID)
	return helper.Created(c, "pendaftaran sesi berhasil", detail, location)
}

// ListMine godoc
//
// @Summary      Riwayat pendaftaran dan tiket milik user login
// @Tags         registrations
// @Produce      json
// @Success      200  {object}  model.WebResponse{data=[]model.RegistrationDetail}
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Security     BearerAuth
// @Router       /registrations/mine [get]
func (s *RegistrationService) ListMine(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	items, err := s.repo.FindByUserID(ctx, actor.UserID)
	if err != nil {
		return helper.ErrInternal(err)
	}

	return helper.Success(c, "riwayat pendaftaran berhasil diambil", items)
}

// GetByID godoc
//
// @Summary      Detail tiket pendaftaran
// @Tags         registrations
// @Produce      json
// @Param        id   path      int  true  "ID registrasi"
// @Success      200  {object}  model.WebResponse{data=model.RegistrationDetail}
// @Failure      400  {object}  model.ErrorResponse  "INVALID_PARAMETER"
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403  {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404  {object}  model.ErrorResponse  "NOT_FOUND"
// @Security     BearerAuth
// @Router       /registrations/{id} [get]
func (s *RegistrationService) GetByID(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	regID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	detail, err := s.repo.FindDetailByID(ctx, regID)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	if err := s.perms.AuthorizeOwnedResource(actor, detail.UserID, helper.PermRegistrationRead); err != nil {
		return err
	}

	return helper.Success(c, "detail tiket berhasil diambil", detail)
}

// MoveSession godoc
//
// @Summary      Pindah sesi bebas deadlock
// @Tags         registrations
// @Accept       json
// @Produce      json
// @Param        id    path      int                       true  "ID registrasi"
// @Param        body  body      model.MoveSessionRequest  true  "Target sesi baru"
// @Success      200   {object}  model.WebResponse{data=model.RegistrationDetail}
// @Failure      400   {object}  model.ErrorResponse  "INVALID_PARAMETER, INVALID_JSON"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404   {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409   {object}  model.ErrorResponse  "SESSION_FULL, EVENT_NOT_OPEN, ALREADY_REGISTERED, TICKET_NOT_ACTIVE"
// @Failure      422   {object}  model.ErrorResponse  "SAME_SESSION, SCHEDULE_OVERLAP, MAX_SESSIONS_EXCEEDED"
// @Security     BearerAuth
// @Router       /registrations/{id}/move [post]
func (s *RegistrationService) MoveSession(c *fiber.Ctx) error {
	startedAt := time.Now()
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	regID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	var req model.MoveSessionRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data perpindahan sesi tidak valid", helper.ToValidationFields(errs))
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	// Cek kepemilikan terlebih dahulu sebelum menjalankan transaksi pindah sesi
	existing, err := s.repo.FindDetailByID(ctx, regID)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	if err := s.perms.AuthorizeOwnedResource(actor, existing.UserID, ""); err != nil {
		return err
	}

	if err := ValidateMoveSessionEligibility(
		existing.Status,
		existing.SessionID,
		req.TargetSessionID,
		model.EventStatusOpen,
		1,
		false,
	); err != nil {
		return err
	}

	updated, err := s.repo.MoveSession(ctx, regID, existing.UserID, req.TargetSessionID)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	helper.RecordActivity(s.activityLogs, c, actor.UserID, model.ActivityActionMoveSession, map[string]any{
		"registration_id": updated.ID,
		"from_session_id": existing.SessionID,
		"session_id":      updated.SessionID,
		"ticket_code":     updated.TicketCode,
	}, startedAt)

	return helper.Success(c, "perpindahan sesi berhasil", updated)
}

// Cancel godoc
//
// @Summary      Batalkan tiket (soft cancellation + pulihkan kuota)
// @Tags         registrations
// @Produce      json
// @Param        id   path  int  true  "ID registrasi"
// @Success      204  "No Content"
// @Failure      400  {object}  model.ErrorResponse  "INVALID_PARAMETER, TICKET_INVALID"
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403  {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404  {object}  model.ErrorResponse  "NOT_FOUND"
// @Security     BearerAuth
// @Router       /registrations/{id} [delete]
func (s *RegistrationService) Cancel(c *fiber.Ctx) error {
	startedAt := time.Now()
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	regID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	existing, err := s.repo.FindDetailByID(ctx, regID)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	if err := s.perms.AuthorizeOwnedResource(actor, existing.UserID, ""); err != nil {
		return err
	}

	if err := s.repo.CancelRegistration(ctx, regID, existing.UserID); err != nil {
		return mapRegistrationRepoError(err)
	}

	helper.RecordActivity(s.activityLogs, c, actor.UserID, model.ActivityActionCancelTicket, map[string]any{
		"registration_id": existing.ID,
		"session_id":      existing.SessionID,
		"ticket_code":     existing.TicketCode,
	}, startedAt)

	return helper.NoContent(c)
}

// CheckIn godoc
//
// @Summary      Verifikasi presensi check-in kode tiket
// @Tags         registrations
// @Accept       json
// @Produce      json
// @Param        body  body      model.CheckInRequest  true  "Kode tiket peserta"
// @Success      200   {object}  model.WebResponse{data=model.RegistrationDetail}
// @Failure      400   {object}  model.ErrorResponse  "INVALID_JSON, TICKET_INVALID"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404   {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409   {object}  model.ErrorResponse  "TICKET_ALREADY_CHECKED_IN"
// @Failure      422   {object}  model.ErrorResponse  "VALIDATION_ERROR"
// @Security     BearerAuth
// @Router       /checkin [post]
func (s *RegistrationService) CheckIn(c *fiber.Ctx) error {
	startedAt := time.Now()
	var req model.CheckInRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.TicketCode = strings.ToUpper(strings.TrimSpace(req.TicketCode))
	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data check-in tidak valid", helper.ToValidationFields(errs))
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	detail, err := s.repo.CheckIn(ctx, req.TicketCode)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	actorID := 0
	if actor, ok := helper.AuthUserFromFiber(c); ok {
		actorID = actor.UserID
	}
	helper.RecordActivity(s.activityLogs, c, actorID, model.ActivityActionCheckIn, map[string]any{
		"registration_id":     detail.ID,
		"participant_user_id": detail.UserID,
		"session_id":          detail.SessionID,
		"ticket_code":         detail.TicketCode,
	}, startedAt)

	return helper.Success(c, "check-in tiket berhasil", detail)
}

// ListParticipants godoc
//
// @Summary      Daftar peserta sesi (mendukung JSON dan CSV via Content Negotiation)
// @Tags         registrations
// @Produce      json,text/csv
// @Param        id      path    int     true   "ID sesi"
// @Param        Accept  header  string  false  "Format output"  Enums(application/json,text/csv)
// @Success      200     {object}  model.WebResponse{data=[]model.ParticipantRow}
// @Failure      400     {object}  model.ErrorResponse  "INVALID_PARAMETER"
// @Failure      401     {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403     {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404     {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      406     {object}  model.ErrorResponse  "NOT_ACCEPTABLE"
// @Security     BearerAuth
// @Router       /sessions/{id}/participants [get]
func (s *RegistrationService) ListParticipants(c *fiber.Ctx) error {
	sessionID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	mediaType, err := helper.NegotiateMediaType(c, helper.MediaTypeJSON, helper.MediaTypeCSV)
	if err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	participants, err := s.repo.ListParticipantsBySession(ctx, sessionID)
	if err != nil {
		return mapRegistrationRepoError(err)
	}

	if mediaType == helper.MediaTypeCSV {
		headers := []string{
			"RegistrationID",
			"TicketCode",
			"Username",
			"Email",
			"SessionName",
			"Status",
			"CheckedInAt",
			"RegisteredAt",
		}

		rows := make([][]string, 0, len(participants))
		for _, p := range participants {
			checkedIn := ""
			if p.CheckedInAt != nil {
				checkedIn = p.CheckedInAt.UTC().Format(time.RFC3339)
			}
			rows = append(rows, []string{
				strconv.Itoa(p.RegistrationID),
				p.TicketCode,
				p.Username,
				p.Email,
				p.SessionName,
				p.Status,
				checkedIn,
				p.RegisteredAt.UTC().Format(time.RFC3339),
			})
		}

		filename := fmt.Sprintf("session_%d_participants.csv", sessionID)
		return helper.WriteCSVResponse(c, filename, headers, rows)
	}

	return helper.Success(c, "daftar peserta sesi berhasil diambil", participants)
}