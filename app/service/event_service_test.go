package service

import (
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

func TestBuildEventCursorMeta(t *testing.T) {
	now := time.Now().UTC()

	t.Run("tanpa halaman berikutnya", func(t *testing.T) {
		items := []model.Event{
			{ID: 2, CreatedAt: now},
			{ID: 1, CreatedAt: now.Add(-time.Minute)},
		}

		got, meta := buildEventCursorMeta(2, items)
		if len(got) != 2 {
			t.Fatalf("jumlah item = %d, want 2", len(got))
		}
		if meta.HasMore {
			t.Fatal("has_more seharusnya false")
		}
		if meta.NextCursor != "" {
			t.Fatalf("next_cursor seharusnya kosong, dapat %q", meta.NextCursor)
		}
	})

	t.Run("ada halaman berikutnya", func(t *testing.T) {
		items := []model.Event{
			{ID: 4, CreatedAt: now},
			{ID: 3, CreatedAt: now.Add(-time.Minute)},
			{ID: 2, CreatedAt: now.Add(-2 * time.Minute)},
		}

		got, meta := buildEventCursorMeta(2, items)
		if len(got) != 2 {
			t.Fatalf("jumlah item = %d, want 2 (limit+1 dipotong)", len(got))
		}
		if !meta.HasMore {
			t.Fatal("has_more seharusnya true")
		}
		if meta.NextCursor == "" {
			t.Fatal("next_cursor seharusnya terisi")
		}
	})
}
