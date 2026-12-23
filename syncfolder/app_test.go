package syncfolder

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveStablePathAndUnsafeEntries(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "app.ipa")
	write := func(entries map[string]string) {
		f, e := os.Create(archive)
		if e != nil {
			t.Fatal(e)
		}
		w := zip.NewWriter(f)
		for name, content := range entries {
			entry, e := w.Create(name)
			if e != nil {
				t.Fatal(e)
			}
			entry.Write([]byte(content))
		}
		w.Close()
		f.Close()
	}
	write(map[string]string{"Payload/Test.app/Info.plist": "plist", "Payload/Test.app/old": "old"})
	first, e := PrepareAppBundlePath(archive)
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(filepath.Dir(first.AppPath))
	write(map[string]string{"Payload/Test.app/Info.plist": "new", "Payload/Test.app/new": "new"})
	second, e := PrepareAppBundlePath(archive)
	if e != nil {
		t.Fatal(e)
	}
	if first.AppPath != second.AppPath || second.CacheIdentityPath != archive {
		t.Fatalf("unstable path: %v %v", first, second)
	}
	if _, e = os.Stat(filepath.Join(first.AppPath, "old")); !os.IsNotExist(e) {
		t.Fatalf("old entry retained: %v", e)
	}
	write(map[string]string{"Payload/Test.app/Info.plist": "plist", "Payload/Test.app/../escape": "bad"})
	if _, e = PrepareAppBundlePath(archive); e == nil {
		t.Fatal("accepted traversal")
	}
}

type archiveEntry struct {
	name, content string
	link          bool
	perm          os.FileMode
}

func writeArchive(t *testing.T, archive string, entries []archiveEntry) {
	t.Helper()
	f, e := os.Create(archive)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name}
		header.SetMode(0644)
		if entry.perm != 0 {
			header.SetMode(entry.perm)
		}
		if entry.link {
			header.SetMode(os.ModeSymlink | 0777)
		}
		out, e := w.CreateHeader(header)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = out.Write([]byte(entry.content)); e != nil {
			t.Fatal(e)
		}
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
}

func TestArchiveRefusesChainedSymlinksLeavingBundle(t *testing.T) {
	// d/up points at the bundle root, so out leaves the bundle only through it.
	base := []archiveEntry{
		{name: "Payload/Evil.app/Info.plist", content: "plist"},
		{name: "Payload/Evil.app/d/up", content: "..", link: true},
	}
	out := archiveEntry{name: "Payload/Evil.app/out", content: "d/up/..", link: true}
	for name, entries := range map[string][]archiveEntry{
		"link alone":      {out},
		"dangling link":   {{name: "Payload/Evil.app/gone", content: "d/up/../missing", link: true}},
		"file below":      {out, {name: "Payload/Evil.app/out/planted.txt", content: "planted"}},
		"directory below": {out, {name: "Payload/Evil.app/out/planted/"}},
		"symlink below":   {out, {name: "Payload/Evil.app/out/planted", content: "Info.plist", link: true}},
	} {
		t.Run(name, func(t *testing.T) {
			archive := filepath.Join(t.TempDir(), "app.ipa")
			writeArchive(t, archive, []archiveEntry{{name: "Payload/Good.app/Info.plist", content: "plist"}})
			good, e := ExtractAppArchiveToStablePath(archive)
			if e != nil {
				t.Fatal(e)
			}
			stableRoot := filepath.Dir(good.AppPath)
			defer os.RemoveAll(stableRoot)
			writeArchive(t, archive, append(append([]archiveEntry{}, base...), entries...))
			if _, e = ExtractAppArchiveToStablePath(archive); e == nil {
				t.Fatal("accepted an archive whose links leave the bundle")
			}
			left, e := os.ReadDir(stableRoot)
			if e != nil || len(left) != 0 {
				t.Fatalf("refused archive left %v behind (%v)", left, e)
			}
		})
	}
}

