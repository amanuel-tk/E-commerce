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

func (r *Repository) RotateRefreshToken(ctx context.Context, oldHash []byte, next *RefreshToken) error {

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin refresh tx: %w", err)
	}
	defer tx.Rollback(ctx)
	var familyID uuid.UUID

	err = tx.QueryRow(ctx, ` SELECT family_id FROM refresh_tokens WHERE token_hash = $1 `, oldHash).Scan(&familyID)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return fmt.Errorf("find token family: %w", err)
	}
	_, err = tx.Exec(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended($1::text, 0)
        )
    `, familyID.String())

	if err != nil {
		return fmt.Errorf("lock token family: %w", err)
	}

	var oldID, userID uuid.UUID
	var used, revoked, notExpired bool

	err = tx.QueryRow(ctx, ` SELECT id, user_id, used_at IS NOT NULL, revoked_at IS NOT NULL, expires_at > NOW() FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE `, oldHash).Scan(&oldID, &userID, &used, &revoked, &notExpired)

	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidToken
	}
	if err != nil {
		return fmt.Errorf("lock old token: %w", err)
	}

	if revoked || !notExpired {
		return ErrInvalidToken
	}

	if used {
		_, err = tx.Exec(ctx, ` UPDATE refresh_tokens SET revoked_at = NOW() WHERE family_id = $1 AND revoked_at IS NULL `, familyID)

		if err != nil {
			return fmt.Errorf("revoke reused family: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit family revoke: %w", err)
		}

		return errRefreshTokenReuse
	}
	tag, err := tx.Exec(ctx, ` UPDATE refresh_tokens SET used_at = NOW() WHERE id = $1 AND used_at IS NULL `, oldID)

	if err != nil {
		return fmt.Errorf("consume old token: %w", err)
	}

	if tag.RowsAffected() != 1 {
		return ErrInvalidToken
	}
	next.UserID = userID
	next.FamilyID = familyID

	err = tx.QueryRow(ctx, ` INSERT INTO refresh_tokens ( user_id, family_id, token_hash, expires_at ) VALUES ($1, $2, $3, $4) RETURNING id, created_at`, next.UserID, next.FamilyID, next.TokenHash, next.ExpiresAt).Scan(&next.ID, &next.CreatedAt)

	if err != nil {
		return fmt.Errorf("insert new refresh token: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit refresh rotation: %w", err)
	}

	return nil
}

func (r *Repository) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin revoke transaction: %w", err)
	}

	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
        SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, familyID.String())

	if err != nil {
		return fmt.Errorf("lock token family: %w", err)
	}

	_, err = tx.Exec(ctx, ` UPDATE refresh_tokens SET revoked_at = NOW() WHERE family_id = $1 AND revoked_at IS NULL `, familyID)

	if err != nil {
		return fmt.Errorf("revoke token family: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit revocation: %w", err)
	}

	return nil
}

func (r *Repository) UpdateProfile(ctx context.Context, id uuid.UUID, username *string, displayName *string) error {

	tag, err := r.db.Exec(ctx, `UPDATE users SET username = COALESCE($2, username), display_name = COALESCE($3, display_name), updated_at = NOW() WHERE id = $1`, id, username, displayName)

	if err != nil {
		return fmt.Errorf("update user profile: %w", mapUniqueErr(err))
	}

	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
