package service

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
)

// UserService menangani logika bisnis manajemen pengguna (admin & profil).
type UserService struct {
	repo      repository.UserRepository
	perms     *helper.PermissionSet
	validator *helper.AppValidator
}

// NewUserService membuat instance UserService dengan dependency repository, RBAC, dan validator.
func NewUserService(
	repo repository.UserRepository,
	perms *helper.PermissionSet,
	validator *helper.AppValidator,
) *UserService {
	return &UserService{
		repo:      repo,
		perms:     perms,
		validator: validator,
	}
}

func mapUserRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("user tidak ditemukan")
	case errors.Is(err, repository.ErrDuplicate):
		return helper.NewAppError(http.StatusConflict, "DUPLICATE_ENTRY", "username atau email sudah digunakan", nil)
	default:
		return helper.ErrInternal(err)
	}
}

func (s *UserService) validateStruct(req any, msg string) error {
	if s.validator == nil {
		return helper.ErrInternal(errors.New("validator belum diinisialisasi"))
	}
	if errs := helper.ValidateStruct(req, *s.validator); len(errs) > 0 {
		return helper.ErrValidation(msg, helper.ToValidationFields(errs))
	}
	return nil
}

// ListUsers menangani GET /api/v1/users dengan offset pagination dan filter role/search.
func (s *UserService) ListUsers(c *fiber.Ctx) error {
	q := helper.ParseListQuery(c)

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	users, total, err := s.repo.FindAll(ctx, q)
	if err != nil {
		return mapUserRepoError(err)
	}

	meta := model.Meta{
		Page:       q.Page,
		Limit:      q.Limit,
		Total:      total,
		TotalPages: CountTotalPages(total, q.Limit),
	}

	return helper.SuccessList(c, "daftar user berhasil diambil", users, &meta)
}

// GetUserByID menangani GET /api/v1/users/:id dengan ownership check sebelum query DB.
func (s *UserService) GetUserByID(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	targetID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	// Anti-timing attack (Modul 6): periksa hak akses sebelum query target ke DB.
	if err := s.perms.AuthorizeOwnedResource(actor, targetID, helper.PermUserReadAny); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	user, err := s.repo.FindByID(ctx, targetID)
	if err != nil {
		return mapUserRepoError(err)
	}

	return helper.Success(c, "detail user berhasil diambil", user)
}

// PatchUser menangani PATCH /api/v1/users/:id dengan partial update pointer DTO.
func (s *UserService) PatchUser(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	targetID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	// Anti-timing attack (Modul 6): periksa hak akses sebelum query target ke DB.
	if err := s.perms.AuthorizeOwnedResource(actor, targetID, helper.PermUserUpdateAny); err != nil {
		return err
	}

	var req model.PatchUserRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	if IsEmptyUserPatch(req) {
		return helper.ErrBadRequest("EMPTY_PATCH", "minimal satu field harus dikirim untuk pembaruan")
	}

	if err := s.validateStruct(req, "validasi pembaruan user gagal"); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	current, err := s.repo.FindByID(ctx, targetID)
	if err != nil {
		return mapUserRepoError(err)
	}

	updatedPayload := ApplyUserPatch(current, req)
	updated, err := s.repo.Update(ctx, updatedPayload)
	if err != nil {
		return mapUserRepoError(err)
	}

	return helper.Success(c, "data user berhasil diperbarui", updated)
}

// DeleteUser menangani DELETE /api/v1/users/:id dengan proteksi anti self-delete (BR-06).
func (s *UserService) DeleteUser(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	targetID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	if err := GuardSelfDelete(actor.UserID, targetID); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	if err := s.repo.Delete(ctx, targetID); err != nil {
		return mapUserRepoError(err)
	}

	return helper.NoContent(c)
}

// AssignRole menangani PATCH /api/v1/users/:id/role dengan proteksi anti self-lockout (BR-06).
func (s *UserService) AssignRole(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	targetID, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "parameter id harus berupa bilangan bulat positif")
	}

	var req model.AssignRoleRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST", "payload JSON tidak valid")
	}

	req.Role = strings.TrimSpace(req.Role)
	if err := s.validateStruct(req, "validasi pengubahan role gagal"); err != nil {
		return err
	}

	if !helper.IsValidRole(req.Role) {
		return helper.ErrValidation("role tidak valid", []model.ValidationField{
			{Field: "role", Message: "role harus salah satu dari: admin, staff, user"},
		})
	}

	if err := GuardSelfRoleChange(actor.UserID, targetID); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	updated, err := s.repo.UpdateRole(ctx, targetID, req.Role)
	if err != nil {
		return mapUserRepoError(err)
	}

	return helper.Success(c, "role user berhasil diperbarui", updated)
}
