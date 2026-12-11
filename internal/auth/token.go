package auth

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	tokenIssuer   = "cloud-resource"
	tokenAudience = "cloud-resource-api"
	tokenLifetime = 15 * time.Minute
)

type AccessToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// TokenManager owns the secret key; it is never sent to the client.
type TokenManager struct {
	key []byte
}

// NewTokenManager requires a hex-encoded 32-byte random key.
func NewTokenManager(secret string) (*TokenManager, error) {
	key, err := hex.DecodeString(secret)
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("JWT_SECRET must be a hex-encoded 32-byte random key")
	}
	return &TokenManager{key: key}, nil
}

func (m *TokenManager) Issue(userID string) (AccessToken, error) {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    tokenIssuer,
		Audience:  jwt.ClaimStrings{tokenAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(tokenLifetime)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.key)
	if err != nil {
		return AccessToken{}, fmt.Errorf("sign access token: %w", err)
	}
	return AccessToken{
		AccessToken: signed,
		TokenType:   "Bearer",
		ExpiresIn:   int64(tokenLifetime / time.Second),
	}, nil
}

var userIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Verify returns a trusted subject only after signature and claim validation.
func (m *TokenManager) Verify(raw string) (string, error) {
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(raw, claims,
		func(token *jwt.Token) (any, error) {
			return m.key, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithStrictDecoding(),
	)
	if err != nil || token == nil || !token.Valid {
		return "", fmt.Errorf("invalid access token")
	}
	if claims.IssuedAt == nil || !userIDPattern.MatchString(claims.Subject) {
		return "", fmt.Errorf("invalid access token claims")
	}
	if !claims.ExpiresAt.Time.After(claims.IssuedAt.Time) ||
		claims.ExpiresAt.Time.Sub(claims.IssuedAt.Time) > tokenLifetime {
		return "", fmt.Errorf("invalid access token lifetime")
	}
	return claims.Subject, nil
}
