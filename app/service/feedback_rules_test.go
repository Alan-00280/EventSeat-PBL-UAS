package service

import (
	"net/http"
	"strings"
	"testing"
)

func TestValidateFeedbackInput(t *testing.T) {
	t.Run("valid rating dan komentar pada nilai batas", func(t *testing.T) {
		if err := ValidateFeedbackInput(1, "Ok"); err != nil {
			t.Fatalf("unexpected error pada rating batas bawah 1: %v", err)
		}
		exactMax := strings.Repeat("a", 1000)
		if err := ValidateFeedbackInput(5, exactMax); err != nil {
			t.Fatalf("unexpected error pada komentar tepat 1000 karakter: %v", err)
		}
	})

	t.Run("tolak rating di luar rentang 1-5", func(t *testing.T) {
		assertAppError(t, ValidateFeedbackInput(0, "Bagus"), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		assertAppError(t, ValidateFeedbackInput(6, "Bagus"), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	})

	t.Run("tolak komentar kosong atau lebih dari 1000 karakter", func(t *testing.T) {
		assertAppError(t, ValidateFeedbackInput(4, "   "), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		tooLong := strings.Repeat("a", 1001)
		assertAppError(t, ValidateFeedbackInput(4, tooLong), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	})
}

func TestValidateReplyLimit(t *testing.T) {
	t.Run("masih di bawah batas 50 balasan", func(t *testing.T) {
		if err := ValidateReplyLimit(49); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("tolak jika sudah mencapai 50 balasan", func(t *testing.T) {
		assertAppError(t, ValidateReplyLimit(50), http.StatusConflict, "REPLY_LIMIT_REACHED")
	})
}

func TestValidateHelpfulVote(t *testing.T) {
	t.Run("sukses vote ulasan orang lain yang belum pernah di-vote", func(t *testing.T) {
		if err := ValidateHelpfulVote(10, 25, []int{3, 7}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("tolak self-vote", func(t *testing.T) {
		assertAppError(t, ValidateHelpfulVote(10, 10, []int{}), http.StatusConflict, "SELF_VOTE_FORBIDDEN")
	})

	t.Run("tolak vote ganda dari voter yang sama", func(t *testing.T) {
		assertAppError(t, ValidateHelpfulVote(10, 25, []int{3, 25}), http.StatusConflict, "ALREADY_VOTED")
	})
}