package service

import (
	"net/http"
	"strings"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

// ApplyUserPatch menggabungkan field PATCH user yang dikirim ke struct User saat ini.
func ApplyUserPatch(current model.User, req model.PatchUserRequest) model.User {
	if req.Username != nil {
		current.Username = strings.TrimSpace(*req.Username)
	}
	if req.Email != nil {
		current.Email = strings.TrimSpace(*req.Email)
	}
	if req.IsActive != nil {
		current.IsActive = *req.IsActive
	}
	return current
}

// IsEmptyUserPatch mengembalikan true jika body PATCH user tidak menyertakan field apa pun.
func IsEmptyUserPatch(req model.PatchUserRequest) bool {
	return req.Username == nil && req.Email == nil && req.IsActive == nil
}

// CountTotalPages menghitung total halaman pagination dengan pembulatan ke atas tanpa float.
func CountTotalPages(total, limit int) int {
	if limit <= 0 || total <= 0 {
		return 0
	}
	return (total + limit - 1) / limit
}

// GuardSelfRoleChange mencegah admin mengubah atau menurunkan role akunnya sendiri (BR-06).
func GuardSelfRoleChange(actorID, targetID int) error {
	if actorID >= 1 && actorID == targetID {
		return &model.AppError{
			StatusCode: http.StatusUnprocessableEntity,
			Code:       "SELF_ROLE_CHANGE_FORBIDDEN",
			Message:    "tidak diperbolehkan mengubah role akun sendiri",
		}
	}
	return nil
}

// GuardSelfDelete mencegah admin menghapus akun miliknya sendiri (BR-06).
func GuardSelfDelete(actorID, targetID int) error {
	if actorID >= 1 && actorID == targetID {
		return &model.AppError{
			StatusCode: http.StatusForbidden,
			Code:       "FORBIDDEN",
			Message:    "tidak diperbolehkan menghapus akun sendiri",
		}
	}
	return nil
}
