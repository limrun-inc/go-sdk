//go:build unix

package pull

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestReplaceFileHonorsTheUmaskForANewFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "recording.mp4")
	defer syscall.Umask(syscall.Umask(0o077))
	if err := ReplaceFile(strings.NewReader("new"), target); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode())
	}
}
