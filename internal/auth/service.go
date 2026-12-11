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
	ErrInvalidInput = errors.New("invalid account input")
	ErrEmailTaken   = errors.New("email already registered")
)

type Repository interface {
	CreateUser(context.Context, string, string) (User, error)
}

type Service struct {
	repository Repository
	hashSlots  chan struct{}
}

func NewService(repository Repository) *Service {
	return &Service{
		repository: repository,
		hashSlots:  make(chan struct{}, 4),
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
	if utf8.RuneCountInString(password) < 15 || len(password) > 256 {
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
