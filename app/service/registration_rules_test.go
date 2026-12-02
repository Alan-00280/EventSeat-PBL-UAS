package service

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func assertAppError(t *testing.T, err error, wantStatus int, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error [%d %s], got nil", wantStatus, wantCode)
	}
	var appErr *model.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected *model.AppError, got %T (%v)", err, err)
	}
	if appErr.StatusCode != wantStatus || appErr.Code != wantCode {
		t.Fatalf("got [%d %s], want [%d %s]", appErr.StatusCode, appErr.Code, wantStatus, wantCode)
	}
}

func TestValidateRegistrationEligibility(t *testing.T) {
	t.Run("sukses saat event open, kuota tersedia, dan belum terdaftar", func(t *testing.T) {
		if err := ValidateRegistrationEligibility(model.EventStatusOpen, 10, false); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("tolak jika status event bukan open", func(t *testing.T) {
		err := ValidateRegistrationEligibility(model.EventStatusDraft, 10, false)
		assertAppError(t, err, http.StatusConflict, "EVENT_NOT_OPEN")
	})

	t.Run("tolak jika peserta sudah terdaftar aktif", func(t *testing.T) {
		err := ValidateRegistrationEligibility(model.EventStatusOpen, 10, true)
		assertAppError(t, err, http.StatusConflict, "ALREADY_REGISTERED")
	})

	t.Run("tolak jika kuota sesi nol", func(t *testing.T) {
		err := ValidateRegistrationEligibility(model.EventStatusOpen, 0, false)
		assertAppError(t, err, http.StatusConflict, "SESSION_FULL")
	})
}

func TestValidateTicketCheckIn(t *testing.T) {
	t.Run("sukses jika status active dan checked_in_at nil", func(t *testing.T) {
		if err := ValidateTicketCheckIn(model.RegistrationStatusActive, nil); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("tolak 409 jika sudah check-in", func(t *testing.T) {
		now := time.Now()
		err := ValidateTicketCheckIn(model.RegistrationStatusCheckedIn, &now)
		assertAppError(t, err, http.StatusConflict, "TICKET_ALREADY_CHECKED_IN")
	})

	t.Run("tolak 400 jika tiket sudah dibatalkan", func(t *testing.T) {
		err := ValidateTicketCheckIn(model.RegistrationStatusCancelled, nil)
		assertAppError(t, err, http.StatusBadRequest, "TICKET_INVALID")
	})
}

func TestValidateMoveSessionEligibility(t *testing.T) {
	t.Run("sukses pindah sesi yang valid", func(t *testing.T) {
		err := ValidateMoveSessionEligibility(model.RegistrationStatusActive, 1, 2, model.EventStatusOpen, 5, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("tolak pindah ke sesi yang sama", func(t *testing.T) {
		err := ValidateMoveSessionEligibility(model.RegistrationStatusActive, 2, 2, model.EventStatusOpen, 5, false)
		assertAppError(t, err, http.StatusUnprocessableEntity, "SAME_SESSION")
	})

	t.Run("tolak jika tiket sudah dibatalkan", func(t *testing.T) {
		err := ValidateMoveSessionEligibility(model.RegistrationStatusCancelled, 1, 2, model.EventStatusOpen, 5, false)
		assertAppError(t, err, http.StatusConflict, "TICKET_NOT_ACTIVE")
	})
}