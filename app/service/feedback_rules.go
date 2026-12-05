package service

import (
	"net/http"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
)

const MaxFeedbackReplies = 50

func ValidateFeedbackInput(rating int, comment string) error {
	trimmed := strings.TrimSpace(comment)
	if rating < 1 || rating > 5 || trimmed == "" || len([]rune(trimmed)) > 1000 {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"VALIDATION_ERROR",
			"rating harus bernilai 1 hingga 5 dan komentar wajib diisi (maksimal 1000 karakter)",
			nil,
		)
	}
	return nil
}

func ValidateReplyLimit(currentRepliesCount int) error {
	if currentRepliesCount >= MaxFeedbackReplies {
		return helper.NewAppError(
			http.StatusConflict,
			"REPLY_LIMIT_REACHED",
			"batas maksimal 50 balasan panitia pada ulasan ini telah tercapai",
			nil,
		)
	}
	return nil
}

func ValidateHelpfulVote(authorID, voterID int, existingVoters []int) error {
	if authorID == voterID {
		return helper.NewAppError(
			http.StatusConflict,
			"SELF_VOTE_FORBIDDEN",
			"tidak dapat memberikan vote pada feedback sendiri",
			nil,
		)
	}

	for _, id := range existingVoters {
		if id == voterID {
			return helper.NewAppError(
				http.StatusConflict,
				"ALREADY_VOTED",
				"anda sudah memberikan vote bermanfaat pada ulasan ini",
				nil,
			)
		}
	}

	return nil
}