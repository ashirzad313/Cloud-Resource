package vm

import (
	"context"
	"fmt"
	"regexp"
)

var labName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)

func (s *Service) Provision(ctx context.Context, owner, key, name string) (VirtualMachine, error) {
	if !uuidPattern.MatchString(owner) {
		return VirtualMachine{}, ErrInvalidOwner
	}
	if !uuidPattern.MatchString(key) || !labName.MatchString(name) {
		return VirtualMachine{}, fmt.Errorf("%w: provide a UUID Idempotency-Key and a short alphanumeric VM name", ErrInvalidInput)
	}
	return s.repository.Provision(ctx, owner, key, name)
}

func (s *Service) Terminate(ctx context.Context, owner, id, confirm string) (VirtualMachine, error) {
	if !uuidPattern.MatchString(owner) {
		return VirtualMachine{}, ErrInvalidOwner
	}
	if !uuidPattern.MatchString(id) || id != confirm {
		return VirtualMachine{}, fmt.Errorf("%w: confirm must match the VM UUID", ErrInvalidInput)
	}
	return s.repository.Terminate(ctx, owner, id)
}
