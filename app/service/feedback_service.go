package service

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type FeedbackService struct {
	feedbackRepo repository.FeedbackRepository
	regRepo      repository.RegistrationRepository
	perms        *helper.PermissionSet
	validator    *helper.AppValidator
}

func NewFeedbackService(
	feedbackRepo repository.FeedbackRepository,
	regRepo repository.RegistrationRepository,
	perms *helper.PermissionSet,
	validator *helper.AppValidator,
) *FeedbackService {
	return &FeedbackService{
		feedbackRepo: feedbackRepo,
		regRepo:      regRepo,
		perms:        perms,
		validator:    validator,
	}
}

func parseObjectIDParam(c *fiber.Ctx, name string) (bson.ObjectID, error) {
	raw := strings.TrimSpace(c.Params(name))
	oid, err := bson.ObjectIDFromHex(raw)
	if err != nil {
		return bson.NilObjectID, helper.ErrBadRequest("INVALID_OBJECT_ID", fmt.Sprintf("parameter %s harus berupa BSON ObjectID hex yang valid", name))
	}
	return oid, nil
}

func mapFeedbackRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.ErrNotFound("ulasan tidak ditemukan")
	case errors.Is(err, repository.ErrDuplicate):
		return helper.NewAppError(http.StatusConflict, "FEEDBACK_ALREADY_EXISTS", "anda sudah memberikan ulasan pada sesi ini", nil)
	case errors.Is(err, repository.ErrReplyLimitReached):
		return helper.NewAppError(http.StatusConflict, "REPLY_LIMIT_REACHED", "batas maksimal 50 balasan panitia pada ulasan ini telah tercapai", nil)
	case errors.Is(err, repository.ErrSelfVoteForbidden):
		return helper.NewAppError(http.StatusConflict, "SELF_VOTE_FORBIDDEN", "tidak dapat memberikan vote pada feedback sendiri", nil)
	case errors.Is(err, repository.ErrAlreadyVoted):
		return helper.NewAppError(http.StatusConflict, "ALREADY_VOTED", "anda sudah memberikan vote bermanfaat pada ulasan ini", nil)
	default:
		return helper.ErrInternal(err)
	}
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(tags))
	clean := make([]string, 0, len(tags))
	for _, t := range tags {
		norm := strings.ToLower(strings.TrimSpace(t))
		if norm == "" {
			continue
		}
		if _, exists := seen[norm]; !exists {
			seen[norm] = struct{}{}
			clean = append(clean, norm)
		}
	}
	return clean
}

// GetStats godoc
//
// @Summary      Statistik agregasi rating dan top tags feedback (MongoDB $facet)
// @Tags         feedback
// @Produce      json
// @Param        event_id  query     int  false  "Filter ID event"
// @Success      200       {object}  model.WebResponse{data=model.FeedbackStatsResponse}
// @Failure      400       {object}  model.ErrorResponse  "INVALID_QUERY"
// @Router       /feedback/stats [get]
func (s *FeedbackService) GetStats(c *fiber.Ctx) error {
	var eventIDPtr *int
	rawEventID := strings.TrimSpace(c.Query("event_id"))
	if rawEventID != "" {
		parsed, err := strconv.Atoi(rawEventID)
		if err != nil || parsed < 1 {
			return helper.ErrBadRequest("INVALID_QUERY", "query event_id harus berupa bilangan bulat positif")
		}
		eventIDPtr = &parsed
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	stats, err := s.feedbackRepo.GetStats(ctx, eventIDPtr)
	if err != nil {
		return helper.ErrInternal(err)
	}

	return helper.Success(c, "statistik feedback berhasil diambil", stats)
}

// ListBySession godoc
//
// @Summary      Daftar ulasan sesi dengan cursor pagination BSON ObjectID
// @Tags         feedback
// @Produce      json
// @Param        id      path      int     true   "ID sesi"
// @Param        limit   query     int     false  "Jumlah ulasan (1-100)"  default(20)
// @Param        cursor  query     string  false  "BSON ObjectID hex halaman berikutnya"
// @Success      200     {object}  model.WebResponseCursor{data=[]model.Feedback}
// @Failure      400     {object}  model.ErrorResponse  "INVALID_PARAMETER, INVALID_QUERY, INVALID_CURSOR"
// @Router       /sessions/{id}/feedback [get]
func (s *FeedbackService) ListBySession(c *fiber.Ctx) error {
	sessionID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	limit := 20
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil || parsedLimit < 1 || parsedLimit > 100 {
			return helper.ErrBadRequest("INVALID_QUERY", "parameter limit harus bernilai antara 1 hingga 100")
		}
		limit = parsedLimit
	}

	var afterID *bson.ObjectID
	if rawCursor := strings.TrimSpace(c.Query("cursor")); rawCursor != "" {
		oid, err := bson.ObjectIDFromHex(rawCursor)
		if err != nil {
			return helper.ErrBadRequest("INVALID_CURSOR", "parameter cursor harus berupa BSON ObjectID hex yang valid")
		}
		afterID = &oid
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	items, hasMore, err := s.feedbackRepo.ListBySessionCursor(ctx, sessionID, afterID, limit)
	if err != nil {
		return helper.ErrInternal(err)
	}

	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = items[len(items)-1].ID
	}

	meta := &model.CursorMeta{
		Limit:      limit,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}

	return helper.SuccessCursor(c, "daftar feedback sesi berhasil diambil", items, meta)
}

