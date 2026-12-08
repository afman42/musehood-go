//go:build darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd

package musehood

import (
	"errors"
	"os"
	"syscall"
)

// lockFileExclusive mengunci berkas dengan flock non-blocking.
// Gagal dengan errDataDirLocked bila proses lain memegang kunci.
func lockFileExclusive(f *os.File) error {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return errDataDirLocked
		}
		return err
	}
	return nil
}

// unlockFile melepas flock dari berkas.
func unlockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
