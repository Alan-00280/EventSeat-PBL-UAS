package service

import (
	"strings"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func TestBuildNotificationMessage(t *testing.T) {
	start := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	movedFrom := 5

	validUser := model.User{
		ID:       7,
		Username: "budi_santoso",
		Email:    "budi@example.com",
		IsActive: true,
	}

	tests := []struct {
		name        string
		eventType   string
		payload     model.RegistrationOutboxPayload
		user        model.User
		wantErr     bool
		wantSubject string
		wantBodySub []string
	}{
		{
			name:      "ticket.send pendaftaran baru",
			eventType: model.OutboxEventTicketSend,
			payload: model.RegistrationOutboxPayload{
				RegistrationID: 10,
				UserID:         7,
				SessionID:      2,
				SessionName:    "Sesi Pagi",
				EventTitle:     "Workshop Go Fiber",
				EventVenue:     "Aula Fakultas",
				StartTime:      &start,
				TicketCode:     "TCK-A1B2C3D4",
			},
			user:        validUser,
			wantSubject: "[EventSeat] E-Tiket Anda: Workshop Go Fiber",
			wantBodySub: []string{"budi_santoso", "Workshop Go Fiber", "Sesi Pagi", "TCK-A1B2C3D4", "10 Dec 2026 09:00 UTC"},
		},
		{
			name:      "ticket.send hasil pindah sesi",
			eventType: model.OutboxEventTicketSend,
			payload: model.RegistrationOutboxPayload{
				RegistrationID: 10,
				UserID:         7,
				SessionID:      6,
				SessionName:    "Sesi Siang",
				EventTitle:     "Workshop Go Fiber",
				EventVenue:     "Aula Fakultas",
				StartTime:      &start,
				TicketCode:     "TCK-A1B2C3D4",
				MovedFrom:      &movedFrom,
			},
			user:        validUser,
			wantSubject: "[EventSeat] Pembaruan E-Tiket (Pindah Sesi): Workshop Go Fiber",
			wantBodySub: []string{"Pindah dari sesi #5", "Sesi Siang", "TCK-A1B2C3D4"},
		},
		{
			name:      "reminder.h1",
			eventType: model.OutboxEventReminderH1,
			payload: model.RegistrationOutboxPayload{
				RegistrationID: 10,
				UserID:         7,
				SessionID:      2,
				SessionName:    "Sesi Pagi",
				EventTitle:     "Seminar Nasional",
				EventVenue:     "Auditorium",
				StartTime:      &start,
				TicketCode:     "TCK-REMIND01",
			},
			user:        validUser,
			wantSubject: "[EventSeat] Pengingat H-1 Acara: Seminar Nasional",
			wantBodySub: []string{"dimulai besok", "TCK-REMIND01"},
		},
		{
			name:      "registration.cancelled memakai fallback email payload",
			eventType: model.OutboxEventRegistrationCancelled,
			payload: model.RegistrationOutboxPayload{
				RegistrationID: 10,
				UserID:         7,
				Username:       "budi_payload",
				Email:          "fallback@example.com",
				SessionID:      2,
				SessionName:    "Sesi Pagi",
				EventTitle:     "Seminar Nasional",
				TicketCode:     "TCK-CANCEL01",
			},
			user:        model.User{ID: 7},
			wantSubject: "[EventSeat] Konfirmasi Pembatalan Tiket: Seminar Nasional",
			wantBodySub: []string{"budi_payload", "dibatalkan", "TCK-CANCEL01"},
		},
		{
			name:      "event type tidak dikenal ditolak",
			eventType: "unknown.event",
			payload:   model.RegistrationOutboxPayload{UserID: 7},
			user:      validUser,
			wantErr:   true,
		},
		{
			name:      "email kosong di user dan payload ditolak",
			eventType: model.OutboxEventTicketSend,
			payload:   model.RegistrationOutboxPayload{UserID: 7},
			user:      model.User{ID: 7, Username: "tanpa_email"},
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := BuildNotificationMessage(tt.eventType, tt.payload, tt.user)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if msg.Channel != "email" {
				t.Errorf("Channel = %q, want email", msg.Channel)
			}
			if msg.Subject != tt.wantSubject {
				t.Errorf("Subject = %q, want %q", msg.Subject, tt.wantSubject)
			}
			for _, sub := range tt.wantBodySub {
				if !strings.Contains(msg.Body, sub) {
					t.Errorf("Body %q does not contain %q", msg.Body, sub)
				}
			}
		})
	}
}

func TestShouldSendReminder(t *testing.T) {
	tests := []struct {
		name             string
		regStatus        string
		regSessionID     int
		payloadSessionID int
		want             bool
	}{
		{name: "active dan session cocok", regStatus: model.RegistrationStatusActive, regSessionID: 3, payloadSessionID: 3, want: true},
		{name: "sudah cancelled", regStatus: model.RegistrationStatusCancelled, regSessionID: 3, payloadSessionID: 3, want: false},
		{name: "sudah checked_in", regStatus: model.RegistrationStatusCheckedIn, regSessionID: 3, payloadSessionID: 3, want: false},
		{name: "sudah pindah sesi", regStatus: model.RegistrationStatusActive, regSessionID: 4, payloadSessionID: 3, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ShouldSendReminder(tt.regStatus, tt.regSessionID, tt.payloadSessionID); got != tt.want {
				t.Errorf("ShouldSendReminder(%q, %d, %d) = %v, want %v",
					tt.regStatus, tt.regSessionID, tt.payloadSessionID, got, tt.want)
			}
		})
	}
}
