package user

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type UserStore interface {
	CreateUser(ctx context.Context, u *User) error
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, username *string, displayName *string) error
}

type RefreshTokenStore interface {
	CreateRefreshToken(ctx context.Context, token *RefreshToken) error
	GetRefreshTokenByHash(ctx context.Context, hash []byte) (RefreshToken, error)
	RotateRefreshToken(ctx context.Context, oldHash []byte, next *RefreshToken) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
}

type ServiceConfig struct {
	RefreshTTL time.Duration
}
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}
type bcryptHasher struct{ cost int }

type RegisterParams struct {
	Email       string
	Username    string
	Password    string
	DisplayName string
}

type UpdateProfileParams struct {
	Username    *string
	DisplayName *string
}

type Session struct {
	AccessToken      string
	AccessExpiresIn  int
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             User
}

type Service struct {
	users     UserStore
	refresh   RefreshTokenStore
	jwt       *TokenManager
	hasher    PasswordHasher
	cfg       ServiceConfig
	log       *slog.Logger
	now       func() time.Time
	dummyHash string
}

func NewBcryptHasher(cost int) PasswordHasher { return bcryptHasher{cost: cost} }

func (h bcryptHasher) Hash(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), h.cost)
	return string(b), err
}

func (h bcryptHasher) Compare(hash, pw string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw))
}

func NewService(users UserStore, refresh RefreshTokenStore, hasher PasswordHasher, jwt *TokenManager, cfg ServiceConfig, logger *slog.Logger) (*Service, error) {
	if cfg.RefreshTTL <= 0 {
		return nil, fmt.Errorf("refresh TTL must be positive")
	}
	dummyHash, err := hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, fmt.Errorf("create dummy hash: %w", err)
	}

	return &Service{
		users:     users,
		refresh:   refresh,
		jwt:       jwt,
		hasher:    hasher,
		cfg:       cfg,
		log:       logger,
		now:       time.Now,
		dummyHash: dummyHash,
	}, nil
}

func (s *Service) RegisterUser(ctx context.Context, p RegisterParams) (User, error) {
	email, err := normalizeEmail(p.Email)
	if err != nil {
		return User{}, err
	}
	username, err := normalizeUsername(p.Username)
	if err != nil {
		return User{}, err
	}
	if err := validatePassword(p.Password); err != nil {
		return User{}, err
	}
	display, err := normalizeDisplayName(p.DisplayName)
	if err != nil {
		return User{}, err
	}

	hash, err := s.hasher.Hash(p.Password)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	u := User{Email: email, Username: username, PasswordHash: hash, DisplayName: display}
	if err := s.users.CreateUser(ctx, &u); err != nil {
		return User{}, err
	}
	return u, nil
}

func (s *Service) Login(ctx context.Context, identifier string, password string) (Session, error) {

	identifier = strings.ToLower(strings.TrimSpace(identifier))

	if identifier == "" || password == "" || len(password) > 72 {

		return Session{}, ErrInvalidCredentials
	}

	var (
		u   User
		err error
	)
	if strings.Contains(identifier, "@") {
		u, err = s.users.GetUserByEmail(ctx, identifier)

	} else {
		u, err = s.users.GetUserByUsername(ctx, identifier)
	}
	if err != nil {

		if errors.Is(err, ErrNotFound) {
			_ = s.hasher.Compare(s.dummyHash, password)

			return Session{}, ErrInvalidCredentials
		}

		return Session{}, fmt.Errorf("find login user: %w", err)
	}
	err = s.hasher.Compare(u.PasswordHash, password)

	if err != nil {
		if !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			s.log.ErrorContext(ctx, "password hash verification failed", "user_id", u.ID, "error", err)
		}

		return Session{}, ErrInvalidCredentials
	}
	return s.issueSession(ctx, u, uuid.New())
}

func (s *Service) issueSession(ctx context.Context, u User, familyID uuid.UUID) (Session, error) {

	raw, hash, err := NewRefreshToken()
	if err != nil {
		return Session{}, err
	}
	accessToken, err := s.jwt.Issue(u)
	if err != nil {
		return Session{}, fmt.Errorf("sign access token: %w", err)
	}

	expiresAt := s.now().Add(s.cfg.RefreshTTL)

	refreshToken := RefreshToken{
		UserID:    u.ID,
		FamilyID:  familyID,
		TokenHash: hash,
		ExpiresAt: expiresAt,
	}

	if err := s.refresh.CreateRefreshToken(ctx, &refreshToken); err != nil {

		return Session{}, fmt.Errorf("save refresh token: %w", err)
	}

	return Session{
		AccessToken:      accessToken,
		AccessExpiresIn:  int(s.jwt.AccessTTL().Seconds()),
		RefreshToken:     raw,
		RefreshExpiresAt: expiresAt,
		User:             u,
	}, nil
}

