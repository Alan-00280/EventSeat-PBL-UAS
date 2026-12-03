package routes

import (
	"testing"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/gofiber/fiber/v2"
)

// TestRegisterRoutes memastikan seluruh route Tahap 3 dapat didaftarkan tanpa
// panic (misalnya karena pola path kosong atau bentrok) dan muncul di daftar route.
func TestRegisterRoutes(t *testing.T) {
	app := fiber.New()

	deps := Dependencies{
		JWT:            helper.NewJWTManager("test-secret", "test-issuer", 0),
		Permissions:    helper.NewPermissionSet(nil),
		UserService:    &service.UserService{},
		EventService:   &service.EventService{},
		SessionService: &service.SessionService{},
	}

	Register(app, deps)

	want := map[string]bool{
		"GET /api/v1/users":                false,
		"GET /api/v1/users/:id":            false,
		"PATCH /api/v1/users/:id":          false,
		"DELETE /api/v1/users/:id":         false,
		"PATCH /api/v1/users/:id/role":     false,
		"GET /api/v1/events":               false,
		"GET /api/v1/events/:id":           false,
		"POST /api/v1/events":              false,
		"PUT /api/v1/events/:id":           false,
		"PATCH /api/v1/events/:id":         false,
		"DELETE /api/v1/events/:id":        false,
		"POST /api/v1/events/:id/sessions": false,
		"PATCH /api/v1/sessions/:id":       false,
		"DELETE /api/v1/sessions/:id":      false,
	}

	for _, route := range app.GetRoutes() {
		key := route.Method + " " + route.Path
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}

	for key, found := range want {
		if !found {
			t.Errorf("route %q tidak terdaftar", key)
		}
	}
}
