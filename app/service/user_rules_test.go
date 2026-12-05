package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func TestCountTotalPages(t *testing.T) {
	cases := []struct {
		total int
		limit int
		want  int
	}{
		{0, 10, 0},
		{1, 10, 1},
		{10, 10, 1},
		{11, 10, 2},
		{137, 20, 7},
		{10, 0, 0},
	}

	for _, tc := range cases {
		if got := CountTotalPages(tc.total, tc.limit); got != tc.want {
			t.Errorf("CountTotalPages(%d, %d) = %d, want %d", tc.total, tc.limit, got, tc.want)
		}
	}
}

func TestApplyAndEmptyUserPatch(t *testing.T) {
	if !IsEmptyUserPatch(model.PatchUserRequest{}) {
		t.Error("PatchUserRequest kosong seharusnya mengembalikan true")
	}

	initial := model.User{
		ID:       1,
		Username: "raka",
		Email:    "raka@mail.com",
		IsActive: true,
	}

	inactive := false
	username := "  raka_dev  "
	result := ApplyUserPatch(initial, model.PatchUserRequest{
		Username: &username,
		IsActive: &inactive,
	})

	if result.IsActive {
		t.Error("is_active seharusnya berubah menjadi false")
	}
	if result.Username != "raka_dev" {
		t.Errorf("username = %q, want %q", result.Username, "raka_dev")
	}
	if result.Email != "raka@mail.com" {
		t.Error("field email yang tidak dikirim seharusnya tidak berubah")
	}
}

func TestGuardSelfRoleChangeAndDelete(t *testing.T) {
	if err := GuardSelfRoleChange(1, 2); err != nil {
		t.Errorf("mengubah role user lain seharusnya diizinkan, dapat %v", err)
	}
	errRole := GuardSelfRoleChange(1, 1)
	var appErrRole *model.AppError
	if !errors.As(errRole, &appErrRole) || appErrRole.StatusCode != http.StatusUnprocessableEntity || appErrRole.Code != "SELF_ROLE_CHANGE_FORBIDDEN" {
		t.Errorf("GuardSelfRoleChange(1, 1) seharusnya 422 SELF_ROLE_CHANGE_FORBIDDEN, dapat %v", errRole)
	}

	if err := GuardSelfDelete(1, 2); err != nil {
		t.Errorf("menghapus user lain seharusnya diizinkan, dapat %v", err)
	}
	errDel := GuardSelfDelete(1, 1)
	var appErrDel *model.AppError
	if !errors.As(errDel, &appErrDel) || appErrDel.StatusCode != http.StatusForbidden {
		t.Errorf("GuardSelfDelete(1, 1) seharusnya 403 FORBIDDEN, dapat %v", errDel)
	}
}