func (s *Service) Refresh(ctx context.Context, rawToken string) (Session, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(rawToken)

	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != rawToken {
		return Session{}, ErrInvalidToken
	}
	oldHash := HashToken(rawToken)
	oldToken, err := s.refresh.GetRefreshTokenByHash(
		ctx,
		oldHash,
	)
	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrInvalidToken
	}
	if err != nil {
		return Session{}, fmt.Errorf(
			"find refresh token: %w",
			err,
		)
	}
	if oldToken.RevokedAt != nil || !s.now().Before(oldToken.ExpiresAt) {
		return Session{}, ErrInvalidToken
	}
	u, err := s.users.GetUserByID(
		ctx,
		oldToken.UserID,
	)

	if errors.Is(err, ErrNotFound) {
		return Session{}, ErrInvalidToken
	}

	if err != nil {
		return Session{}, fmt.Errorf(
			"load refresh user: %w",
			err,
		)
	}
	newRaw, newHash, err := NewRefreshToken()
	if err != nil {
		return Session{}, err
	}
	expiresAt := s.now().Add(s.cfg.RefreshTTL)
	next := RefreshToken{
		UserID:    u.ID,
		FamilyID:  oldToken.FamilyID,
		TokenHash: newHash,
		ExpiresAt: expiresAt,
	}
	accessToken, err := s.jwt.Issue(u)

	if err != nil {
		return Session{}, fmt.Errorf(
			"sign refreshed access token: %w",
			err,
		)
	}
	err = s.refresh.RotateRefreshToken(ctx, oldHash, &next)

	if errors.Is(err, errRefreshTokenReuse) {
		s.log.WarnContext(ctx, "refresh token reuse detected", "user_id", oldToken.UserID, "family_id", oldToken.FamilyID)
		return Session{}, ErrInvalidToken
	}

	if errors.Is(err, ErrInvalidToken) {
		return Session{}, ErrInvalidToken
	}

	if err != nil {
		return Session{}, fmt.Errorf("rotate refresh token: %w", err)
	}

	return Session{
		AccessToken:      accessToken,
		AccessExpiresIn:  int(s.jwt.AccessTTL().Seconds()),
		RefreshToken:     newRaw,
		RefreshExpiresAt: expiresAt,
		User:             u,
	}, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {

	if rawToken == "" {
		return nil
	}
	tokenHash := HashToken(rawToken)
	token, err := s.refresh.GetRefreshTokenByHash(
		ctx,
		tokenHash,
	)
	if errors.Is(err, ErrNotFound) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("logout: find refresh token: %w", err)
	}

	if err := s.refresh.RevokeFamily(ctx, token.FamilyID); err != nil {
		return fmt.Errorf("logout: revoke token family: %w", err)
	}

	return nil
}

func (s *Service) GetUser(ctx context.Context, id uuid.UUID) (User, error) {

	user, err := s.users.GetUserByID(ctx, id)

	if err != nil {
		return User{}, err
	}

	return user, nil
}

func (s *Service) UpdateProfile(ctx context.Context, id uuid.UUID, p UpdateProfileParams) (User, error) {

	var username *string
	var displayName *string

	if p.Username != nil {

		normalized, err := normalizeUsername(*p.Username)
		if err != nil {
			return User{}, err
		}
		username = &normalized
	}

	if p.DisplayName != nil {
		normalized, err := normalizeDisplayName(*p.DisplayName)
		if err != nil {
			return User{}, err
		}
		displayName = &normalized
	}

	if username == nil && displayName == nil {
		return s.users.GetUserByID(ctx, id)
	}

	err := s.users.UpdateProfile(ctx, id, username, displayName)

	if err != nil {
		return User{}, err
	}

	updatedUser, err := s.users.GetUserByID(ctx, id)

	if err != nil {
		return User{}, err
	}

	return updatedUser, nil
}
