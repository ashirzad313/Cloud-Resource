package vm

import (
	"context"
	"fmt"
	"regexp"
)

var cloudName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$`)

func (s *Service) Terminate(ctx context.Context, owner, id, confirm string) (VirtualMachine, error) {
	if !uuidPattern.MatchString(owner) {
		return VirtualMachine{}, ErrInvalidOwner
	}
	if !uuidPattern.MatchString(id) || id != confirm {
		return VirtualMachine{}, fmt.Errorf("%w: confirm must match the VM UUID", ErrInvalidInput)
	}
	return s.repository.Terminate(ctx, owner, id)
}
