//go:build !darwin && !dragonfly && !freebsd && !illumos && !linux && !netbsd && !openbsd

package musehood

import "os"

// Platform ini tidak punya flock di syscall stdlib (mis. Windows,
// Plan 9, Solaris, AIX), jadi kunci direktori data tidak ditegakkan
// di sini. Buka direktori tetap jalan; dua proses pada direktori
// yang sama di platform ini tetap bisa bertabrakan seperti sebelum
// kunci ini ada.
func lockFileExclusive(f *os.File) error { return nil }

// unlockFile tidak berbuat apa-apa di platform tanpa flock.
func unlockFile(f *os.File) error { return nil }
