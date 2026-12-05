package service

import (
	"net/http"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

const MaxFeedbackReplies = 50

func ValidateFeedbackInput(rating int, comment string) error {
	trimmed := strings.TrimSpace(comment)
	if rating < 1 || rating > 5 || trimmed == "" || len([]rune(trimmed)) > 1000 {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "VALIDATION_ERROR",
			Message:    "rating harus bernilai 1 hingga 5 dan komentar wajib diisi (maksimal 1000 karakter)",
		}
	}
	return nil
}

func ValidateReplyLimit(currentRepliesCount int) error {
	if currentRepliesCount >= MaxFeedbackReplies {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "REPLY_LIMIT_REACHED",
			Message:    "batas maksimal 50 balasan panitia pada ulasan ini telah tercapai",
		}
	}
	return nil
}

func ValidateHelpfulVote(authorID, voterID int, existingVoters []int) error {
	if authorID == voterID {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "SELF_VOTE_FORBIDDEN",
			Message:    "tidak dapat memberikan vote pada feedback sendiri",
		}
	}

	for _, id := range existingVoters {
		if id == voterID {
			return &model.AppError{
				StatusCode: http.StatusConflict,
				Code:       "ALREADY_VOTED",
				Message:    "anda sudah memberikan vote bermanfaat pada ulasan ini",
			}
		}
	}

	return nil
}
