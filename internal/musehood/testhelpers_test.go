package musehood

import (
	"testing"
	"time"
)

// waitFor menunggu sampai cond benar, memeriksa berkala sampai batas
// 15 detik. Dipakai tes sebagai pengganti time.Sleep tetap: tes
// lanjut begitu keadaan tercapai, dan gagal jelas bila tidak.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	waitForTimeout(t, what, 15*time.Second, cond)
}

// waitForTimeout sama seperti waitFor dengan batas waktu sendiri.
func waitForTimeout(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout menunggu: %s", what)
}
