package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/jackc/pgx/v5"
)

type UserRepository interface {
	// WithTx mengembalikan salinan repository yang menjalankan seluruh
	// query-nya di dalam transaction tx.
	WithTx(tx DBTX) UserRepository

	FindAll(ctx context.Context, q model.ListQuery) ([]model.User, int, error)
	FindByID(ctx context.Context, id int) (model.User, error)
	FindByUsername(ctx context.Context, username string) (model.User, error)
	Create(ctx context.Context, u model.User) (model.User, error)
	Update(ctx context.Context, u model.User) (model.User, error)
	Delete(ctx context.Context, id int) error
	UpdateRole(ctx context.Context, id int, role string) (model.User, error)
	FindAfterCursor(ctx context.Context, q model.CursorQuery) ([]model.User, error)
}

var sortColumnUser = map[string]string{
	"id":         "id",
	"username":   "username",
	"email":      "email",
	"created_at": "created_at",
	"updated_at": "updated_at",
}

// userColumns sengaja tidak memuat password: endpoint admin tidak perlu
// (dan tidak boleh) mengembalikan hash password ke client.
var userColumns string = "id, username, email, role, is_active, created_at"

func buildFilterUser(q model.ListQuery) (string, []any) {
	where := " WHERE 1=1"
	args := []any{}

	if q.Search != "" {
		where += fmt.Sprintf(" AND (username ILIKE $%d OR email ILIKE $%d)",
			len(args)+1, len(args)+1)
		args = append(args, "%"+q.Search+"%")
	}

	if q.IsActive != nil {
		where += fmt.Sprintf(" AND is_active = $%d", len(args)+1)
		args = append(args, *q.IsActive)
	}

	if q.UserFilter != nil && q.UserFilter.Role != "" {
		where += fmt.Sprintf(" AND role = $%d", len(args)+1)
		args = append(args, q.UserFilter.Role)
	}

	return where, args
}

type UserPGRepository struct {
	db DBTX
}

// NewUserRepository menerima DBTX. Pada main.go yang dikirim adalah pool,
// sehingga repository bekerja di luar transaction sampai WithTx dipanggil.
func NewUserRepository(db DBTX) UserRepository {
	return &UserPGRepository{db: db}
}

func (r *UserPGRepository) WithTx(tx DBTX) UserRepository {
	return &UserPGRepository{db: tx}
}

func (r *UserPGRepository) FindAll(ctx context.Context, q model.ListQuery) ([]model.User, int, error) {
	where, args := buildFilterUser(q)

	var total int
	if err := r.db.QueryRow(ctx, "SELECT COUNT(*) FROM users"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("[ERROR] count total user: %w", err)
	}

	direction := "ASC"
	if q.Order != "asc" {
		direction = "DESC"
	}

	sortColumn, ok := sortColumnUser[q.Sort]
	if !ok {
		sortColumn = "created_at"
	}

	sqlText := fmt.Sprintf(
		`SELECT %s FROM users %s ORDER BY %s %s LIMIT $%d OFFSET $%d`, userColumns, where, sortColumn, direction, len(args)+1, len(args)+2,
	)
	args = append(args, q.Limit, q.Offset())

	rows, err := r.db.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("[ERROR] can't get rows from users: %w", err)
	}
	defer rows.Close()

	result := []model.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("[ERROR] can't scan rows from users: %w", err)
		}
		result = append(result, u)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("[ERROR] error query from users: %w", err)
	}

	return result, total, nil
}

func (r *UserPGRepository) FindByID(ctx context.Context, id int) (model.User, error) {
	query := fmt.Sprintf("SELECT %s FROM users WHERE id = $1", userColumns)

	u, err := scanUser(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}

		return model.User{}, fmt.Errorf("[ERROR] can't get from users: %w", err)
	}

	return u, nil
}

func (r *UserPGRepository) Create(ctx context.Context, u model.User) (model.User, error) {
	if u.Role == "" {
		u.Role = "user"
	}

	err := r.db.QueryRow(ctx,
		`INSERT INTO users (username, email, password, role, is_active)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, is_active, created_at`,
		u.Username, u.Email, u.Password, u.Role, u.IsActive,
	).Scan(&u.ID, &u.IsActive, &u.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return model.User{}, ErrDuplicate
		}

		return model.User{}, fmt.Errorf("[ERROR] can't create user: %w", err)
	}

	return u, nil
}

