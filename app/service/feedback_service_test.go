package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
)

var _ repository.FeedbackRepository = (*fakeFeedbackRepo)(nil)

type fakeFeedbackRepo struct {
	repository.FeedbackRepository
	mu        sync.Mutex
	nextSeq   int
	feedbacks map[string]model.Feedback
	stats     model.FeedbackStatsResponse
}

func newFakeFeedbackRepo(seed ...model.Feedback) *fakeFeedbackRepo {
	m := make(map[string]model.Feedback, len(seed))
	for _, fb := range seed {
		m[fb.ID] = fb
	}
	return &fakeFeedbackRepo{
		nextSeq:   1,
		feedbacks: m,
		stats: model.FeedbackStatsResponse{
			Summary: []model.FeedbackStatsSummary{
				{EventID: 1, AvgRating: 4.5, TotalReviews: 2},
			},
			RatingBreakdown: []model.RatingBreakdownItem{
				{Rating: 5, Count: 1},
				{Rating: 4, Count: 1},
			},
			TopTags: []model.TopTagItem{
				{Tag: "bagus", Count: 2},
			},
		},
	}
}

func (f *fakeFeedbackRepo) Create(_ context.Context, fb model.Feedback) (model.Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, existing := range f.feedbacks {
		if existing.SessionID == fb.SessionID && existing.UserID == fb.UserID {
			return model.Feedback{}, repository.ErrDuplicate
		}
	}
	oid := fmt.Sprintf("6739b2f1e2b0231456a7%04x", f.nextSeq)
	f.nextSeq++
	fb.ID = oid
	fb.CreatedAt = time.Now().UTC()
	fb.UpdatedAt = fb.CreatedAt
	fb.VotedUserIDs = []int{}
	fb.Replies = []model.FeedbackReply{}
	f.feedbacks[oid] = fb
	return fb, nil
}

func (f *fakeFeedbackRepo) FindByID(_ context.Context, id string) (model.Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fb, ok := f.feedbacks[id]
	if !ok {
		return model.Feedback{}, repository.ErrNotFound
	}
	return fb, nil
}

func (f *fakeFeedbackRepo) AddReply(_ context.Context, id string, reply model.FeedbackReply) (model.Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fb, ok := f.feedbacks[id]
	if !ok {
		return model.Feedback{}, repository.ErrNotFound
	}
	if len(fb.Replies) >= repository.MaxRepliesPerFeedback {
		return model.Feedback{}, repository.ErrReplyLimitReached
	}
	reply.ReplyID = fmt.Sprintf("6739b3a0e2b0231456a7%04x", len(fb.Replies)+1)
	reply.CreatedAt = time.Now().UTC()
	fb.Replies = append(fb.Replies, reply)
	f.feedbacks[id] = fb
	return fb, nil
}

func (f *fakeFeedbackRepo) AddHelpfulVote(_ context.Context, id string, voterUserID int) (model.Feedback, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fb, ok := f.feedbacks[id]
	if !ok {
		return model.Feedback{}, repository.ErrNotFound
	}
	if fb.UserID == voterUserID {
		return model.Feedback{}, repository.ErrSelfVoteForbidden
	}
	for _, v := range fb.VotedUserIDs {
		if v == voterUserID {
			return model.Feedback{}, repository.ErrAlreadyVoted
		}
	}
	fb.VotedUserIDs = append(fb.VotedUserIDs, voterUserID)
	fb.HelpfulVotes++
	f.feedbacks[id] = fb
	return fb, nil
}

func (f *fakeFeedbackRepo) GetStats(_ context.Context, _ *int) (model.FeedbackStatsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.stats, nil
}

func setupFeedbackTestApp(t *testing.T, fbRepo *fakeFeedbackRepo, regRepo *fakeRegistrationRepo) (*fiber.App, *helper.JWTManager) {
	t.Helper()
	jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
	perms := newPhase4TestPermissions()
	svc := service.NewFeedbackService(fbRepo, regRepo, perms, newTestValidator(t))

	app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtMgr)

	api.Post("/sessions/:id/feedback", requireAuth, middleware.RequireJSON, svc.Create)
	feedback := api.Group("/feedback")
	feedback.Get("/stats", svc.GetStats)
	feedback.Post("/:id/replies", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermFeedbackReply), svc.AddReply)
	feedback.Post("/:id/helpful", requireAuth, svc.VoteHelpful)

	return app, jwtMgr
}

