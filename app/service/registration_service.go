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
	repo      repository.RegistrationRepository
	perms     *helper.PermissionSet
	validator *helper.AppValidator
}

func NewRegistrationService(
	repo repository.RegistrationRepository,
	perms *helper.PermissionSet,
	validator *helper.AppValidator,
) *RegistrationService {
	return &RegistrationService{
		repo:      repo,
		perms:     perms,
		validator: validator,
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

// POST /api/v1/sessions/:id/register
func (s *RegistrationService) RegisterSession(c *fiber.Ctx) error {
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

	location := fmt.Sprintf("/api/v1/registrations/%d", detail.ID)
	return helper.Created(c, "pendaftaran sesi berhasil", detail, location)
}

// GET /api/v1/registrations/mine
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

// GET /api/v1/registrations/:id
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

// POST /api/v1/registrations/:id/move
func (s *RegistrationService) MoveSession(c *fiber.Ctx) error {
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

	return helper.Success(c, "perpindahan sesi berhasil", updated)
}

// DELETE /api/v1/registrations/:id
func (s *RegistrationService) Cancel(c *fiber.Ctx) error {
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

	return helper.NoContent(c)
}

// POST /api/v1/checkin
func (s *RegistrationService) CheckIn(c *fiber.Ctx) error {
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

	return helper.Success(c, "check-in tiket berhasil", detail)
}

// GET /api/v1/sessions/:id/participants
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