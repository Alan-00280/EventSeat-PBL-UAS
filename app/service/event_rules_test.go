package service

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func TestValidateEventDates(t *testing.T) {
	t1 := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		start   time.Time
		end     time.Time
		wantErr bool
	}{
		{name: "rentang waktu valid", start: t1, end: t2, wantErr: false},
		{name: "waktu sama persis ditolak", start: t1, end: t1, wantErr: true},
		{name: "waktu selesai lebih awal ditolak", start: t2, end: t1, wantErr: true},
		{name: "waktu mulai kosong ditolak", start: time.Time{}, end: t2, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEventDates(tt.start, tt.end)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateEventDates() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				var appErr *model.AppError
				if !errors.As(err, &appErr) {
					t.Fatalf("error harus *model.AppError, dapat %T", err)
				}
				if appErr.StatusCode != http.StatusUnprocessableEntity || appErr.Code != "INVALID_DATE_RANGE" {
					t.Errorf("got (%d, %s), want (422, INVALID_DATE_RANGE)", appErr.StatusCode, appErr.Code)
				}
			}
		})
	}
}

func TestCanTransitionEventStatus(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want bool
	}{
		{name: "draft ke open", from: "draft", to: "open", want: true},
		{name: "open ke closed", from: "open", to: "closed", want: true},
		{name: "open ke cancelled", from: "open", to: "cancelled", want: true},
		{name: "closed ke open ditolak", from: "closed", to: "open", want: false},
		{name: "cancelled ke open ditolak", from: "cancelled", to: "open", want: false},
		{name: "status sama tetap valid", from: "open", to: "open", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanTransitionEventStatus(tt.from, tt.to); got != tt.want {
				t.Errorf("CanTransitionEventStatus(%q, %q) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

func TestApplyAndEmptyEventPatch(t *testing.T) {
	if !IsEmptyEventPatch(model.PatchEventRequest{}) {
		t.Error("PatchEventRequest kosong seharusnya mengembalikan true")
	}

	title := "  Workshop Go Fiber  "
	status := "open"
	req := model.PatchEventRequest{
		Title:  &title,
		Status: &status,
	}
	if IsEmptyEventPatch(req) {
		t.Error("PatchEventRequest dengan field terisi seharusnya mengembalikan false")
	}

	initial := model.Event{
		ID:       1,
		Title:    "Judul Lama",
		Venue:    "Aula Gedung A",
		Category: "workshop",
		Status:   "draft",
	}

	updated := ApplyEventPatch(initial, req)
	if updated.Title != "Workshop Go Fiber" || updated.Status != "open" {
		t.Errorf("hasil patch tidak sesuai: %+v", updated)
	}
	if updated.Venue != "Aula Gedung A" {
		t.Errorf("field yang tidak dikirim seharusnya tidak berubah, dapat %q", updated.Venue)
	}
}