func (r *UserPGRepository) Update(ctx context.Context, u model.User) (model.User, error) {
	updated, err := scanUser(r.db.QueryRow(ctx,
		`UPDATE users
		 SET username = $1, email = $2, is_active = $3, updated_at = NOW()
		 WHERE id = $4
		 RETURNING id, username, email, role, is_active, created_at`,
		u.Username, u.Email, u.IsActive, u.ID,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		if isUniqueViolation(err) {
			return model.User{}, ErrDuplicate
		}

		return model.User{}, fmt.Errorf("[ERROR] can't update user: %w", err)
	}

	return updated, nil
}

func (r *UserPGRepository) Delete(ctx context.Context, id int) error {
	tag, err := r.db.Exec(ctx, "DELETE FROM users WHERE id = $1", id)
	if err != nil {
		// users dirujuk events dan registrations dengan ON DELETE RESTRICT.
		if isForeignKeyViolation(err) {
			return ErrUserHasReferences
		}
		return fmt.Errorf("[ERROR] can't delete user: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *UserPGRepository) FindByUsername(
	ctx context.Context, username string,
) (model.User, error) {
	var u model.User

	err := r.db.QueryRow(ctx,
		`SELECT id, username, email, password, role, is_active, created_at FROM users WHERE LOWER(username) = LOWER($1)`, username,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Password, &u.Role,
		&u.IsActive, &u.CreatedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, fmt.Errorf("mengambil user: %w", err)
	}

	return u, nil
}

func (r *UserPGRepository) UpdateRole(
	ctx context.Context, id int, role string,
) (model.User, error) {
	updated, err := scanUser(r.db.QueryRow(ctx,
		`UPDATE users SET role = $1, updated_at = NOW()
		 WHERE id = $2
		 RETURNING id, username, email, role, is_active, created_at`,
		role, id,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}

		return model.User{}, fmt.Errorf("[ERROR] can't update role user: %w", err)
	}

	return updated, nil
}

// FindAfterCursor mengambil satu halaman memakai keyset pagination.
//
// id ikut dibandingkan karena created_at TIDAK dijamin unik. Bila dua
// baris dibuat pada mikrodetik yang sama dan hanya created_at yang
// dibandingkan, salah satu baris akan terlewat atau terkirim dua kali.
// Jumlah yang diminta sengaja limit+1. Baris tambahan itu tidak dikirim
// ke client; keberadaannya hanya dipakai untuk menjawab "masih ada
// halaman berikutnya?" tanpa perlu COUNT(*) atas seluruh tabel.
func (r *UserPGRepository) FindAfterCursor(
	ctx context.Context, q model.CursorQuery,
) ([]model.User, error) {
	if q.Limit < 1 {
		q.Limit = 10
	}
	if q.Limit > 100 {
		q.Limit = 100
	}

	args := []any{}
	where := " WHERE 1=1 "

	if q.Search != "" {
		args = append(args, "%"+q.Search+"%")
		where += fmt.Sprintf(" AND username ILIKE $%d", len(args))
	}
	if q.IsActive != nil {
		args = append(args, *q.IsActive)
		where += fmt.Sprintf(" AND is_active = $%d", len(args))
	}
	if q.After != nil {
		args = append(args, q.After.CreatedAt, q.After.ID)
		where += fmt.Sprintf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	if q.UserFilter != nil && q.UserFilter.Role != "" {
		where += fmt.Sprintf(" AND role = $%d", len(args)+1)
		args = append(args, q.UserFilter.Role)
	}

	args = append(args, q.Limit+1)
	query := fmt.Sprintf("SELECT %s FROM users%s ORDER BY created_at DESC, id DESC LIMIT $%d", userColumns, where, len(args))

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("can't get users: %w", err)
	}
	defer rows.Close()

	result := []model.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("can't read user: %w", err)
		}
		result = append(result, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("can't read user: %w", err)
	}

	return result, nil
}

func scanUser(row pgx.Row) (model.User, error) {
	var u model.User

	if err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.IsActive, &u.CreatedAt); err != nil {
		return model.User{}, err
	}

	return u, nil
}
