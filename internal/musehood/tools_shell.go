package musehood

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// parseShellDirectives memisahkan baris direktif awalan run_shell
// ("project:<nama>" diabaikan — shell selalu di folder sandbox,
// "timeout:<detik>", "workdir:<subfolder>") dari perintahnya. Gaya
// parameter shell OpenCode / bash oh-my-pi.
func parseShellDirectives(arg string) (command string, timeoutSec int, workdir string) {
	timeoutSec = 120
	rest := arg
	for {
		first, remainder, found := strings.Cut(rest, "\n")
		line := strings.TrimSpace(first)
		switch {
		case strings.HasPrefix(line, "project:"):
		case strings.HasPrefix(line, "timeout:"):
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "timeout:"))); err == nil {
				timeoutSec = n
			}
		case strings.HasPrefix(line, "workdir:"):
			workdir = strings.TrimSpace(strings.TrimPrefix(line, "workdir:"))
		default:
			return rest, timeoutSec, workdir
		}
		if !found {
			return "", timeoutSec, workdir
		}
		rest = remainder
	}
}

// clampShellTimeout membatasi timeout shell ke 1-600 detik; nilai
// <= 0 memakai bawaan 120 detik (tidak pernah tanpa batas, demi
// keamanan sandbox — berbeda dari oh-my-pi yang mengizinkan 0 =
// tanpa deadline).
func clampShellTimeout(sec int) time.Duration {
	if sec <= 0 {
		sec = 120
	}
	if sec > 600 {
		sec = 600
	}
	return time.Duration(sec) * time.Second
}

// cleanShellWorkdir memvalidasi workdir shell: harus path relatif
// yang tetap di dalam folder sandbox. Mengembalikan "" untuk akar.
func cleanShellWorkdir(workdir string) (string, error) {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" || workdir == "." {
		return "", nil
	}
	if filepath.IsAbs(workdir) || strings.HasPrefix(workdir, "/") || strings.HasPrefix(workdir, "\\") {
		return "", fmt.Errorf("workdir harus relatif terhadap folder kerja sandbox")
	}
	clean := filepath.Clean(workdir)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("workdir keluar dari folder kerja sandbox")
	}
	return clean, nil
}
