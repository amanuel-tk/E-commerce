package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{
		db: db,
	}
}

func mapUniqueErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "users_email_key":
			return ErrEmailTaken
		case "users_username_key":
			return ErrUsernameTaken
		}
	}
	return err
}

func (r *Repository) CreateUser(ctx context.Context, u *User) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer tx.Rollback(ctx)

	err = tx.QueryRow(ctx, `INSERT INTO users (email, username, password_hash, display_name)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at`, u.Email, u.Username, u.PasswordHash, u.DisplayName).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)

	if err != nil {
		return fmt.Errorf("insert user: %w", mapUniqueErr(err))
	}

	if _, err = tx.Exec(ctx,
		`INSERT INTO user_roles (user_id, role) VALUES ($1, $2)`,
		u.ID, string(RoleCustomer),
	); err != nil {
		return fmt.Errorf("insert role: %w", err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	u.Roles = []Role{RoleCustomer}

	return nil

}

const userSelect = `
    SELECT
        u.id,
        u.email,
        u.username,
        u.password_hash,
        u.display_name,
        u.email_verified_at,
        u.created_at,
        u.updated_at,
        COALESCE(
            array_agg(r.role ORDER BY r.role)
            FILTER (WHERE r.role IS NOT NULL),
            '{}'
        )
    FROM users u
    LEFT JOIN user_roles r ON r.user_id = u.id
`

func scanUser(row pgx.Row) (User, error) {

	var u User
	var roles []string

	err := row.Scan(
		&u.ID,
		&u.Email,
		&u.Username,
		&u.PasswordHash,
		&u.DisplayName,
		&u.EmailVerifiedAt,
		&u.CreatedAt,
		&u.UpdatedAt,
		&roles,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}

	if err != nil {
		return User{}, fmt.Errorf("scan user: %w", err)
	}

	u.Roles = make([]Role, len(roles))

	for i, role := range roles {
		u.Roles[i] = Role(role)
	}

	return u, nil
}

func (r *Repository) GetUserByEmail(ctx context.Context, email string) (User, error) {

	return scanUser(
		r.db.QueryRow(
			ctx,
			userSelect+`
                WHERE u.email = $1
                GROUP BY u.id
            `,
			email,
		),
	)
}

func (r *Repository) GetUserByUsername(ctx context.Context, username string) (User, error) {

	return scanUser(
		r.db.QueryRow(
			ctx,
			userSelect+`
                WHERE u.username = $1
                GROUP BY u.id
            `,
			username,
		),
	)
}

func (r *Repository) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	return scanUser(
		r.db.QueryRow(ctx, userSelect+` WHERE u.id = $1 GROUP BY u.id `, id),
	)
}

func (r *Repository) CreateRefreshToken(ctx context.Context, token *RefreshToken) error {

	err := r.db.QueryRow(ctx, `INSERT INTO refresh_tokens (user_id,family_id,token_hash,expires_at)VALUES ($1, $2, $3, $4) RETURNING id, created_at`,
		token.UserID,
		token.FamilyID,
		token.TokenHash,
		token.ExpiresAt,
	).Scan(
		&token.ID,
		&token.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}

	return nil
}

func (r *Repository) GetRefreshTokenByHash(ctx context.Context, hash []byte) (RefreshToken, error) {

	var token RefreshToken

	err := r.db.QueryRow(ctx, `
        SELECT id, user_id, family_id, token_hash, created_at, expires_at, used_at, revoked_at FROM refresh_tokens WHERE token_hash = $1`, hash).Scan(
		&token.ID,
		&token.UserID,
		&token.FamilyID,
		&token.TokenHash,
		&token.CreatedAt,
		&token.ExpiresAt,
		&token.UsedAt,
		&token.RevokedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshToken{}, ErrNotFound
	}

	if err != nil {
		return RefreshToken{}, fmt.Errorf(
			"get refresh token: %w",
			err,
		)
	}

	return token, nil

}
