package user

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type UserStore interface {
	CreateUser(ctx context.Context, u *User) error
}
type ServiceConfig struct {
	RefreshTTL time.Duration
}

type Service struct {
	users     UserStore
	jwt       *TokenManager
	hasher    PasswordHasher
	dummyHash string
}
type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}
type bcryptHasher struct{ cost int }

func NewBcryptHasher(cost int) PasswordHasher { return bcryptHasher{cost: cost} }

func (h bcryptHasher) Hash(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), h.cost)
	return string(b), err
}

func (h bcryptHasher) Compare(hash, pw string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw))
}

func NewService(users UserStore, hasher PasswordHasher, jwt *TokenManager) (*Service, error) {
	dummy, err := hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, fmt.Errorf("create dummy hash: %w", err)
	}

	return &Service{
		users:     users,
		jwt:       jwt,
		hasher:    hasher,
		dummyHash: dummy,
	}, nil
}

type RegisterParams struct {
	Email, Username, Password, DisplayName string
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
