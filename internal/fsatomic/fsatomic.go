// Package fsatomic writes local files and folders so that a failure leaves
// what was there before. opm deletes or replaces a local file only when it can
// prove that it wrote it, or when the user asked for that file to be edited, so
// the calls that can destroy a file are kept in few places; this package is
// most of them.
//
// Nothing here decides whether a file may be replaced: that is the caller's
// question, and it must be answered before the first write.
package fsatomic

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxLinks bounds a chain of symbolic links, as the kernel does.
const maxLinks = 40

// Resolve returns the file behind path: path itself when it is no symbolic
// link, else the end of its chain of links. The end need not exist, so a
// dangling link resolves to the file it names.
func Resolve(path string) (string, error) {
	current := path
	for range maxLinks {
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return current, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return current, nil
		}
		target, err := os.Readlink(current)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			// Relative to the folder the link really is in, and not joined
			// with filepath.Join: a ".." must be taken after the links before
			// it, not from the text.
			parent, err := filepath.EvalSymlinks(filepath.Dir(current))
			if err != nil {
				return "", err
			}
			target = parent + string(filepath.Separator) + target
		}
		current = realFolder(target)
	}
	return "", fmt.Errorf("%s: too many levels of symbolic links", path)
}

// realFolder resolves the links in the folder part of path, when that folder
// exists.
func realFolder(path string) string {
	dir, base := filepath.Split(path)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Join(resolved, base)
}

// WriteFile puts data at path through a temporary file beside it and a rename,
// so path holds the old content or the new and never a part. A file that is
// already there keeps its mode; a new one gets perm, less the umask. A
// symbolic link at path is replaced, not followed: see Resolve. The folder of
// path must exist.
func WriteFile(path string, data []byte, perm fs.FileMode) (err error) {
	var keep fs.FileMode
	switch info, statErr := os.Lstat(path); {
	case statErr == nil && info.Mode().IsRegular():
		keep = info.Mode().Perm()
		perm = keep
	case statErr != nil && !errors.Is(statErr, fs.ErrNotExist):
		return fmt.Errorf("writing %s: %w", path, statErr)
	}

	// Not os.CreateTemp: it fixes the mode at 0600, and a new file must follow
	// the umask.
	tmp := filepath.Join(filepath.Dir(path), ".opm-write-"+strings.ToLower(rand.Text())+".tmp")
	if err := CreateNew(tmp, data, perm); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if keep != 0 {
		if err := os.Chmod(tmp, keep); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// CreateNew writes data to a file that must not exist yet. Anything at path,
// a dangling link included, fails with an error that matches fs.ErrExist.
func CreateNew(path string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// NewDir makes the folder dir in one step: fill writes into a staging folder
// beside it, named with prefix, which is then renamed onto dir. dir must not
// exist. On any error nothing remains at dir or beside it, and the parents the
// call created are removed when they are empty.
//
// An error of fill is returned as it is. rename is nil outside tests.
func NewDir(dir, prefix string, fill func(staging string) error, rename func(from, to string) error) (err error) {
	if rename == nil {
		rename = os.Rename
	}
	failed := func(err error) error { return fmt.Errorf("initializing %s: %w", dir, err) }

	abs, err := filepath.Abs(dir)
	if err != nil {
		return failed(err)
	}
	// dir may name parents that do not exist yet. os.Remove takes an empty
	// folder only, so what another process put there stays.
	missing := missingDirs(filepath.Dir(abs))
	defer func() {
		if err != nil {
			for _, created := range missing {
				_ = os.Remove(created)
			}
		}
	}()
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return failed(err)
	}
	staging, err := os.MkdirTemp(filepath.Dir(abs), prefix+filepath.Base(abs)+"-")
	if err != nil {
		return failed(err)
	}
	defer func() {
		if err != nil {
			if rmErr := os.RemoveAll(staging); rmErr != nil {
				err = errors.Join(err, fmt.Errorf("removing %s: %w", staging, rmErr))
			}
		}
	}()
	// MkdirTemp creates 0o700; the folder is a project tree, not a secret.
	if err := os.Chmod(staging, 0o755); err != nil {
		return failed(err)
	}

	if err := fill(staging); err != nil {
		return err
	}

	// A rename takes the place of an empty folder, so look again.
	if _, statErr := os.Lstat(abs); !errors.Is(statErr, fs.ErrNotExist) {
		return failed(errors.New("the directory appeared while initializing"))
	}
	if err := rename(staging, abs); err != nil {
		return failed(err)
	}
	return nil
}

// missingDirs lists dir and each of its parents that do not exist, deepest
// first.
func missingDirs(dir string) []string {
	var missing []string
	for {
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			return missing
		}
		missing = append(missing, dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			return missing
		}
		dir = parent
	}
}