// Create godoc
//
// @Summary      Kirim ulasan sesi (wajib berstatus checked_in di PostgreSQL)
// @Tags         feedback
// @Accept       json
// @Produce      json
// @Param        id    path      int                          true  "ID sesi"
// @Param        body  body      model.CreateFeedbackRequest  true  "Payload ulasan sesi"
// @Success      201   {object}  model.WebResponse{data=model.Feedback}
// @Header       201   {string}  Location  "URL resource feedback baru"
// @Failure      400   {object}  model.ErrorResponse  "INVALID_PARAMETER, INVALID_JSON"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "NOT_CHECKED_IN"
// @Failure      409   {object}  model.ErrorResponse  "FEEDBACK_ALREADY_EXISTS"
// @Failure      422   {object}  model.ErrorResponse  "VALIDATION_ERROR"
// @Security     BearerAuth
// @Router       /sessions/{id}/feedback [post]
func (s *FeedbackService) Create(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	sessionID, err := parsePositiveIntParam(c, "id")
	if err != nil {
		return err
	}

	var req model.CreateFeedbackRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.Comment = strings.TrimSpace(req.Comment)
	req.Tags = normalizeTags(req.Tags)

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data ulasan tidak valid", helper.ToValidationFields(errs))
	}

	if err := ValidateFeedbackInput(req.Rating, req.Comment); err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	// Verifikasi silang lintas database (PostgreSQL -> MongoDB):
	// Pastikan user terdaftar pada sesi ini dan berstatus checked_in
	reg, err := s.regRepo.FindBySessionAndUser(ctx, sessionID, actor.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.NewAppError(
				http.StatusForbidden,
				"NOT_CHECKED_IN",
				"hanya peserta yang hadir (checked-in) yang dapat memberikan feedback",
				nil,
			)
		}
		return helper.ErrInternal(err)
	}

	if reg.Status != model.RegistrationStatusCheckedIn {
		return helper.NewAppError(
			http.StatusForbidden,
			"NOT_CHECKED_IN",
			"hanya peserta yang hadir (checked-in) yang dapat memberikan feedback",
			nil,
		)
	}

	regDetail, err := s.regRepo.FindDetailByID(ctx, reg.ID)
	if err != nil {
		return helper.ErrInternal(err)
	}

	created, err := s.feedbackRepo.Create(ctx, model.Feedback{
		EventID:   regDetail.EventID,
		SessionID: sessionID,
		UserID:    actor.UserID,
		Rating:    req.Rating,
		Comment:   req.Comment,
		Tags:      req.Tags,
	})
	if err != nil {
		return mapFeedbackRepoError(err)
	}

	location := fmt.Sprintf("/api/v1/feedback/%s", created.ID)
	return helper.Created(c, "feedback berhasil dikirim", created, location)
}

// Update godoc
//
// @Summary      Perbarui ulasan milik sendiri
// @Tags         feedback
// @Accept       json
// @Produce      json
// @Param        id    path      string                       true  "BSON ObjectID feedback"
// @Param        body  body      model.UpdateFeedbackRequest  true  "Field ulasan yang diperbarui"
// @Success      200   {object}  model.WebResponse{data=model.Feedback}
// @Failure      400   {object}  model.ErrorResponse  "INVALID_OBJECT_ID, INVALID_JSON, EMPTY_PATCH"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404   {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      422   {object}  model.ErrorResponse  "VALIDATION_ERROR"
// @Security     BearerAuth
// @Router       /feedback/{id} [patch]
func (s *FeedbackService) Update(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	feedbackID, err := parseObjectIDParam(c, "id")
	if err != nil {
		return err
	}

	var req model.UpdateFeedbackRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	if req.Rating == nil && req.Comment == nil && req.Tags == nil {
		return helper.ErrBadRequest("EMPTY_PATCH", "minimal satu field (rating, comment, atau tags) wajib diisi")
	}

	if req.Comment != nil {
		trimmed := strings.TrimSpace(*req.Comment)
		req.Comment = &trimmed
	}
	if req.Tags != nil {
		req.Tags = normalizeTags(req.Tags)
	}

	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data pembaruan ulasan tidak valid", helper.ToValidationFields(errs))
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	existing, err := s.feedbackRepo.FindByID(ctx, feedbackID)
	if err != nil {
		return mapFeedbackRepoError(err)
	}

	// Hanya pemilik ulasan yang boleh mengubah ulasannya sendiri
	if err := s.perms.AuthorizeOwnedResource(actor, existing.UserID, ""); err != nil {
		return err
	}

	finalRating := existing.Rating
	if req.Rating != nil {
		finalRating = *req.Rating
	}
	finalComment := existing.Comment
	if req.Comment != nil {
		finalComment = *req.Comment
	}
	if err := ValidateFeedbackInput(finalRating, finalComment); err != nil {
		return err
	}

	updated, err := s.feedbackRepo.Update(ctx, feedbackID, req)
	if err != nil {
		return mapFeedbackRepoError(err)
	}

	return helper.Success(c, "feedback berhasil diperbarui", updated)
}

