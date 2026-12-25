package tunnel

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestADBStartEnablesBurstMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake adb is a shell script")
	}
	dir := t.TempDir()
	envFile := filepath.Join(dir, "env")
	fakeADB := filepath.Join(dir, "adb")
	script := "#!/bin/sh\necho \"$ADB_BURST_MODE\" > " + envFile + "\n"
	if err := os.WriteFile(fakeADB, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	adb, err := NewADB("ws://127.0.0.1:1/adb", "token", WithADBPath(fakeADB))
	if err != nil {
		t.Fatal(err)
	}
	defer adb.Close()
	if err := adb.Start(); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != "1" {
		t.Fatalf("adb connect ran with ADB_BURST_MODE=%q, want 1", strings.TrimSpace(string(got)))
	}
}
