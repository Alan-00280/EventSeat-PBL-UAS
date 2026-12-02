package service

import (
	"net/http"
	"strings"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

// MaxActiveSessionsPerEvent membatasi jumlah maksimal sesi aktif dalam satu event (BR-02).
const MaxActiveSessionsPerEvent = 3

// CheckScheduleOverlap memastikan rentang waktu sesi baru tidak beririsan dengan sesi lain
// pada event yang sama (BR-01). Saat pembaruan, sesi dengan ID == excludeSessionID diabaikan.
func CheckScheduleOverlap(existing []model.SessionRange, start, end time.Time, excludeSessionID int) error {
	for _, ex := range existing {
		if excludeSessionID > 0 && ex.ID == excludeSessionID {
			continue
		}
		if start.Before(ex.EndTime) && end.After(ex.StartTime) {
			return &model.AppError{
				StatusCode: http.StatusUnprocessableEntity,
				Code:       "SCHEDULE_OVERLAP",
				Message:    "jadwal sesi bertabrakan dengan sesi lain pada event ini",
			}
		}
	}
	return nil
}

// ValidateMaxActiveSessions menolak penambahan sesi baru jika jumlah sesi aktif sudah mencapai batas (BR-02).
func ValidateMaxActiveSessions(currentActiveCount int) error {
	if currentActiveCount >= MaxActiveSessionsPerEvent {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "MAX_SESSIONS_EXCEEDED",
			Message:    "maksimal 3 sesi aktif diperbolehkan dalam satu event",
		}
	}
	return nil
}

// ValidateSessionCapacity memastikan kapasitas baru bernilai positif dan tidak lebih kecil
// dari jumlah peserta yang sudah terdaftar.
func ValidateSessionCapacity(newCap, registered int) error {
	if newCap <= 0 {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "INVALID_CAPACITY",
			Message:    "kapasitas sesi harus lebih besar dari 0",
		}
	}
	if newCap < registered {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "CAPACITY_BELOW_REGISTERED",
			Message:    "kapasitas baru tidak boleh lebih kecil dari jumlah peserta yang sudah terdaftar",
		}
	}
	return nil
}

// IsEmptySessionPatch mengembalikan true jika tidak ada field perubahan sesi yang dikirim.
func IsEmptySessionPatch(req model.PatchSessionRequest) bool {
	return req.Name == nil &&
		req.StartTime == nil &&
		req.EndTime == nil &&
		req.TotalCapacity == nil
}

// ApplySessionPatch menggabungkan field PATCH ke struct Session dan menyesuaikan sisa kuota
// berdasarkan selisih kapasitas baru dengan jumlah peserta yang telah terdaftar.
func ApplySessionPatch(current model.Session, req model.PatchSessionRequest) model.Session {
	if req.Name != nil {
		current.Name = strings.TrimSpace(*req.Name)
	}
	if req.StartTime != nil {
		current.StartTime = *req.StartTime
	}
	if req.EndTime != nil {
		current.EndTime = *req.EndTime
	}
	if req.TotalCapacity != nil {
		registered := current.TotalCapacity - current.AvailableCapacity
		if registered < 0 {
			registered = 0
		}
		current.TotalCapacity = *req.TotalCapacity
		current.AvailableCapacity = *req.TotalCapacity - registered
	}
	return current
}
