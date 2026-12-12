package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidInput        = errors.New("invalid account input")
	ErrEmailTaken         = errors.New("email already registered")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid email or password")
)

type Repository interface {
	CreateUser(context.Context, string, string) (User, error)
	FindByEmail(context.Context, string) (User, string, error)
}

type Service struct {
	repository Repository
	hashSlots  chan struct{}
	tokens     *TokenManager
}

func NewService(repository Repository, tokens *TokenManager) *Service {
	return &Service{
		repository: repository,
		hashSlots:  make(chan struct{}, 4),
		tokens:     tokens,
	}
}

func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	// This project treats ASCII email addresses as case-insensitive identifiers.
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || address.Name != "" ||
		len(email) > 254 || !strings.Contains(email, "@") {
		return User{}, fmt.Errorf("%w: a valid email address is required", ErrInvalidInput)
	}
	for _, r := range email {
		if r <= 32 || r >= 127 {
			return User{}, fmt.Errorf("%w: use an ASCII email address", ErrInvalidInput)
		}
	}
	// Do not trim or normalize the password.
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 15 || len(password) > 256 {
		return User{}, fmt.Errorf("%w: password must have at least 15 characters and at most 256 bytes", ErrInvalidInput)
	}

	// Limit simultaneous expensive password derivations in this process.
	select {
	case s.hashSlots <- struct{}{}:
	case <-ctx.Done():
		return User{}, ctx.Err()
	}
	defer func() { <-s.hashSlots }()

	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	return s.repository.CreateUser(ctx, email, hash)
}

func (s *Service) Login(ctx context.Context, email, password string) (AccessToken, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || len(email) > 254 || password == "" || len(password) > 256 || !utf8.ValidString(password) {
		return AccessToken{}, ErrInvalidCredentials
	}

	// Reject values that cannot be registered, including PostgreSQL-incompatible NUL.
	for _, r := range email {
		if r <= 32 || r >= 127 {
			return AccessToken{}, ErrInvalidCredentials
		}
	}

	user, encoded, err := s.repository.FindByEmail(ctx, email)
	missing := errors.Is(err, ErrUserNotFound)
	if missing {
		encoded = dummyHash
	} else if err != nil {
		return AccessToken{}, err
	}

	// Registration and login share the same bounded hashing capacity.
	select {
	case s.hashSlots <- struct{}{}:
	case <-ctx.Done():
		return AccessToken{}, ctx.Err()
	}
	defer func() { <-s.hashSlots }()

	match, err := verifyPassword(password, encoded)
	if err != nil {
		return AccessToken{}, err
	}
	if err := ctx.Err(); err != nil {
		return AccessToken{}, err
	}
	if missing || !match {
		return AccessToken{}, ErrInvalidCredentials
	}
	return s.tokens.Issue(user.ID)
}
