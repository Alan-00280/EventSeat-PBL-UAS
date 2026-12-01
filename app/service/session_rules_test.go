package service

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("gagal parse waktu %q: %v", value, err)
	}
	return parsed
}

func TestCheckScheduleOverlap(t *testing.T) {
	existing := []model.SessionRange{
		{
			ID:        1,
			StartTime: mustParseTime(t, "2026-12-10T09:00:00Z"),
			EndTime:   mustParseTime(t, "2026-12-10T11:00:00Z"),
		},
		{
			ID:        2,
			StartTime: mustParseTime(t, "2026-12-10T13:00:00Z"),
			EndTime:   mustParseTime(t, "2026-12-10T15:00:00Z"),
		},
	}

	tests := []struct {
		name      string
		start     string
		end       string
		excludeID int
		wantErr   bool
	}{
		{
			name:      "jadwal sebelum sesi pertama (tidak bentrok)",
			start:     "2026-12-10T07:00:00Z",
			end:       "2026-12-10T08:30:00Z",
			excludeID: 0,
			wantErr:   false,
		},
		{
			name:      "tepat bersinggungan di batas akhir (09:00-11:00 lalu 11:00-12:30)",
			start:     "2026-12-10T11:00:00Z",
			end:       "2026-12-10T12:30:00Z",
			excludeID: 0,
			wantErr:   false,
		},
		{
			name:      "beririsan di awal sesi pertama",
			start:     "2026-12-10T08:30:00Z",
			end:       "2026-12-10T09:30:00Z",
			excludeID: 0,
			wantErr:   true,
		},
		{
			name:      "berada di dalam rentang sesi kedua",
			start:     "2026-12-10T13:30:00Z",
			end:       "2026-12-10T14:30:00Z",
			excludeID: 0,
			wantErr:   true,
		},
		{
			name:      "mencakup seluruh rentang sesi pertama",
			start:     "2026-12-10T08:00:00Z",
			end:       "2026-12-10T12:00:00Z",
			excludeID: 0,
			wantErr:   true,
		},
		{
			name:      "update sesi ID 1 sendiri tidak dianggap bentrok dengan dirinya sendiri",
			start:     "2026-12-10T09:30:00Z",
			end:       "2026-12-10T11:30:00Z",
			excludeID: 1,
			wantErr:   false,
		},
		{
			name:      "update sesi ID 1 tetapi bergeser menabrak sesi ID 2",
			start:     "2026-12-10T12:30:00Z",
			end:       "2026-12-10T13:30:00Z",
			excludeID: 1,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckScheduleOverlap(
				existing,
				mustParseTime(t, tt.start),
				mustParseTime(t, tt.end),
				tt.excludeID,
			)
			if (err != nil) != tt.wantErr {
				t.Fatalf("CheckScheduleOverlap() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				var appErr *model.AppError
				if !errors.As(err, &appErr) {
					t.Fatalf("error harus bertipe *model.AppError, dapat %T", err)
				}
				if appErr.StatusCode != http.StatusUnprocessableEntity || appErr.Code != "SCHEDULE_OVERLAP" {
					t.Errorf("got (%d, %s), want (422, SCHEDULE_OVERLAP)", appErr.StatusCode, appErr.Code)
				}
			}
		})
	}
}

func TestValidateMaxActiveSessions(t *testing.T) {
	tests := []struct {
		name         string
		currentCount int
		wantErr      bool
	}{
		{name: "belum ada sesi", currentCount: 0, wantErr: false},
		{name: "baru 2 sesi (masih boleh tambah ke-3)", currentCount: 2, wantErr: false},
		{name: "sudah tepat 3 sesi (ditolak)", currentCount: 3, wantErr: true},
		{name: "lebih dari 3 sesi (ditolak)", currentCount: 5, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateMaxActiveSessions(tt.currentCount)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateMaxActiveSessions(%d) error = %v, wantErr %v", tt.currentCount, err, tt.wantErr)
			}
			if tt.wantErr {
				var appErr *model.AppError
				if !errors.As(err, &appErr) || appErr.Code != "MAX_SESSIONS_EXCEEDED" {
					t.Errorf("kode error seharusnya MAX_SESSIONS_EXCEEDED, dapat %v", err)
				}
			}
		})
	}
}

func TestValidateSessionCapacity(t *testing.T) {
	tests := []struct {
		name       string
		newCap     int
		registered int
		wantCode   string
	}{
		{name: "kapasitas valid di atas jumlah pendaftar", newCap: 50, registered: 20, wantCode: ""},
		{name: "kapasitas sama persis dengan jumlah pendaftar", newCap: 20, registered: 20, wantCode: ""},
		{name: "kapasitas nol ditolak", newCap: 0, registered: 0, wantCode: "INVALID_CAPACITY"},
		{name: "kapasitas negatif ditolak", newCap: -5, registered: 0, wantCode: "INVALID_CAPACITY"},
		{name: "kapasitas di bawah pendaftar ditolak", newCap: 19, registered: 20, wantCode: "CAPACITY_BELOW_REGISTERED"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSessionCapacity(tt.newCap, tt.registered)
			if tt.wantCode == "" {
				if err != nil {
					t.Fatalf("seharusnya tidak error, dapat %v", err)
				}
				return
			}
			var appErr *model.AppError
			if !errors.As(err, &appErr) {
				t.Fatalf("error harus *model.AppError, dapat %v", err)
			}
			if appErr.Code != tt.wantCode || appErr.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("got (%d, %s), want (422, %s)", appErr.StatusCode, appErr.Code, tt.wantCode)
			}
		})
	}
}

func TestApplySessionPatch(t *testing.T) {
	current := model.Session{
		ID:                1,
		Name:              "Sesi Pagi",
		TotalCapacity:     50,
		AvailableCapacity: 35, // 15 peserta sudah terdaftar
	}

	newName := "  Sesi Pagi Revisi  "
	newCap := 60
	updated := ApplySessionPatch(current, model.PatchSessionRequest{
		Name:          &newName,
		TotalCapacity: &newCap,
		Version:       1,
	})

	if updated.Name != "Sesi Pagi Revisi" {
		t.Errorf("Name = %q, want %q", updated.Name, "Sesi Pagi Revisi")
	}
	if updated.TotalCapacity != 60 || updated.AvailableCapacity != 45 {
		t.Errorf("kapasitas = (%d, %d), want (60, 45)", updated.TotalCapacity, updated.AvailableCapacity)
	}
}
