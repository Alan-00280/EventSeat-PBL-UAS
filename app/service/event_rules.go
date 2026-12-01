package service

import (
	"net/http"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

// ValidateEventDates memvalidasi bahwa waktu selesai harus lebih besar dari waktu mulai.
func ValidateEventDates(start, end time.Time) error {
	if start.IsZero() || end.IsZero() || !end.After(start) {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "INVALID_DATE_RANGE",
			Message:    "waktu selesai harus lebih lambat dari waktu mulai",
		}
	}
	return nil
}

// IsValidEventStatus memeriksa apakah status event termasuk nilai yang diizinkan.
func IsValidEventStatus(status string) bool {
	switch strings.TrimSpace(status) {
	case model.EventStatusDraft,
		model.EventStatusOpen,
		model.EventStatusClosed,
		model.EventStatusCancelled:
		return true
	default:
		return false
	}
}

// IsValidEventCategory memeriksa apakah kategori event termasuk nilai yang diizinkan.
func IsValidEventCategory(category string) bool {
	switch strings.TrimSpace(category) {
	case model.EventCategorySeminar,
		model.EventCategoryWorkshop,
		model.EventCategoryKompetisi:
		return true
	default:
		return false
	}
}

// CanTransitionEventStatus memeriksa apakah transisi status event valid sesuai siklus hidup event:
// draft -> open/cancelled, open -> closed/cancelled, closed -> cancelled.
func CanTransitionEventStatus(from, to string) bool {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)

	if from == to {
		return IsValidEventStatus(to)
	}

	switch from {
	case model.EventStatusDraft:
		return to == model.EventStatusOpen || to == model.EventStatusCancelled
	case model.EventStatusOpen:
		return to == model.EventStatusClosed || to == model.EventStatusCancelled
	case model.EventStatusClosed:
		return to == model.EventStatusCancelled
	default:
		return false
	}
}

// IsEmptyEventPatch mengembalikan true jika tidak ada satu pun field patch yang dikirim.
func IsEmptyEventPatch(req model.PatchEventRequest) bool {
	return req.Title == nil &&
		req.Description == nil &&
		req.Venue == nil &&
		req.Category == nil &&
		req.Status == nil
}

// ApplyEventPatch menggabungkan nilai PATCH yang dikirim ke struct Event saat ini.
func ApplyEventPatch(current model.Event, req model.PatchEventRequest) model.Event {
	if req.Title != nil {
		current.Title = strings.TrimSpace(*req.Title)
	}
	if req.Description != nil {
		current.Description = strings.TrimSpace(*req.Description)
	}
	if req.Venue != nil {
		current.Venue = strings.TrimSpace(*req.Venue)
	}
	if req.Category != nil {
		current.Category = strings.TrimSpace(*req.Category)
	}
	if req.Status != nil {
		current.Status = strings.TrimSpace(*req.Status)
	}
	return current
}
