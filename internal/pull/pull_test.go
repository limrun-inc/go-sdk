package pull

import (
	"archive/tar"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type tarEntry struct {
	name, body, link string
	dir              bool
	mode             int64
}

func makeTar(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: e.mode, ModTime: time.Unix(1700000000, 0)}
		switch {
		case e.dir:
			hdr.Typeflag = tar.TypeDir
		case e.link != "":
			hdr.Typeflag, hdr.Linkname = tar.TypeSymlink, e.link
		default:
			hdr.Typeflag, hdr.Size = tar.TypeReg, int64(len(e.body))
		}
		if hdr.Mode == 0 {
			hdr.Mode = 0o644
			if e.dir {
				hdr.Mode = 0o755
			}
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSaveUnpacksATar(t *testing.T) {
	target := filepath.Join(t.TempDir(), "out")
	archive := makeTar(t,
		tarEntry{name: "./", dir: true},
		// The symlink comes before its target; it is created after every file.
		tarEntry{name: "latest", link: "sub/deep/run.sh"},
		tarEntry{name: "sub/", dir: true},
		tarEntry{name: "sub/deep/run.sh", body: "#!/bin/sh", mode: 0o755},
		tarEntry{name: "top.txt", body: "top"},
		tarEntry{name: "sub/up", link: "../top.txt"},
	)
	got, err := Save(bytes.NewReader(archive), http.Header{"Content-Type": {"application/x-tar"}}, target)
	if err != nil {
		t.Fatal(err)
	}
	if *got != (Result{Path: target, IsDirectory: true}) {
		t.Errorf("result = %+v", got)
	}
	if readFile(t, filepath.Join(target, "sub/deep/run.sh")) != "#!/bin/sh" || readFile(t, filepath.Join(target, "top.txt")) != "top" {
		t.Error("file contents differ")
	}
	if info, _ := os.Stat(filepath.Join(target, "sub/deep/run.sh")); info.Mode().Perm()&0o100 == 0 {
		t.Errorf("mode = %v, want executable", info.Mode())
	}
	if info, _ := os.Stat(filepath.Join(target, "top.txt")); !info.ModTime().Equal(time.Unix(1700000000, 0)) {
		t.Errorf("mtime = %v", info.ModTime())
	}
	for name, want := range map[string]string{"latest": "sub/deep/run.sh", "sub/up": "../top.txt"} {
		link, err := os.Readlink(filepath.Join(target, name))
		if err != nil || link != want {
			t.Errorf("%s -> %q, %v; want %q", name, link, err, want)
		}
	}
	if readFile(t, filepath.Join(target, "latest")) != "#!/bin/sh" {
		t.Error("latest does not resolve")
	}
}

func TestSaveWritesAFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "a", "b.txt")
	got, err := Save(strings.NewReader("hello"), http.Header{"Content-Type": {"application/octet-stream"}}, target)
	if err != nil {
		t.Fatal(err)
	}
	if *got != (Result{Path: target}) || readFile(t, target) != "hello" {
		t.Errorf("result = %+v", got)
	}
	// A second pull replaces the file, and a symlink at the target is replaced, not followed.
	other := filepath.Join(t.TempDir(), "other")
	os.WriteFile(other, []byte("keep"), 0o644)
	os.Remove(target)
	os.Symlink(other, target)
	if _, err := Save(strings.NewReader("again"), http.Header{}, target); err != nil {
		t.Fatal(err)
	}
	if readFile(t, target) != "again" || readFile(t, other) != "keep" {
		t.Error("the pull wrote through the symlink")
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

func TestUnpackRejectsEntriesOutsideTheFolder(t *testing.T) {
	for name, entry := range map[string]tarEntry{
		"dot-dot":         {name: "../evil", body: "x"},
		"nested dot-dot":  {name: "a/../../evil", body: "x"},
		"absolute":        {name: "/tmp/evil", body: "x"},
		"dot-dot dir":     {name: "../d/", dir: true},
		"dot-dot symlink": {name: "../l", link: "x"},
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			dir := filepath.Join(parent, "out")
			os.Mkdir(dir, 0o755)
			if err := Unpack(bytes.NewReader(makeTar(t, entry)), dir); err == nil {
				t.Fatal("want an error")
			}
			entries, _ := os.ReadDir(parent)
			if len(entries) != 1 {
				t.Errorf("something was written outside: %v", entries)
			}
		})
	}
}

