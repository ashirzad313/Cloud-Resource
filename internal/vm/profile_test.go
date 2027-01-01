package vm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigurationFailsClosed(t *testing.T) {
	b, err := os.ReadFile("../../config/provisioning.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "profile.json")
	t.Setenv("PROVISIONING_CONFIG", path)
	for _, bad := range []string{
		strings.Replace(string(b), EC2Region, "other", 1),
		strings.Replace(string(b), "t3.", "m5.", 1),
		strings.Replace(string(b), "gp3", "io2", 1),
		strings.Replace(string(b), "{", `{"public_ip":true,`, 1),
		string(b) + "{}",
	} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadProfile(); err == nil {
			t.Fatal("unsafe profile accepted")
		}
	}
}
