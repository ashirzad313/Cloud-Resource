package settings

import (
	"fmt"
	"os"
	"strings"
)

// A read-only file mount keeps secret values out of the Terraform plan and
// container configuration. Compose can still supply an environment variable.
func Value(name string) (string, error) {
	value := os.Getenv(name)
	path := os.Getenv(name + "_FILE")
	if path == "" {
		return value, nil
	}
	if value != "" {
		return "", fmt.Errorf("conflicting sources for %s", name)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 8192 {
		return "", fmt.Errorf("cannot read %s file", name)
	}
	value = strings.TrimRight(string(data), "\r\n")
	if value == "" {
		return "", fmt.Errorf("empty %s file", name)
	}
	return value, nil
}