func TestFeedbackServiceEndpoints(t *testing.T) {
	t.Run("POST /sessions/:id/feedback menolak 403 jika belum checked_in dan sukses 201 jika checked_in", func(t *testing.T) {
		fbRepo := newFakeFeedbackRepo()
		regRepo := newFakeRegistrationRepo()
		// User 2 masih berstatus active (belum check-in) pada sesi 1
		regRepo.bySessionUser[[2]int{1, 2}] = model.Registration{
			ID: 1, UserID: 2, SessionID: 1, Status: model.RegistrationStatusActive,
		}
		// User 3 sudah checked_in pada sesi 1
		regRepo.bySessionUser[[2]int{1, 3}] = model.Registration{
			ID: 2, UserID: 3, SessionID: 1, Status: model.RegistrationStatusCheckedIn,
		}
		regRepo.details[2] = model.RegistrationDetail{
			Registration: regRepo.bySessionUser[[2]int{1, 3}],
			EventID:      10,
		}

		app, jwtMgr := setupFeedbackTestApp(t, fbRepo, regRepo)

		// User 4 (tidak terdaftar) -> 403 NOT_CHECKED_IN
		respNotReg := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/1/feedback", mustToken(t, jwtMgr, 4, helper.RoleUser), `{"rating":5,"comment":"Bagus"}`)
		defer respNotReg.Body.Close()
		if respNotReg.StatusCode != http.StatusForbidden {
			t.Fatalf("status not registered = %d, want 403", respNotReg.StatusCode)
		}

		// User 2 (active, belum check-in) -> 403 NOT_CHECKED_IN
		respActive := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/1/feedback", mustToken(t, jwtMgr, 2, helper.RoleUser), `{"rating":5,"comment":"Bagus"}`)
		defer respActive.Body.Close()
		if respActive.StatusCode != http.StatusForbidden {
			t.Fatalf("status not checked_in = %d, want 403", respActive.StatusCode)
		}

		// User 3 (checked_in) -> 201 Created
		respOK := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/1/feedback", mustToken(t, jwtMgr, 3, helper.RoleUser), `{"rating":5,"comment":"Sangat informatif","tags":["Informatif"]}`)
		defer respOK.Body.Close()
		if respOK.StatusCode != http.StatusCreated {
			t.Fatalf("status checked_in = %d, want 201", respOK.StatusCode)
		}
	})

	t.Run("POST /feedback/:id/replies menolak 409 REPLY_LIMIT_REACHED saat 50 balasan", func(t *testing.T) {
		oid := "6739b2f1e2b0231456a7bc99"
		replies := make([]model.FeedbackReply, repository.MaxRepliesPerFeedback)
		fbRepo := newFakeFeedbackRepo(model.Feedback{
			ID:      oid,
			UserID:  3,
			Rating:  5,
			Comment: "Mantap",
			Replies: replies,
		})
		app, jwtMgr := setupFeedbackTestApp(t, fbRepo, newFakeRegistrationRepo())
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/feedback/"+oid+"/replies", staffToken, `{"message":"Balasan ke-51"}`)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("status reply limit = %d, want 409", resp.StatusCode)
		}
		var errResp model.ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
			t.Fatalf("decode error gagal: %v", err)
		}
		if errResp.Code != "REPLY_LIMIT_REACHED" {
			t.Fatalf("error code = %q, want REPLY_LIMIT_REACHED", errResp.Code)
		}
	})

	t.Run("POST /feedback/:id/helpful idempoten dan tolak self-vote", func(t *testing.T) {
		oid := "6739b2f1e2b0231456a7bc98"
		fbRepo := newFakeFeedbackRepo(model.Feedback{
			ID:           oid,
			UserID:       3,
			Rating:       5,
			Comment:      "Mantap",
			VotedUserIDs: []int{},
		})
		app, jwtMgr := setupFeedbackTestApp(t, fbRepo, newFakeRegistrationRepo())

		// Self-vote (user 3) -> 409 SELF_VOTE_FORBIDDEN
		respSelf := doJSONRequest(t, app, http.MethodPost, "/api/v1/feedback/"+oid+"/helpful", mustToken(t, jwtMgr, 3, helper.RoleUser), "")
		defer respSelf.Body.Close()
		if respSelf.StatusCode != http.StatusConflict {
			t.Fatalf("status self-vote = %d, want 409", respSelf.StatusCode)
		}

		// Vote pertama (user 4) -> 200 OK
		user4Token := mustToken(t, jwtMgr, 4, helper.RoleUser)
		resp1 := doJSONRequest(t, app, http.MethodPost, "/api/v1/feedback/"+oid+"/helpful", user4Token, "")
		defer resp1.Body.Close()
		if resp1.StatusCode != http.StatusOK {
			t.Fatalf("status vote 1 = %d, want 200", resp1.StatusCode)
		}

		// Vote kedua (user 4) -> 409 ALREADY_VOTED
		resp2 := doJSONRequest(t, app, http.MethodPost, "/api/v1/feedback/"+oid+"/helpful", user4Token, "")
		defer resp2.Body.Close()
		if resp2.StatusCode != http.StatusConflict {
			t.Fatalf("status vote 2 = %d, want 409", resp2.StatusCode)
		}
	})

	t.Run("GET /feedback/stats mengembalikan 200 OK", func(t *testing.T) {
		fbRepo := newFakeFeedbackRepo()
		app, _ := setupFeedbackTestApp(t, fbRepo, newFakeRegistrationRepo())

		resp := doJSONRequest(t, app, http.MethodGet, "/api/v1/feedback/stats?event_id=1", "", "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status stats = %d, want 200", resp.StatusCode)
		}
	})
}
