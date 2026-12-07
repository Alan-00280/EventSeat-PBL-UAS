package service

// TODO
// 1. Create JWTManager Helper
// 2. Make a Process for: Load and Set Common Password to Memory
// 3. Create App Validator and Implement the common password

// TODO
// *Create Auth Service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
)

type AuthService struct {
	users         repository.UserRepository
	tokens        repository.TokenRepository
	jwt           *helper.JWTManager
	refreshTTL    time.Duration
	appValidator  *helper.AppValidator
	permissionSet *helper.PermissionSet
	activityLogs  repository.ActivityLogRepository
}

func NewAuthService(
	users repository.UserRepository,
	tokens repository.TokenRepository,
	jwt *helper.JWTManager,
	refreshTTL time.Duration,
	appValidator *helper.AppValidator,
	permissionSet *helper.PermissionSet,
	activityLogs repository.ActivityLogRepository,
) *AuthService {
	return &AuthService{
		users:         users,
		tokens:        tokens,
		jwt:           jwt,
		refreshTTL:    refreshTTL,
		appValidator:  appValidator,
		permissionSet: permissionSet,
		activityLogs:  activityLogs,
	}
}

const refreshTokenByte = 32

// Register godoc
//
// @Summary      Registrasi akun peserta baru
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      model.RegisterReq  true  "Payload registrasi akun"
// @Success      201   {object}  model.WebResponse{data=model.User}
// @Header       201   {string}  Location  "URL resource user baru"
// @Failure      400   {object}  model.ErrorResponse  "BAD_REQUEST_AUTHENTICATION"
// @Failure      409   {object}  model.ErrorResponse  "CONFLICT"
// @Failure      422   {object}  model.ErrorResponse  "VALIDATION_ERROR"
// @Router       /auth/register [post]
func (s *AuthService) Register(c *fiber.Ctx) error {
	startedAt := time.Now()
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	var req model.RegisterReq
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST_AUTHENTICATION", "JSON invalid!")
	}

	req.Username = strings.TrimSpace(req.Username)
	req.Email = strings.TrimSpace(req.Email)

	if errs := helper.ValidateStruct(req, *s.appValidator); len(errs) > 0 {
		vals := helper.ToValidationFields(errs)
		return helper.ErrValidation("Validasi Register", vals)
	}

	hash_password, err := helper.HashPassword(req.Password)
	if err != nil {
		return helper.ErrInternal(err)
	}

	user, err := s.users.Create(ctx, model.User{
		Username: req.Username,
		Email:    req.Email,
		Password: hash_password,
		Role:     "user",
		IsActive: true,
	})
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return helper.ErrConflict("username telah terdaftar")
		}

		return helper.ErrInternal(err)
	}

	helper.RecordActivity(s.activityLogs, c, user.ID, model.ActivityActionRegister, map[string]any{
		"username": user.Username,
	}, startedAt)

	return helper.Created(c, "user berhasil didaftarkan", user, "/api/v1/users/"+strconv.Itoa(user.ID))
}

// Login godoc
//
// @Summary      Login pengguna
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      model.LoginReq  true  "Kredensial login"
// @Success      200   {object}  model.WebResponse{data=model.TokenPair}
// @Failure      400   {object}  model.ErrorResponse  "BAD_REQUEST_AUTHENTICATION"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      422   {object}  model.ErrorResponse  "VALIDATION_ERROR"
// @Failure      429   {object}  model.ErrorResponse  "RATE_LIMIT_EXCEEDED"
// @Router       /auth/login [post]
func (s *AuthService) Login(c *fiber.Ctx) error {
	startedAt := time.Now()
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	var req model.LoginReq
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST_AUTHENTICATION", "JSON invalid!")
	}

	if errs := helper.ValidateStruct(req, *s.appValidator); len(errs) > 0 {
		vals := helper.ToValidationFields(errs)
		return helper.ErrValidation("Validasi Login", vals)
	}

	user, err := s.users.FindByUsername(ctx, req.Username)
	if err != nil {
		helper.VerifyDummyPassword(req.Password)
		return helper.ErrUnauthorized("password / username salah")
	}

	if !helper.VerifyPassword(user.Password, req.Password) {
		return helper.ErrUnauthorized("password / username salah")
	}

	if !user.IsActive {
		return helper.ErrForbidden("akun dinonaktifkan")
	}

	// create pair
	pair, err := s.issueTokenPair(ctx, user)
	if err != nil {
		return helper.ErrInternal(err)
	}

	helper.RecordActivity(s.activityLogs, c, user.ID, model.ActivityActionLogin, map[string]any{
		"username": user.Username,
	}, startedAt)

	return helper.Success(c, "login berhasil", pair)
}