func TestArchiveKeepsSymlinksInsideBundle(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "app.ipa")
	framework := "Payload/Linked.app/Frameworks/Lib.framework/"
	entries := []archiveEntry{
		{name: "Payload/Linked.app/Info.plist", content: "plist"},
		{name: framework + "Lib", content: "Versions/Current/Lib", link: true},
		{name: framework + "Versions/Current", content: "A", link: true},
		{name: framework + "Versions/A/Lib", content: "binary"},
		{name: framework + "Dangling", content: "missing", link: true},
		{name: "Payload/Linked.app/Locked/", perm: os.ModeDir | 0600},
		{name: "Payload/Linked.app/Locked/data", content: "locked"},
		{name: "Payload/Linked.app/IntoLocked", content: "Locked/data", link: true},
		{name: "Payload/Linked.app/hop0", content: "Info.plist", link: true},
	}
	// More links in one chain than os.Root follows.
	for hop := 1; hop <= 12; hop++ {
		entries = append(entries, archiveEntry{name: fmt.Sprintf("Payload/Linked.app/hop%d", hop), content: fmt.Sprintf("hop%d", hop-1), link: true})
	}
	writeArchive(t, archive, entries)
	app, e := ExtractAppArchiveToStablePath(archive)
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(filepath.Dir(app.AppPath))
	extracted := filepath.Join(app.AppPath, "Frameworks", "Lib.framework")
	if data, e := os.ReadFile(filepath.Join(extracted, "Lib")); e != nil || string(data) != "binary" {
		t.Fatalf("link chain reads %q (%v)", data, e)
	}
	if link, e := os.Readlink(filepath.Join(extracted, "Dangling")); e != nil || link != "missing" {
		t.Fatalf("dangling link reads %q (%v)", link, e)
	}
	for _, link := range []string{"IntoLocked", "hop12"} {
		if _, e := os.Stat(filepath.Join(app.AppPath, link)); e != nil {
			t.Fatalf("%s does not resolve: %v", link, e)
		}
	}
}

func TestSeedReconstructionReusesShiftedBlocks(t *testing.T) {
	seed := []byte("abcdefgh12345678ABCDEFGH87654321ijklmnopIJKLMNOPzz")
	hash := sha256.Sum256(seed)
	s := SeedSignature{Version: 1, BlockSize: 8, FileSize: int64(len(seed)), SHA256: hex.EncodeToString(hash[:])}
	for start := 0; start < len(seed); start += 8 {
		end := start + 8
		if end > len(seed) {
			end = len(seed)
		}
		block := seed[start:end]
		s.Blocks = append(s.Blocks, SeedSignatureBlock{WeakRollingChecksum(block), strongHash(block)})
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "local.apk")
	local := append([]byte("!"), seed...)
	copy(local[17:25], []byte("changed!"))
	os.WriteFile(source, local, 0644)
	output := filepath.Join(dir, "seed.apk")
	var downloaded int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing bearer")
		}
		if r.URL.Path == "/seed.sig" {
			json.NewEncoder(w).Encode(s)
			return
		}
		var from, to int
		if _, e := fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-%d", &from, &to); e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		downloaded += to - from + 1
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(seed)))
		w.WriteHeader(206)
		w.Write(seed[from : to+1])
	}))
	defer server.Close()
	result, e := ReconstructSeedFromLocalFiles(context.Background(), ReconstructSeedOptions{SignatureURL: server.URL + "/seed.sig", SeedURL: server.URL + "/seed", Token: "token", ExpectedSHA256: s.SHA256, SourcePaths: []string{source}, OutputPath: output})
	if e != nil {
		t.Fatal(e)
	}
	actual, e := os.ReadFile(output)
	if e != nil || !bytes.Equal(actual, seed) {
		t.Fatalf("reconstructed %q %v", actual, e)
	}
	if downloaded != 8 || result.MatchedBlocks != len(s.Blocks)-1 {
		t.Fatalf("result %+v bytes %d", result, downloaded)
	}
}
