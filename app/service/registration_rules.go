package service

import (
	"net/http"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
)

func ValidateRegistrationEligibility(eventStatus string, availableCap int, isRegistered bool) error {
	if strings.TrimSpace(eventStatus) != model.EventStatusOpen {
		return helper.NewAppError(
			http.StatusConflict,
			"EVENT_NOT_OPEN",
			"pendaftaran hanya dibuka untuk event yang berstatus open",
			nil,
		)
	}

	if isRegistered {
		return helper.NewAppError(
			http.StatusConflict,
			"ALREADY_REGISTERED",
			"anda sudah terdaftar aktif pada sesi ini",
			nil,
		)
	}

	if availableCap <= 0 {
		return helper.NewAppError(
			http.StatusConflict,
			"SESSION_FULL",
			"kuota sesi telah habis",
			nil,
		)
	}

	return nil
}

func ValidateTicketCheckIn(status string, checkedInAt *time.Time) error {
	cleanStatus := strings.TrimSpace(status)

	if cleanStatus == model.RegistrationStatusCheckedIn || checkedInAt != nil {
		return helper.NewAppError(
			http.StatusConflict,
			"TICKET_ALREADY_CHECKED_IN",
			"tiket sudah pernah digunakan untuk check-in",
			nil,
		)
	}

	if cleanStatus != model.RegistrationStatusActive {
		return helper.NewAppError(
			http.StatusBadRequest,
			"TICKET_INVALID",
			"tiket tidak aktif atau sudah dibatalkan",
			nil,
		)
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
		return helper.NewAppError(
			http.StatusConflict,
			"TICKET_NOT_ACTIVE",
			"hanya tiket berstatus aktif yang dapat dipindahkan sesinya",
			nil,
		)
	}

	if fromSessionID == targetSessionID {
		return helper.NewAppError(
			http.StatusUnprocessableEntity,
			"SAME_SESSION",
			"sesi tujuan tidak boleh sama dengan sesi saat ini",
			nil,
		)
	}

	return ValidateRegistrationEligibility(targetEventStatus, targetAvailableCap, alreadyInTarget)
}