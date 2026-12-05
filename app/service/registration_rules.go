package service

import (
	"net/http"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func ValidateRegistrationEligibility(eventStatus string, availableCap int, isRegistered bool) error {
	if strings.TrimSpace(eventStatus) != model.EventStatusOpen {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "EVENT_NOT_OPEN",
			Message:    "pendaftaran hanya dibuka untuk event yang berstatus open",
		}
	}

	if isRegistered {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "ALREADY_REGISTERED",
			Message:    "anda sudah terdaftar aktif pada sesi ini",
		}
	}

	if availableCap <= 0 {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "SESSION_FULL",
			Message:    "kuota sesi telah habis",
		}
	}

	return nil
}

func ValidateTicketCheckIn(status string, checkedInAt *time.Time) error {
	cleanStatus := strings.TrimSpace(status)

	if cleanStatus == model.RegistrationStatusCheckedIn || checkedInAt != nil {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "TICKET_ALREADY_CHECKED_IN",
			Message:    "tiket sudah pernah digunakan untuk check-in",
		}
	}

	if cleanStatus != model.RegistrationStatusActive {
		return &model.AppError{
			StatusCode: http.StatusBadRequest,
			Code:       "TICKET_INVALID",
			Message:    "tiket tidak aktif atau sudah dibatalkan",
		}
	}

	return nil
}

func ValidateMoveSessionEligibility(
	currentStatus string,
	fromSessionID int,
	targetSessionID int,
	targetEventStatus string,
	targetAvailableCap int,
	alreadyInTarget bool,
) error {
	if strings.TrimSpace(currentStatus) != model.RegistrationStatusActive {
		return &model.AppError{
			StatusCode: http.StatusConflict,
			Code:       "TICKET_NOT_ACTIVE",
			Message:    "hanya tiket berstatus aktif yang dapat dipindahkan sesinya",
		}
	}

	if fromSessionID == targetSessionID {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "SAME_SESSION",
			Message:    "sesi tujuan tidak boleh sama dengan sesi saat ini",
		}
	}

	return ValidateRegistrationEligibility(targetEventStatus, targetAvailableCap, alreadyInTarget)
}