// Delete godoc
//
// @Summary      Hapus ulasan (pemilik atau moderator admin)
// @Tags         feedback
// @Produce      json
// @Param        id   path  string  true  "BSON ObjectID feedback"
// @Success      204  "No Content"
// @Failure      400  {object}  model.ErrorResponse  "INVALID_OBJECT_ID"
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403  {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404  {object}  model.ErrorResponse  "NOT_FOUND"
// @Security     BearerAuth
// @Router       /feedback/{id} [delete]
func (s *FeedbackService) Delete(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	feedbackID, err := parseObjectIDParam(c, "id")
	if err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	existing, err := s.feedbackRepo.FindByID(ctx, feedbackID)
	if err != nil {
		return mapFeedbackRepoError(err)
	}

	// Pemilik ulasan atau moderator (feedback:moderate) dapat menghapus ulasan
	if err := s.perms.AuthorizeOwnedResource(actor, existing.UserID, helper.PermFeedbackModerate); err != nil {
		return err
	}

	if err := s.feedbackRepo.Delete(ctx, feedbackID); err != nil {
		return mapFeedbackRepoError(err)
	}

	return helper.NoContent(c)
}

// AddReply godoc
//
// @Summary      Tambahkan balasan resmi panitia ke ulasan (maks 50)
// @Tags         feedback
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "BSON ObjectID feedback"
// @Param        body  body      model.CreateReplyRequest  true  "Pesan balasan panitia"
// @Success      201   {object}  model.WebResponse{data=model.Feedback}
// @Header       201   {string}  Location  "URL resource feedback"
// @Failure      400   {object}  model.ErrorResponse  "INVALID_OBJECT_ID, INVALID_JSON"
// @Failure      401   {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      403   {object}  model.ErrorResponse  "FORBIDDEN"
// @Failure      404   {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409   {object}  model.ErrorResponse  "REPLY_LIMIT_REACHED"
// @Failure      422   {object}  model.ErrorResponse  "VALIDATION_ERROR"
// @Security     BearerAuth
// @Router       /feedback/{id}/replies [post]
func (s *FeedbackService) AddReply(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	feedbackID, err := parseObjectIDParam(c, "id")
	if err != nil {
		return err
	}

	var req model.CreateReplyRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.ErrBadRequest("INVALID_JSON", "format JSON request tidak valid")
	}

	req.Message = strings.TrimSpace(req.Message)
	if errs := helper.ValidateStruct(req, *s.validator); errs != nil {
		return helper.ErrValidation("data balasan panitia tidak valid", helper.ToValidationFields(errs))
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	updated, err := s.feedbackRepo.AddReply(ctx, feedbackID, model.FeedbackReply{
		StaffID: actor.UserID,
		Message: req.Message,
	})
	if err != nil {
		return mapFeedbackRepoError(err)
	}

	location := fmt.Sprintf("/api/v1/feedback/%s", updated.ID)
	return helper.Created(c, "balasan panitia berhasil ditambahkan", updated, location)
}

// VoteHelpful godoc
//
// @Summary      Vote ulasan bermanfaat secara idempoten
// @Tags         feedback
// @Produce      json
// @Param        id   path      string  true  "BSON ObjectID feedback"
// @Success      200  {object}  model.WebResponse{data=model.Feedback}
// @Failure      400  {object}  model.ErrorResponse  "INVALID_OBJECT_ID"
// @Failure      401  {object}  model.ErrorResponse  "UNAUTHORIZED"
// @Failure      404  {object}  model.ErrorResponse  "NOT_FOUND"
// @Failure      409  {object}  model.ErrorResponse  "SELF_VOTE_FORBIDDEN, ALREADY_VOTED"
// @Security     BearerAuth
// @Router       /feedback/{id}/helpful [post]
func (s *FeedbackService) VoteHelpful(c *fiber.Ctx) error {
	actor, ok := helper.AuthUserFromFiber(c)
	if !ok {
		return helper.ErrUnauthorized("autentikasi diperlukan")
	}

	feedbackID, err := parseObjectIDParam(c, "id")
	if err != nil {
		return err
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	updated, err := s.feedbackRepo.AddHelpfulVote(ctx, feedbackID, actor.UserID)
	if err != nil {
		return mapFeedbackRepoError(err)
	}

	return helper.Success(c, "vote bermanfaat berhasil dicatat", updated)
}