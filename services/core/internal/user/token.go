package user

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type TokenConfig struct {
	Issuer    string
	Audience  string
	KeyID     string
	AccessTTL time.Duration
}

type Claims struct {
	Roles []string `json:"roles"`
	jwt.RegisteredClaims
}

type TokenManager struct {
	priv   *rsa.PrivateKey
	cfg    TokenConfig
	parser *jwt.Parser
}

func NewTokenManager(privatePEM []byte, cfg TokenConfig) (*TokenManager, error) {

	key, err := jwt.ParseRSAPrivateKeyFromPEM(privatePEM)

	if err != nil {
		return nil, fmt.Errorf("parse RSA private key: %w", err)
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(cfg.Issuer),
		jwt.WithAudience(cfg.Audience),
		jwt.WithExpirationRequired(),
	)

	return &TokenManager{
		priv:   key,
		cfg:    cfg,
		parser: parser,
	}, nil
}

func (m *TokenManager) AccessTTL() time.Duration { return m.cfg.AccessTTL }

func (m *TokenManager) Issue(u User) (string, error) {

	now := time.Now()
	roles := make([]string, len(u.Roles))

	for i, r := range u.Roles {
		roles[i] = string(r)
	}

	claims := Claims{
		Roles: roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.cfg.Issuer,
			Subject:   u.ID.String(),
			Audience:  jwt.ClaimStrings{m.cfg.Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.cfg.AccessTTL)),
			ID:        uuid.NewString(),
		},
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = m.cfg.KeyID

	return tok.SignedString(m.priv)
}

func (m *TokenManager) Verify(raw string) (*Claims, error) {
	var claims Claims

	tok, err := m.parser.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) {
		return &m.priv.PublicKey, nil
	})
	if err != nil || !tok.Valid {
		return nil, ErrInvalidToken
	}
	return &claims, nil
}

func NewRefreshToken() (raw string, hash []byte, err error) {
	b := make([]byte, 32) // 256 bits
	if _, err = rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("read random bytes: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashToken(raw), nil
}

func HashToken(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}
