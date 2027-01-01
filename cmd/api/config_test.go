package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "value")
	t.Setenv("CONFIG_TEST", "compose")
	t.Setenv("CONFIG_TEST_FILE", "")
	if value, err := setting("CONFIG_TEST"); err != nil || value != "compose" {
		t.Fatal("environment input failed")
	}
	t.Setenv("CONFIG_TEST_FILE", path)
	if _, err := setting("CONFIG_TEST"); err == nil {
		t.Fatal("two sources accepted")
	}
	t.Setenv("CONFIG_TEST", "")
	if _, err := setting("CONFIG_TEST"); err == nil {
		t.Fatal("missing file accepted")
	}
	if err := os.WriteFile(path, []byte("mounted\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if value, err := setting("CONFIG_TEST"); err != nil || value != "mounted" {
		t.Fatal("file input failed")
	}
}
