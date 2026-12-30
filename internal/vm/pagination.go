package vm

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	DefaultPageLimit = 20
	MaxPageLimit     = 100
	MaxPageOffset    = 2147483647
)

// ListOptions describes a bounded, optionally filtered page of the owner's VMs.
type ListOptions struct {
	Limit  int
	Offset int
	Status string
	Region string
}

func (o ListOptions) validate() error {
	if o.Limit < 1 || o.Limit > MaxPageLimit {
		return fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, MaxPageLimit)
	}
	if o.Offset < 0 || o.Offset > MaxPageOffset {
		return fmt.Errorf("%w: offset must be between 0 and %d", ErrInvalidInput, MaxPageOffset)
	}
	switch o.Status {
	case "", StatusProvisioning, StatusStopped, StatusStarting, StatusRunning, StatusStopping, StatusTerminating, StatusTerminated, StatusError:
	default:
		return fmt.Errorf("%w: status must be provisioning, stopped, starting, running, stopping, terminating, terminated or error", ErrInvalidInput)
	}
	if o.Region != "" && (!utf8.ValidString(o.Region) ||
		strings.TrimSpace(o.Region) != o.Region ||
		utf8.RuneCountInString(o.Region) > 50 ||
		strings.ContainsRune(o.Region, 0)) {
		return fmt.Errorf("%w: region must contain 1 to 50 characters with no surrounding whitespace or NUL", ErrInvalidInput)
	}
	return nil
}

// Page contains a bounded result set, not a count of the entire collection.
type Page struct {
	Items   []VirtualMachine `json:"items"`
	Limit   int              `json:"limit"`
	Offset  int              `json:"offset"`
	HasMore bool             `json:"has_more"`
}
