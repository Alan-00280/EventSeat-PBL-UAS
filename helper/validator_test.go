package helper

import (
	"testing"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func newTestValidator() *AppValidator {
	return NewValidator(&PasswordCommonSet{PasswordSet: map[string]struct{}{}})
}

// TestPatchDTOValidation memastikan DTO PATCH dapat divalidasi tanpa panic.
// Struct dengan tag yang tidak terdaftar (misalnya omitnil) akan membuat
// validator panic saat request PATCH pertama kali masuk.
func TestPatchDTOValidation(t *testing.T) {
	v := newTestValidator()

	t.Run("patch user kosong", func(t *testing.T) {
		if errs := ValidateStruct(model.PatchUserRequest{}, *v); errs != nil {
			t.Fatalf("patch kosong seharusnya lolos validasi, dapat: %v", errs)
		}
	})

	t.Run("patch user username terlalu pendek", func(t *testing.T) {
		short := "ab"
		errs := ValidateStruct(model.PatchUserRequest{Username: &short}, *v)
		if errs == nil {
			t.Fatal("username 2 karakter seharusnya ditolak")
		}
	})

	t.Run("patch user username dengan titik dan underscore", func(t *testing.T) {
		valid := "raka.putra_01"
		if errs := ValidateStruct(model.PatchUserRequest{Username: &valid}, *v); errs != nil {
			t.Fatalf("username dengan titik/underscore seharusnya valid, dapat: %v", errs)
		}
	})

	t.Run("patch user username dengan tanda hubung", func(t *testing.T) {
		invalid := "raka-putra"
		if errs := ValidateStruct(model.PatchUserRequest{Username: &invalid}, *v); errs == nil {
			t.Fatal("username dengan tanda hubung seharusnya ditolak")
		}
	})

	t.Run("patch event kosong", func(t *testing.T) {
		if errs := ValidateStruct(model.PatchEventRequest{}, *v); errs != nil {
			t.Fatalf("patch kosong seharusnya lolos validasi, dapat: %v", errs)
		}
	})

	t.Run("patch session dengan version", func(t *testing.T) {
		if errs := ValidateStruct(model.PatchSessionRequest{Version: 1}, *v); errs != nil {
			t.Fatalf("version 1 seharusnya valid, dapat: %v", errs)
		}
	})

	t.Run("patch session tanpa version", func(t *testing.T) {
		if errs := ValidateStruct(model.PatchSessionRequest{}, *v); errs == nil {
			t.Fatal("version wajib diisi pada PATCH session")
		}
	})
}
