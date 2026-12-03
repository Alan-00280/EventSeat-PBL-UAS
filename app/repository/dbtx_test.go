package repository

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestIsForeignKeyViolation memastikan kedua kode PostgreSQL untuk pelanggaran
// referensi dikenali. Skema EventSeat memakai ON DELETE RESTRICT yang
// menghasilkan 23001, bukan 23503 seperti ON DELETE NO ACTION.
func TestIsForeignKeyViolation(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "foreign key violation 23503",
			err:  &pgconn.PgError{Code: "23503"},
			want: true,
		},
		{
			name: "restrict violation 23001",
			err:  &pgconn.PgError{Code: "23001"},
			want: true,
		},
		{
			name: "error terbungkus tetap terdeteksi",
			err:  fmt.Errorf("hapus gagal: %w", &pgconn.PgError{Code: "23001"}),
			want: true,
		},
		{
			name: "kode lain bukan pelanggaran referensi",
			err:  &pgconn.PgError{Code: "23505"},
			want: false,
		},
		{
			name: "error biasa bukan pelanggaran referensi",
			err:  errors.New("bukan error postgres"),
			want: false,
		},
		{
			name: "nil bukan pelanggaran referensi",
			err:  nil,
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isForeignKeyViolation(tt.err); got != tt.want {
				t.Fatalf("isForeignKeyViolation(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