func TestUnpackRefusesToWriteThroughSymlinks(t *testing.T) {
	outside := t.TempDir()
	dir := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	err := Unpack(bytes.NewReader(makeTar(t, tarEntry{name: "sub/file", body: "x"})), dir)
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v", err)
	}
	// A symlink in the tar does not let a later entry write through it either.
	err = Unpack(bytes.NewReader(makeTar(t, tarEntry{name: "l", link: "."}, tarEntry{name: "l/x", link: "y"})), t.TempDir())
	if err == nil {
		t.Fatal("want an error for a symlink inside a symlink")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("wrote outside: %v", entries)
	}
	// A file at a path the tar replaces is replaced rather than written through.
	victim := filepath.Join(outside, "victim")
	os.WriteFile(victim, []byte("keep"), 0o644)
	dir = t.TempDir()
	os.Symlink(victim, filepath.Join(dir, "f"))
	if err := Unpack(bytes.NewReader(makeTar(t, tarEntry{name: "f", body: "new"})), dir); err != nil {
		t.Fatal(err)
	}
	if readFile(t, victim) != "keep" || readFile(t, filepath.Join(dir, "f")) != "new" {
		t.Error("the unpack wrote through an existing symlink")
	}
}

func TestTarget(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	os.WriteFile(file, nil, 0o644)
	for _, tc := range []struct{ remote, local, want string }{
		{"sync/app", dir, filepath.Join(dir, "app")},
		{"sync/app/", dir, filepath.Join(dir, "app")},
		{"/Users/limrun/x.log", file, file},
		{"x", filepath.Join(dir, "new"), filepath.Join(dir, "new")},
	} {
		got, err := Target(tc.remote, tc.local)
		if err != nil || got != tc.want {
			t.Errorf("Target(%q, %q) = %q, %v; want %q", tc.remote, tc.local, got, err, tc.want)
		}
	}
	for _, remote := range []string{"~", "/", "..", ""} {
		if _, err := Target(remote, dir); err == nil {
			t.Errorf("Target(%q, dir) wants an error", remote)
		}
	}
}

func TestUnpackKeepsLinksThatPointAnywhere(t *testing.T) {
	dir := t.TempDir()
	tarball := makeTar(t,
		tarEntry{name: "abs", link: "/etc/hosts"},
		tarEntry{name: "a/up", link: "../../outside"},
		tarEntry{name: "a/f", body: "x"},
	)
	if err := Unpack(bytes.NewReader(tarball), dir); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"abs": "/etc/hosts", "a/up": "../../outside"} {
		got, err := os.Readlink(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || got != want {
			t.Errorf("%s -> %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestReplaceFileKeepsTheEarlierFileWhenTheTransferFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "recording.mp4")
	if err := os.WriteFile(target, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err := ReplaceFile(broken, target); err == nil {
		t.Fatal("ReplaceFile returned no error")
	}
	if got, _ := os.ReadFile(target); string(got) != "previous" {
		t.Fatalf("file = %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left %d entries behind", len(entries))
	}
}

func TestReplaceFileKeepsPermissionsAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "recording.mp4"), filepath.Join(dir, "latest.mp4")
	if err := os.WriteFile(target, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(strings.NewReader("new"), link); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(target); string(got) != "new" {
		t.Fatalf("file = %q", got)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced")
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode())
	}
}

func TestReplaceFileWritesToADevice(t *testing.T) {
	if err := ReplaceFile(strings.NewReader("new"), os.DevNull); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceFileCreatesTheFileASymlinkPointsAt(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "latest.mp4")
	if err := os.Symlink("recording.mp4", link); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(strings.NewReader("new"), link); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "recording.mp4")); string(got) != "new" {
		t.Fatalf("file = %q", got)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced")
	}
}

func TestReplaceFileRefusesAReadOnlyFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "recording.mp4")
	if err := os.WriteFile(target, []byte("previous"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(strings.NewReader("new"), target); !os.IsPermission(err) {
		t.Fatalf("err = %v", err)
	}
}
