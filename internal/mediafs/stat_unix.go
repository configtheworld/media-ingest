//go:build linux || darwin

package mediafs

import (
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// FreeBytes returns the bytes available to unprivileged users on the file
// system holding rel, or -1 if unknown.
func (f *FS) FreeBytes(rel string) int64 {
	if CheckRel(rel) != nil {
		return -1
	}
	r, rel := f.resolve(rel)
	rootPath := f.rootPath
	if e, ok := f.extraOf(r); ok {
		rootPath = e.path
	}
	var st unix.Statfs_t
	if err := unix.Statfs(filepath.Join(rootPath, filepath.FromSlash(dotIfEmpty(rel))), &st); err != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize) //nolint:gosec // overflows only beyond 8 EiB free
}

// SameDevice reports whether two directories are on the same file system.
func (f *FS) SameDevice(a, b string) (bool, error) {
	da, err := f.dev(a)
	if err != nil {
		return false, err
	}
	db, err := f.dev(b)
	if err != nil {
		return false, err
	}
	return da == db, nil
}

func (f *FS) dev(rel string) (uint64, error) {
	r, rel := f.resolve(rel)
	fi, err := r.Stat(dotIfEmpty(rel))
	if err != nil {
		return 0, err
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev), nil //nolint:unconvert,gosec // int32 on darwin; only compared for equality
	}
	return 0, os.ErrInvalid
}

// extraOf returns the extra root behind r, if any.
func (f *FS) extraOf(r *os.Root) (*extraRoot, bool) {
	for _, e := range f.extras {
		if e.r == r {
			return e, true
		}
	}
	return nil, false
}
