package musehood

import "net/http"

// healthz adalah endpoint publik untuk monitoring uptime eksternal
// (launch-checks): tanpa PIN/sesi, hanya mengembalikan status dan versi
// aplikasi — tidak ada data lain yang bocor. Host tetap melewati
// validateHost (TRUSTED_HOSTS) seperti semua permintaan.
func (a *App) healthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		a.writeJSON(w, r, 0, nil, problem(http.StatusMethodNotAllowed, "Metode tidak diizinkan untuk endpoint ini."))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	a.writeJSON(w, r, http.StatusOK, mustJSON(map[string]string{"status": "ok", "version": a.version}), nil)
}
