package vm

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	ErrForbidden    = errors.New("live provisioning requires operator authorization")
	ErrInvalidInput = errors.New("invalid VM input")
	ErrNotFound     = errors.New("virtual machine not found")
	ErrConflict     = errors.New("virtual machine state conflict")
	ErrInvalidOwner = errors.New("verified owner required")
)

// UUIDs in resource URLs must use the standard hyphenated hex format.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// CreateInput contains the values a client is allowed to supply.
type CreateInput struct {
	Name     string  `json:"name"`
	Provider string  `json:"provider"`
	CPUCores *int32  `json:"cpu_cores,omitempty"`
	MemoryMB *int32  `json:"memory_mb,omitempty"`
	Region   *string `json:"region,omitempty"`
}

// Repository describes the storage operations the service needs.
type Repository interface {
	List(context.Context, string, ListOptions) ([]VirtualMachine, error)
	Get(context.Context, string, string) (VirtualMachine, error)
	Delete(context.Context, string, string) error
	Transition(context.Context, string, string, string, string) (VirtualMachine, error)
	Provision(context.Context, string, string, CreateInput, Profile) (VirtualMachine, error)
	Terminate(context.Context, string, string) (VirtualMachine, error)
	ListEvents(context.Context, string, string) ([]Event, error)
}

type Service struct {
	repository Repository
	profile    Profile
}

func NewService(repository Repository, profile Profile) *Service {
	return &Service{repository: repository, profile: profile}
}

func (s *Service) List(ctx context.Context, ownerID string, options ListOptions) (Page, error) {
	if !uuidPattern.MatchString(ownerID) {
		return Page{}, ErrInvalidOwner
	}
	if err := options.validate(); err != nil {
		return Page{}, err
	}

	// Fetch one extra matching row without changing the requested page metadata.
	queryOptions := options
	queryOptions.Limit++
	items, err := s.repository.List(ctx, ownerID, queryOptions)
	if err != nil {
		return Page{}, err
	}
	hasMore := len(items) > options.Limit
	if hasMore {
		items = items[:options.Limit]
	}
	if items == nil {
		items = make([]VirtualMachine, 0)
	}

	return Page{
		Items:   items,
		Limit:   options.Limit,
		Offset:  options.Offset,
		HasMore: hasMore,
	}, nil
}

func (s *Service) Provision(ctx context.Context, ownerID, key string, input CreateInput) (VirtualMachine, error) {
	if !uuidPattern.MatchString(ownerID) {
		return VirtualMachine{}, ErrInvalidOwner
	}
	input.Name = strings.TrimSpace(input.Name)
	if !uuidPattern.MatchString(key) {
		return VirtualMachine{}, fmt.Errorf("%w: Idempotency-Key must be a UUID", ErrInvalidInput)
	}
	if input.Provider == "" {
		input.Provider = Simulated
	}
	if input.Provider != Simulated && input.Provider != AWS {
		return VirtualMachine{}, fmt.Errorf("%w: unsupported provider", ErrInvalidInput)
	}
	spec := s.profile
	if input.CPUCores != nil || input.MemoryMB != nil || input.Region != nil {
		if input.Provider != Simulated || input.CPUCores == nil || input.MemoryMB == nil || input.Region == nil {
			return VirtualMachine{}, fmt.Errorf("%w: only simulated VMs accept a complete custom shape", ErrInvalidInput)
		}
		region := strings.TrimSpace(*input.Region)
		input.Region = &region
		spec.CPUCores, spec.MemoryMB, spec.Region = *input.CPUCores, *input.MemoryMB, *input.Region
	}
	if input.Provider == AWS && (!spec.Safe() || !cloudName.MatchString(input.Name)) {
		return VirtualMachine{}, fmt.Errorf("%w: invalid AWS profile or VM name", ErrInvalidInput)
	}

	switch {
	case input.Name == "" || !utf8.ValidString(input.Name) || utf8.RuneCountInString(input.Name) > 100 || strings.ContainsRune(input.Name, 0):
		return VirtualMachine{}, fmt.Errorf("%w: name must contain 1 to 100 characters and no NUL", ErrInvalidInput)
	case spec.CPUCores < 1 || spec.CPUCores > 64:
		return VirtualMachine{}, fmt.Errorf("%w: cpu_cores must be between 1 and 64", ErrInvalidInput)
	case spec.MemoryMB < 512 || spec.MemoryMB > 262144 || spec.MemoryMB%512 != 0:
		return VirtualMachine{}, fmt.Errorf("%w: memory_mb must be between 512 and 262144 in steps of 512", ErrInvalidInput)
	case spec.Region == "" || !utf8.ValidString(spec.Region) || utf8.RuneCountInString(spec.Region) > 50 || strings.ContainsRune(spec.Region, 0):
		return VirtualMachine{}, fmt.Errorf("%w: region must contain 1 to 50 characters and no NUL", ErrInvalidInput)
	}

	return s.repository.Provision(ctx, ownerID, key, input, spec)
}

func (s *Service) Get(ctx context.Context, ownerID, id string) (VirtualMachine, error) {
	if !uuidPattern.MatchString(ownerID) {
		return VirtualMachine{}, ErrInvalidOwner
	}
	if !uuidPattern.MatchString(id) {
		return VirtualMachine{}, fmt.Errorf("%w: id must be a UUID", ErrInvalidInput)
	}
	return s.repository.Get(ctx, ownerID, id)
}

func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	if !uuidPattern.MatchString(ownerID) {
		return ErrInvalidOwner
	}
	if !uuidPattern.MatchString(id) {
		return fmt.Errorf("%w: id must be a UUID", ErrInvalidInput)
	}
	return s.repository.Delete(ctx, ownerID, id)
}

func (s *Service) Start(ctx context.Context, ownerID, id string) (VirtualMachine, error) {
	return s.transition(ctx, ownerID, id, StatusStopped, StatusStarting)
}

func (s *Service) Stop(ctx context.Context, ownerID, id string) (VirtualMachine, error) {
	return s.transition(ctx, ownerID, id, StatusRunning, StatusStopping)
}

func (s *Service) transition(ctx context.Context, ownerID, id, from, to string) (VirtualMachine, error) {
	if !uuidPattern.MatchString(ownerID) {
		return VirtualMachine{}, ErrInvalidOwner
	}
	if !uuidPattern.MatchString(id) {
		return VirtualMachine{}, fmt.Errorf("%w: id must be a UUID", ErrInvalidInput)
	}
	return s.repository.Transition(ctx, ownerID, id, from, to)
}

func (s *Service) ListEvents(ctx context.Context, ownerID, id string) ([]Event, error) {
	if !uuidPattern.MatchString(ownerID) {
		return nil, ErrInvalidOwner
	}
	if !uuidPattern.MatchString(id) {
		return nil, fmt.Errorf("%w: id must be a UUID", ErrInvalidInput)
	}
	return s.repository.ListEvents(ctx, ownerID, id)
}
