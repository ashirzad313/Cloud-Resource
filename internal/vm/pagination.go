package vm

import "fmt"

const (
	DefaultPageLimit = 20
	MaxPageLimit     = 100
	MaxPageOffset    = 2147483647
)

// ListOptions describes a bounded page in the owner's ordered VM collection.
type ListOptions struct {
	Limit  int
	Offset int
}

func (o ListOptions) validate() error {
	if o.Limit < 1 || o.Limit > MaxPageLimit {
		return fmt.Errorf("%w: limit must be between 1 and %d", ErrInvalidInput, MaxPageLimit)
	}
	if o.Offset < 0 || o.Offset > MaxPageOffset {
		return fmt.Errorf("%w: offset must be between 0 and %d", ErrInvalidInput, MaxPageOffset)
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
