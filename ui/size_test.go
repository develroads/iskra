package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestSize: what the questions and a flow add to a program that prints, both stripped, is within the bound.
func TestSize(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	const bound = 600_000
	dir := t.TempDir()
	prints := filepath.Join(dir, "prints.go")
	if err := os.WriteFile(prints, []byte("package main\n\nimport \"os\"\n\nfunc main() { os.Stdout.WriteString(\"hello\\n\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	size := func(what string) int64 {
		out := filepath.Join(dir, "out")
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, what)
		// one platform, so that the bound means the same on every machine
		cmd.Env = append(os.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0", "GOFLAGS=")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", what, err, b)
		}
		st, err := os.Stat(out)
		if err != nil {
			t.Fatal(err)
		}
		return st.Size()
	}
	least, all := size(prints), size("./testdata/zestnew")
	t.Logf("a program that prints: %d bytes; zest new: %d, %d more", least, all, all-least)
	if all-least > bound {
		t.Errorf("zest new adds %d bytes to a program that prints, over %d", all-least, bound)
	}
}