// Refresh godoc
//
// @Summary      Rotasi refresh token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      model.RefreshReq  true  "Refresh token aktif"
// @Success      200   {object}  model.WebResponse{data=model.TokenPair}
// @Failure      400   {object}  model.ErrorResponse  "BAD_REQUEST_AUTHENTICATION"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Router       /auth/refresh [post]
func (s *AuthService) Refresh(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	var req model.RefreshReq
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST_AUTHENTICATION", "JSON invalid!")
	}

	if strings.TrimSpace(req.RefreshToken) == "" {
		return helper.ErrBadRequest("BAD_REQUEST_AUTHENTICATION", "refresh token kosong")
	}

	hash := helper.SHA256Hex(req.RefreshToken)
	refresh_token, err := s.tokens.FindActive(ctx, hash)
	if err != nil {
		return helper.ErrUnauthorized("token refresh tidak valid / kedaluarwsa")
	}

	user, err := s.users.FindByID(ctx, refresh_token.UserID)
	if err != nil || !user.IsActive {
		return helper.ErrUnauthorized("akun tidak bisa dipakai")
	}

	if err := s.tokens.Revoke(ctx, refresh_token.TokenHash); err != nil {
		return helper.ErrInternal(err)
	}

	pair, err := s.issueTokenPair(ctx, user)
	if err != nil {
		return helper.ErrInternal(err)
	}

	return helper.Success(c, "berhasil membuat token baru", pair)
}

// Logout godoc
//
// @Summary      Logout dan cabut refresh token
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      model.RefreshReq  true  "Refresh token yang dicabut"
// @Success      200   {object}  model.WebResponse
// @Failure      400   {object}  model.ErrorResponse  "BAD_REQUEST_AUTHENTICATION"
// @Router       /auth/logout [post]
func (s *AuthService) Logout(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	var req model.RefreshReq
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("BAD_REQUEST_AUTHENTICATION", "JSON invalid!")
	}

	if strings.TrimSpace(req.RefreshToken) != "" {
		_ = s.tokens.Revoke(ctx, helper.SHA256Hex(req.RefreshToken))
	}

	return helper.Success(c, "berhasil logout", nil)
}

// Me godoc
//
// @Summary      Profil pengguna login beserta daftar permission
// @Tags         auth
// @Produce      json
// @Success      200  {object}  model.WebResponse{data=model.MeResponse}
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Security     BearerAuth
// @Router       /auth/me [get]
func (s *AuthService) Me(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	authUser, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("belum terautentikasi")
	}

	user, err := s.users.FindByID(ctx, authUser.UserID)
	if err != nil {
		return helper.ErrUnauthorized("user tidak ditemukan")
	}

	return helper.Success(c, "user berhasil ditemukan", model.MeResponse{
		User:        user,
		Permissions: s.permissionSet.PermissionsForRole(user.Role),
	})
}

// func (s *AuthService) issueTokenPair(*fiber.Ctx, model.User) (model.TokenPair, error) :
//
//	generate accesstoken jwt.generateAccess(), generate refresh token use helper function, token.Save ini ngesave refresh token, return model.TokenPair
func (s *AuthService) issueTokenPair(ctx context.Context, user model.User) (model.TokenPair, error) {
	acces_token, err := s.jwt.GenerateAccessToken(user)
	if err != nil {
		return model.TokenPair{}, err
	}

	refresh_token, err := helper.RandomToken(refreshTokenByte)
	if err != nil {
		return model.TokenPair{}, err
	}

	if err := s.tokens.Save(ctx, model.RefreshToken{
		UserID:    user.ID,
		TokenHash: helper.SHA256Hex(refresh_token),
		ExpiredAt: time.Now().Add(s.refreshTTL),
	}); err != nil {
		return model.TokenPair{}, err
	}

	return model.TokenPair{
		AccessToken:  acces_token,
		RefreshToken: refresh_token,
		TokenType:    "Bearer",
		ExpiredIn:    int(s.jwt.GetTTL().Seconds()),
	}, nil
}
