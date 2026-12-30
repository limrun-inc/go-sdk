// Package pull writes what an instance returns for a pull into a local path:
// a file as it is, or a folder sent as a tar, unpacked.
package pull

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// TarContentType is the Content-Type of a folder sent as a tar.
const TarContentType = "application/x-tar"

// CompressionHeader says a pull's body is compressed, "zstd" being the one
// value. A pull asks for it with compression=zstd; a server that predates it
// sends neither the header nor a compressed body. It is not Content-Encoding,
// so no HTTP client decodes the body on its own.
const CompressionHeader = "X-Limrun-Compression"

// Query is the query a pull adds to its URL: a folder as a tar, compressed.
const Query = "archive=tar&compression=zstd"

// Result is what a pull wrote.
type Result struct {
	// Path is the absolute local path of the file or folder written.
	Path string
	// IsDirectory is true when the remote was a folder, unpacked into Path.
	IsDirectory bool
}

// Target returns the local path a pull of remote into local writes to: local,
// or remote's base name inside local when local is an existing folder.
func Target(remote, local string) (string, error) {
	return TargetNamed(path.Base(strings.TrimRight(remote, "/")), remote, local)
}

// TargetNamed is Target for a remote whose base name the caller read, as a
// guest whose paths take other separators needs.
func TargetNamed(name, remote, local string) (string, error) {
	if local == "" {
		return "", errors.New("the local path must not be empty")
	}
	target, err := filepath.Abs(local)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return target, nil
	}
	if name == "" || name == "." || name == ".." || name == "/" || name == "~" || !filepath.IsLocal(name) {
		return "", fmt.Errorf("%s is a folder and %q has no name to put inside it; pass the local path to write to", target, remote)
	}
	return filepath.Join(target, name), nil
}

// Save writes a pull's response body to target: it unpacks a tar into the
// folder target, and writes anything else to the file target, through a
// temporary file it renames into place. A body the header says is
// zstd-compressed is decompressed first.
func Save(body io.Reader, header http.Header, target string) (*Result, error) {
	switch c := header.Get(CompressionHeader); c {
	case "":
	case "zstd":
		decoder, err := zstd.NewReader(body)
		if err != nil {
			return nil, err
		}
		defer decoder.Close()
		body = decoder
	default:
		return nil, fmt.Errorf("the pull's body is compressed with %q, which this SDK cannot read", c)
	}
	media, _, _ := mime.ParseMediaType(header.Get("Content-Type"))
	if media == TarContentType {
		// #nosec G301 -- creates the caller's chosen pull destination with normal folder permissions.
		if err := os.MkdirAll(target, 0o755); err != nil {
			return nil, err
		}
		if err := Unpack(body, target); err != nil {
			return nil, err
		}
		return &Result{Path: target, IsDirectory: true}, nil
	}
	if err := WriteFile(body, target, 0o644); err != nil {
		return nil, err
	}
	return &Result{Path: target}, nil
}

// WriteFile streams body to target. An earlier file stays as it was when the transfer fails.
// Mode 0 leaves the permissions to the umask, as os.Create does.
func WriteFile(body io.Reader, target string, mode os.FileMode) error {
	dir := filepath.Dir(target)
	// #nosec G301 -- creates the parent folder of the caller's chosen pull destination.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	create := mode
	if mode == 0 {
		create = 0o666
	}
	// Unlike os.CreateTemp, this lets the umask narrow the permissions.
	name := filepath.Join(dir, fmt.Sprintf(".lim-pull-%d-%d", os.Getpid(), rand.Uint64()))
	temp, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, create) // #nosec G304 -- a new file beside the caller's chosen pull destination.
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = io.Copy(temp, body)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if mode != 0 {
		if err = os.Chmod(temp.Name(), mode); err != nil {
			return err
		}
	}
	return os.Rename(temp.Name(), target)
}

