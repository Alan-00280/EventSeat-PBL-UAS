package helper

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
)

func decodeBody(t *testing.T, resp *http.Response, dst any) {
	t.Helper()
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		t.Fatalf("membaca body respons: %v", err)
	}
}

func TestParamID(t *testing.T) {
	app := fiber.New()
	app.Get("/items/:id", func(c *fiber.Ctx) error {
		id, ok := ParamID(c)
		return c.JSON(fiber.Map{"id": id, "ok": ok})
	})

	cases := []struct {
		path   string
		wantOK bool
		wantID int
	}{
		{"/items/1", true, 1},
		{"/items/42", true, 42},
		{"/items/0", false, 0},
		{"/items/-3", false, 0},
		{"/items/abc", false, 0},
	}

	for _, tc := range cases {
		req := httptest.NewRequest("GET", tc.path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("request %s: %v", tc.path, err)
		}

		var body struct {
			ID int  `json:"id"`
			OK bool `json:"ok"`
		}
		decodeBody(t, resp, &body)

		if body.OK != tc.wantOK || body.ID != tc.wantID {
			t.Errorf("request %s: dapat (id=%d, ok=%v), want (id=%d, ok=%v)",
				tc.path, body.ID, body.OK, tc.wantID, tc.wantOK)
		}
	}
}

func TestParseCursorQueryFilters(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		q, err := ParseCursorQuery(c)
		if err != nil {
			return err
		}
		body := fiber.Map{
			"limit": q.Limit,
		}
		if q.UserFilter != nil {
			body["role"] = q.UserFilter.Role
		}
		if q.EventFilter != nil {
			body["status"] = q.EventFilter.Status
			body["category"] = q.EventFilter.Category
		}
		return c.JSON(body)
	})

	req := httptest.NewRequest("GET", "/?role=admin&status=open&category=seminar&limit=999", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}

	var body struct {
		Limit    int    `json:"limit"`
		Role     string `json:"role"`
		Status   string `json:"status"`
		Category string `json:"category"`
	}
	decodeBody(t, resp, &body)

	if body.Limit != 100 {
		t.Errorf("limit = %d, want 100 (dipotong dari 999)", body.Limit)
	}
	if body.Role != "admin" {
		t.Errorf("role = %q, want admin", body.Role)
	}
	if body.Status != "open" {
		t.Errorf("status = %q, want open", body.Status)
	}
	if body.Category != "seminar" {
		t.Errorf("category = %q, want seminar", body.Category)
	}
}

func TestParseCursorQueryInvalidIsActive(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		_, err := ParseCursorQuery(c)
		if err == nil {
			return c.SendStatus(fiber.StatusOK)
		}

		// Di aplikasi nyata, AppError diterjemahkan oleh ErrorHandler Fiber
		// menjadi status 400. Di test ini kita periksa jenis error-nya langsung.
		var appErr *model.AppError
		if errors.As(err, &appErr) && appErr.StatusCode == fiber.StatusBadRequest {
			return c.SendStatus(fiber.StatusBadRequest)
		}
		return c.SendStatus(fiber.StatusInternalServerError)
	})

	req := httptest.NewRequest("GET", "/?is_active=bukan-boolean", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
}

func TestParseListQueryRoleFilter(t *testing.T) {
	app := fiber.New()
	app.Get("/", func(c *fiber.Ctx) error {
		q := ParseListQuery(c)
		body := fiber.Map{
			"sort":  q.Sort,
			"order": q.Order,
		}
		if q.UserFilter != nil {
			body["role"] = q.UserFilter.Role
		}
		return c.JSON(body)
	})

	req := httptest.NewRequest("GET", "/?role=staff&sort=updated_at&order=asc", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}

	var body struct {
		Role  string `json:"role"`
		Sort  string `json:"sort"`
		Order string `json:"order"`
	}
	decodeBody(t, resp, &body)

	if body.Role != "staff" {
		t.Errorf("role = %q, want staff", body.Role)
	}
	if body.Sort != "updated_at" {
		t.Errorf("sort = %q, want updated_at", body.Sort)
	}
	if body.Order != "asc" {
		t.Errorf("order = %q, want asc", body.Order)
	}
}

// TestDummyHashValid memastikan dummyHash benar-benar hash bcrypt 60 karakter.
// Hash yang tidak valid membuat CompareHashAndPassword gagal seketika,
// sehingga perlindungan timing attack pada login tidak berjalan.
func TestDummyHashValid(t *testing.T) {
	if len(dummyHash) != 60 {
		t.Fatalf("panjang dummyHash = %d, want 60", len(dummyHash))
	}

	cost, err := bcrypt.Cost(dummyHash)
	if err != nil {
		t.Fatalf("dummyHash bukan bcrypt valid: %v", err)
	}
	if cost != bcryptCost {
		t.Fatalf("cost dummyHash = %d, want %d", cost, bcryptCost)
	}

	// Tidak boleh panic dan tidak boleh cocok dengan password sembarang.
	if VerifyPassword(string(dummyHash), "password-sembarang") {
		t.Fatal("dummyHash tidak boleh cocok dengan password sembarang")
	}
}
