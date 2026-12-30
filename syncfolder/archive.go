package syncfolder

import (
	"archive/zip"
	"context"
	"crypto/sha1" // #nosec G505 -- hashes a local path into a stable folder name, not for security.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
)

type PreparedAppBundle struct {
	AppPath, CacheIdentityPath, ArchivePath string
	IsArchive                               bool
}

func PrepareAppBundlePath(input string) (PreparedAppBundle, error) {
	absolute, err := filepath.Abs(input)
	if err != nil {
		return PreparedAppBundle{}, err
	}
	stat, err := os.Stat(absolute)
	if err != nil {
		return PreparedAppBundle{}, err
	}
	if stat.IsDir() {
		return PreparedAppBundle{AppPath: absolute, CacheIdentityPath: absolute}, nil
	}
	if !stat.Mode().IsRegular() {
		return PreparedAppBundle{}, fmt.Errorf("the path is neither an app bundle directory nor a ZIP/IPA archive: %s", input)
	}
	return ExtractAppArchiveToStablePath(absolute)
}

func unsafeArchivePath(name string) bool {
	if strings.ContainsRune(name, 0) || strings.HasPrefix(name, "/") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return true
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func ExtractAppArchiveToStablePath(input string) (PreparedAppBundle, error) {
	absolute, err := filepath.Abs(input)
	if err != nil {
		return PreparedAppBundle{}, err
	}
	reader, err := zip.OpenReader(absolute)
	if err != nil {
		return PreparedAppBundle{}, fmt.Errorf("the path is not a valid app bundle directory or ZIP/IPA archive: %s: %w", input, err)
	}
	defer reader.Close()
	apps := map[string]bool{}
	for _, entry := range reader.File {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		if unsafeArchivePath(name) {
			return PreparedAppBundle{}, fmt.Errorf("ZIP entry has an unsafe path: %s", entry.Name)
		}
		if strings.HasSuffix(name, "/") || !strings.HasPrefix(name, "Payload/") {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(name, "Payload/"), "/")
		if len(parts) < 2 || !strings.HasSuffix(parts[0], ".app") {
			continue
		}
		apps[parts[0]] = apps[parts[0]] || strings.Join(parts[1:], "/") == "Info.plist"
	}
	if len(apps) != 1 {
		return PreparedAppBundle{}, fmt.Errorf("ZIP/IPA archive must contain exactly one Payload/*.app bundle; found %d", len(apps))
	}
	var appName string
	for name, hasPlist := range apps {
		if !hasPlist {
			return PreparedAppBundle{}, fmt.Errorf("ZIP/IPA archive app bundle is missing Info.plist: Payload/%s/Info.plist", name)
		}
		appName = name
	}
	hash := sha1.Sum([]byte(absolute)) // #nosec G401 -- hashes the archive path into a stable folder name, not for security.
	base := strings.TrimSuffix(filepath.Base(absolute), filepath.Ext(absolute))
	base = strings.Trim(regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(base, "-"), "-")
	if base == "" {
		base = "app"
	}
	root := filepath.Join(os.TempDir(), "limrun-sync-app-"+base+"-"+hex.EncodeToString(hash[:6]))
	if stat, e := os.Lstat(root); e == nil && (!stat.IsDir() || stat.Mode()&os.ModeSymlink != 0) {
		if err = os.RemoveAll(root); err != nil {
			return PreparedAppBundle{}, err
		}
	}
	appPath := filepath.Join(root, "Extracted.app")
	if err = os.RemoveAll(appPath); err != nil {
		return PreparedAppBundle{}, err
	}
	if err = os.MkdirAll(appPath, 0755); err != nil {
		return PreparedAppBundle{}, err
	}
	if err = extractAppEntries(reader.File, "Payload/"+appName+"/", appPath); err != nil {
		// A refused archive may already have written links that leave the bundle.
		return PreparedAppBundle{}, errors.Join(err, os.RemoveAll(appPath))
	}
	return PreparedAppBundle{AppPath: appPath, CacheIdentityPath: absolute, ArchivePath: absolute, IsArchive: true}, nil
}

// extractAppEntries unpacks the entries under prefix into appPath, an empty
// directory. The archive may come from someone else, so nothing in it may be
// written outside appPath. Symlinks are created last and never replace an
// entry, so every directory, file and link is created under directories this
// function made. The os.Root refuses a path that leaves appPath regardless.
func extractAppEntries(files []*zip.File, prefix, appPath string) error {
	root, err := os.OpenRoot(appPath)
	if err != nil {
		return err
	}
	defer root.Close()
	type linkEntry struct {
		entry     *zip.File
		name, rel string
	}
	var links []linkEntry
	for _, entry := range files {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		rel, ok := strings.CutPrefix(name, prefix)
		if !ok || rel == "" {
			continue
		}
		rel = filepath.Clean(filepath.FromSlash(rel))
		mode := entry.Mode()
		perm := mode.Perm()
		if strings.HasSuffix(name, "/") {
			if perm == 0 {
				perm = 0755
			}
			// The owner keeps access whatever the archive says: the entries
			// below still have to be written, checked and synced.
			if err = root.MkdirAll(rel, perm|0700); err != nil {
				return err
			}
			continue
		}
		if err = root.MkdirAll(filepath.Dir(rel), 0755); err != nil {
			return err
		}
		if mode&os.ModeSymlink != 0 {
			links = append(links, linkEntry{entry, name, rel})
			continue
		}
		if perm == 0 {
			perm = 0644
		}
		in, err := entry.Open()
		if err != nil {
			return err
		}
		out, err := root.OpenFile(rel, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in) // #nosec G110 -- unpacks the caller's own local app archive, not downloaded data.
		in.Close()
		if err = errors.Join(err, out.Close()); err != nil {
			return err
		}
		if err = root.Chmod(rel, perm); err != nil {
			return err
		}
	}
	for _, link := range links {
		in, err := link.entry.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(in)
		in.Close()
		if err != nil {
			return err
		}
		target := string(data)
		if filepath.IsAbs(target) || !filepath.IsLocal(filepath.Join(filepath.Dir(link.rel), target)) {
			return fmt.Errorf("ZIP/IPA symlink escapes app bundle: %s -> %s", link.name, target)
		}
		if err = root.Symlink(target, link.rel); err != nil {
			return err
		}
	}
	// Each target above is checked as written, which misses a link that leaves
	// the bundle only through another link.
	for _, link := range links {
		within, err := linkStaysWithin(root, link.rel)
		if err != nil {
			return err
		}
		if !within {
			return fmt.Errorf("ZIP/IPA symlink escapes app bundle: %s", link.name)
		}
	}
	return nil
}

// linkStaysWithin follows the symlink at rel the way the kernel would and
// reports whether every step stays inside root. A path that stops at a missing
// entry stays inside, because nothing can be reached through it. root.Stat
// cannot answer this: it gives up after far fewer links than the kernel.
func linkStaysWithin(root *os.Root, rel string) (bool, error) {
	current := filepath.Dir(rel)
	pending := []string{filepath.Base(rel)}
	followed := 0
	for len(pending) > 0 {
		part := pending[0]
		pending = pending[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if current == "." {
				return false, nil
			}
			current = filepath.Dir(current)
			continue
		}
		next := filepath.Join(current, part)
		stat, err := root.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if stat.Mode()&os.ModeSymlink == 0 {
			current = next
			continue
		}
		// The kernel gives up after 40 links.
		if followed++; followed > 40 {
			return false, nil
		}
		target, err := root.Readlink(next)
		if err != nil {
			return false, err
		}
		if filepath.IsAbs(target) {
			return false, nil
		}
		pending = append(strings.Split(filepath.ToSlash(target), "/"), pending...)
	}
	return true, nil
}

type ArchiveWatchOptions struct {
	Log         func(string, string)
	OnExtracted func() error
}
type ArchiveWatcher struct {
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func (w *ArchiveWatcher) Close() error { w.once.Do(w.cancel); <-w.done; return nil }

func WatchAppArchive(ctx context.Context, archivePath string, opts ArchiveWatchOptions) (*ArchiveWatcher, error) {
	absolute, err := filepath.Abs(archivePath)
	if err != nil {
		return nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err = w.Add(filepath.Dir(absolute)); err != nil {
		w.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	watcher := &ArchiveWatcher{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(watcher.done)
		defer w.Close()
		var timer *time.Timer
		var tick <-chan time.Time
		var active <-chan error
		queued := false
		start := func() {
			if active != nil {
				queued = true
				return
			}
			result := make(chan error, 1)
			active = result
			go func() {
				var previous os.FileInfo
				deadline := time.Now().Add(10 * time.Second)
				for time.Now().Before(deadline) && ctx.Err() == nil {
					stat, e := os.Stat(absolute)
					if e != nil && !os.IsNotExist(e) {
						result <- e
						return
					}
					if e == nil && stat.Mode().IsRegular() {
						if previous != nil && previous.Size() == stat.Size() && previous.ModTime() == stat.ModTime() {
							_, e = ExtractAppArchiveToStablePath(absolute)
							if e == nil && opts.OnExtracted != nil {
								e = opts.OnExtracted()
							}
							result <- e
							return
						}
						previous = stat
					} else {
						previous = nil
					}
					select {
					case <-ctx.Done():
						result <- nil
						return
					case <-time.After(100 * time.Millisecond):
					}
				}
				result <- fmt.Errorf("ZIP/IPA archive did not become readable after change: %s", absolute)
			}()
		}
		for {
			select {
			case <-ctx.Done():
				if timer != nil {
					timer.Stop()
				}
				if active != nil {
					<-active
				}
				return
			case event, ok := <-w.Events:
				if !ok {
					return
				}
				if event.Name != absolute {
					continue
				}
				if timer != nil {
					timer.Stop()
				}
				timer = time.NewTimer(500 * time.Millisecond)
				tick = timer.C
			case err := <-w.Errors:
				if err != nil && opts.Log != nil {
					opts.Log("error", err.Error())
				}
			case <-tick:
				tick = nil
				start()
			case err := <-active:
				active = nil
				if err != nil && opts.Log != nil {
					opts.Log("error", err.Error())
				}
				if queued {
					queued = false
					start()
				}
			}
		}
	}()
	return watcher, nil
}
