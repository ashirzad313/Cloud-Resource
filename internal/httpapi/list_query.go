package httpapi

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/ashirzad313/Cloud-Resource/internal/vm"
)

// parseListOptions decodes the HTTP query. The service enforces numeric ranges.
func parseListOptions(rawQuery string) (vm.ListOptions, error) {
	options := vm.ListOptions{Limit: vm.DefaultPageLimit}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return vm.ListOptions{}, fmt.Errorf("%w: malformed query string", vm.ErrInvalidInput)
	}
	for name, entries := range values {
		switch name {
		case "limit", "offset":
		default:
			return vm.ListOptions{}, fmt.Errorf("%w: unsupported query parameter", vm.ErrInvalidInput)
		}
		if len(entries) != 1 || entries[0] == "" {
			return vm.ListOptions{}, fmt.Errorf("%w: %s must have exactly one integer value", vm.ErrInvalidInput, name)
		}
		// Reject signs, whitespace, decimals and other non-decimal characters.
		for _, ch := range entries[0] {
			if ch < '0' || ch > '9' {
				return vm.ListOptions{}, fmt.Errorf("%w: %s must be a non-negative integer", vm.ErrInvalidInput, name)
			}
		}
		n, err := strconv.ParseInt(entries[0], 10, 32)
		if err != nil {
			return vm.ListOptions{}, fmt.Errorf("%w: %s is out of range", vm.ErrInvalidInput, name)
		}
		if name == "limit" {
			options.Limit = int(n)
		} else {
			options.Offset = int(n)
		}
	}
	return options, nil
}