// ReplaceFile streams body to target like WriteFile, but follows a symlink and keeps the permissions
// of the file it replaces. The rename needs write access to the folder as well as to the file.
func ReplaceFile(body io.Reader, target string) error {
	// Opening the file first refuses a read-only one, which a rename would replace.
	f, err := os.OpenFile(target, os.O_WRONLY, 0) // #nosec G304 -- writes to the local path the caller asked to download into.
	if errors.Is(err, fs.ErrNotExist) {
		return createFile(body, target)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		// A device or a pipe, such as /dev/null, is written to; a rename would replace it.
		_, err = io.Copy(f, body)
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if target, err = filepath.EvalSymlinks(target); err != nil {
		return err
	}
	return WriteFile(body, target, info.Mode().Perm())
}

// createFile streams body to a target that does not exist, or that is a symlink to such a file.
func createFile(body io.Reader, target string) error {
	link, err := os.Readlink(target)
	if err != nil {
		return WriteFile(body, target, 0)
	}
	if !filepath.IsAbs(link) {
		dir, err := filepath.EvalSymlinks(filepath.Dir(target))
		if err != nil {
			return err
		}
		link = filepath.Join(dir, link)
	}
	return ReplaceFile(body, link)
}

// Unpack extracts a tar into dir, an existing folder. Entries are relative to
// dir: an absolute name or a name with a ".." component fails the unpack.
// Symlinks keep their targets, as tar keeps them, wherever they point: they are
// created after every file and folder, and nothing is written through a
// symlink, so a target outside dir is never written to. Entries other than
// files, folders and symlinks are skipped.
func Unpack(r io.Reader, dir string) error {
	type link struct{ name, target string }
	type folder struct {
		path  string
		mode  fs.FileMode
		mtime time.Time
	}
	var links []link
	var folders []folder
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading the tar: %w", err)
		}
		name, err := entryName(hdr.Name)
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := makeDirs(dir, name); err != nil {
				return err
			}
			folders = append(folders, folder{dst, hdr.FileInfo().Mode().Perm(), hdr.ModTime})
		case tar.TypeReg:
			if err := makeDirs(dir, path.Dir(name)); err != nil {
				return err
			}
			if err := writeEntry(dst, tr, hdr.FileInfo().Mode().Perm(), hdr.ModTime); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if hdr.Linkname == "" {
				return fmt.Errorf("the tar has a symlink %q without a target", name)
			}
			links = append(links, link{name, hdr.Linkname})
		}
	}
	for _, l := range links {
		if err := makeDirs(dir, path.Dir(l.name)); err != nil {
			return err
		}
		dst := filepath.Join(dir, filepath.FromSlash(l.name))
		if err := removeEntry(dst); err != nil {
			return err
		}
		if err := os.Symlink(filepath.FromSlash(l.target), dst); err != nil {
			return err
		}
	}
	// Folders get their modes and times last, as writing into them changes
	// their times and a read-only folder could not be written into.
	for i := len(folders) - 1; i >= 0; i-- {
		f := folders[i]
		if err := os.Chmod(f.path, f.mode|0o700); err != nil {
			return err
		}
		if !f.mtime.IsZero() {
			_ = os.Chtimes(f.path, f.mtime, f.mtime)
		}
	}
	return nil
}

// entryName returns a tar entry's name as a clean relative slash path, "" for
// the root itself, or an error when it would land outside the root.
func entryName(raw string) (string, error) {
	if path.IsAbs(raw) || filepath.IsAbs(raw) {
		return "", fmt.Errorf("the tar has an absolute entry %q", raw)
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." {
			return "", fmt.Errorf("the tar has an entry outside its folder: %q", raw)
		}
	}
	name := path.Clean(raw)
	if name == "." {
		return "", nil
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("the tar has an entry outside its folder: %q", raw)
	}
	return name, nil
}

// makeDirs creates the folders of rel under root, one component at a time,
// and fails when one of them is a symlink or a file.
func makeDirs(root, rel string) error {
	if rel == "." || rel == "" {
		return nil
	}
	current := root
	for _, part := range strings.Split(rel, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			// #nosec G301 -- folders of a pulled tree get normal permissions under the caller's destination.
			if err := os.Mkdir(current, 0o755); err != nil {
				return err
			}
		case err != nil:
			return err
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("refusing to write through the symlink %s", current)
		case !info.IsDir():
			return fmt.Errorf("%s is a file, not a folder", current)
		}
	}
	return nil
}

// removeEntry removes a file or symlink at dst so a new entry takes its place
// rather than writing through it. A folder there is an error.
func removeEntry(dst string) error {
	info, err := os.Lstat(dst)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a folder, not a file", dst)
	}
	return os.Remove(dst)
}

func writeEntry(dst string, r io.Reader, mode fs.FileMode, mtime time.Time) error {
	if err := removeEntry(dst); err != nil {
		return err
	}
	// O_EXCL fails rather than follow a symlink that appeared at dst.
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode|0o200) // #nosec G304 -- entryName keeps dst inside dir and makeDirs refuses symlinked parents.
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if mode&0o200 == 0 {
		if err := os.Chmod(dst, mode); err != nil {
			return err
		}
	}
	if !mtime.IsZero() {
		_ = os.Chtimes(dst, mtime, mtime)
	}
	return nil
}
