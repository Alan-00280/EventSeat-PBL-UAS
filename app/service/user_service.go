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

// UserService menangani endpoint Admin User Management (/api/v1/users).
type UserService struct {
	users     repository.UserRepository
	perms     *helper.PermissionSet
	validator *helper.AppValidator
}

func NewUserService(
	users repository.UserRepository,
	perms *helper.PermissionSet,
	validator *helper.AppValidator,
) *UserService {
	return &UserService{
		users:     users,
		perms:     perms,
		validator: validator,
	}
}

func mapUserRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("user tidak ditemukan")
	case errors.Is(err, repository.ErrDuplicate):
		return helper.ErrConflict("username atau email sudah digunakan")
	case errors.Is(err, repository.ErrUserHasReferences):
		return helper.NewAppError(
			http.StatusConflict,
			"USER_HAS_REFERENCES",
			"user masih memiliki event atau pendaftaran sehingga tidak dapat dihapus",
			nil,
		)
	default:
		return helper.ErrInternal(err)
	}
}

// List menangani GET /api/v1/users dengan offset pagination, filter role, dan sort.
func (s *UserService) List(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	q := helper.ParseListQuery(c)

	users, total, err := s.users.FindAll(ctx, q)
	if err != nil {
		return helper.ErrInternal(err)
	}

	meta := &model.Meta{
		Page:       q.Page,
		Limit:      q.Limit,
		Total:      total,
		TotalPages: CountTotalPages(total, q.Limit),
	}

	return helper.SuccessList(c, "daftar user berhasil diambil", users, meta)
}

// GetByID menangani GET /api/v1/users/:id dengan Ownership / user:read:any.
func (s *UserService) GetByID(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id user harus berupa bilangan bulat positif")
	}

	user, err := s.users.FindByID(ctx, id)
	if err != nil {
		return mapUserRepoError(err)
	}

	if err := s.perms.AuthorizeOwnedResource(actor, user.ID, helper.PermUserReadAny); err != nil {
		return err
	}

	return helper.Success(c, "detail user berhasil diambil", user)
}

// Patch menangani PATCH /api/v1/users/:id dengan Ownership / user:update:any.
func (s *UserService) Patch(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id user harus berupa bilangan bulat positif")
	}

	var req model.PatchUserRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	if IsEmptyUserPatch(req) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"EMPTY_PATCH",
			"minimal satu field harus diubah",
			nil,
		)
	}

	// Trim sebelum validasi agar spasi di awal/akhir tidak lolos aturan min/max.
	if req.Username != nil {
		v := strings.TrimSpace(*req.Username)
		req.Username = &v
	}
	if req.Email != nil {
		v := strings.TrimSpace(*req.Email)
		req.Email = &v
	}

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data user tidak valid", helper.ToValidationFields(errs))
	}

	existing, err := s.users.FindByID(ctx, id)
	if err != nil {
		return mapUserRepoError(err)
	}

	if err := s.perms.AuthorizeOwnedResource(actor, existing.ID, helper.PermUserUpdateAny); err != nil {
		return err
	}

	updated, err := s.users.Update(ctx, ApplyUserPatch(existing, req))
	if err != nil {
		return mapUserRepoError(err)
	}

	return helper.Success(c, "profil user berhasil diperbarui", updated)
}

// Delete menangani DELETE /api/v1/users/:id (dilarang menghapus akun sendiri).
func (s *UserService) Delete(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id user harus berupa bilangan bulat positif")
	}

	if err := GuardSelfDelete(actor.UserID, id); err != nil {
		return err
	}

	if err := s.users.Delete(ctx, id); err != nil {
		return mapUserRepoError(err)
	}

	return helper.NoContent(c)
}

// AssignRole menangani PATCH /api/v1/users/:id/role (dilarang mengubah role sendiri).
func (s *UserService) AssignRole(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	id, ok := helper.ParamID(c)
	if !ok {
		return helper.ErrBadRequest("INVALID_PARAMETER", "id user harus berupa bilangan bulat positif")
	}

	var req model.AssignRoleRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.Role = strings.TrimSpace(req.Role)
	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data role tidak valid", helper.ToValidationFields(errs))
	}

	if !helper.IsValidRole(req.Role) {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"INVALID_ROLE",
			"role harus salah satu dari: admin, staff, user",
			nil,
		)
	}

	if err := GuardSelfRoleChange(actor.UserID, id); err != nil {
		return err
	}

	updated, err := s.users.UpdateRole(ctx, id, req.Role)
	if err != nil {
		return mapUserRepoError(err)
	}

	return helper.Success(c, "role user berhasil diperbarui", updated)
}
