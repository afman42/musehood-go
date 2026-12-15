package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"musehood-go/internal/musehood"
)

//go:embed all:frontend/build
var frontendFiles embed.FS

// version diisi saat build rilis lewat -ldflags "-X main.version=v1.5.0".
var version = "dev"

type config struct {
	host           string
	port           int
	dataDir        string
	trustedHosts   string
	trustedProxies string
	showVersion    bool
}

// parseConfig membaca flag CLI; flag mengalahkan env, env mengalahkan bawaan.
func parseConfig(args []string, getenv func(string) string) (config, error) {
	envOr := func(key, fallback string) string {
		if value := getenv(key); value != "" {
			return value
		}
		return fallback
	}
	flags := flag.NewFlagSet("musehood-go", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	host := flags.String("host", envOr("HOST", "127.0.0.1"), "host untuk mendengarkan (kosongkan untuk semua antarmuka)")
	port := flags.Int("port", 3001, "port untuk mendengarkan")
	dataDir := flags.String("data-dir", getenv("DATA_DIR"), "direktori data runtime (bawaan: direktori kerja)")
	trustedHosts := flags.String("trusted-hosts", getenv("TRUSTED_HOSTS"), "host tambahan yang dipercaya, dipisahkan koma (hostname, IP, *.domain, atau * untuk semua host; port diabaikan)")
	trustedProxies := flags.String("trusted-proxies", getenv("TRUSTED_PROXIES"), "IP/CIDR proxy yang header X-Forwarded-For/Proto-nya dipercaya, dipisahkan koma (kosong = loopback saja)")
	showVersion := flags.Bool("version", false, "tampilkan versi lalu keluar")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	portFromFlag := false
	flags.Visit(func(f *flag.Flag) { portFromFlag = portFromFlag || f.Name == "port" })
	if !portFromFlag && !*showVersion {
		if raw := getenv("PORT"); raw != "" {
			number, err := strconv.Atoi(raw)
			if err != nil || number < 1 || number > 65535 {
				return config{}, errors.New("PORT harus berupa angka 1–65535")
			}
			*port = number
		}
	}
	if portFromFlag && (*port < 1 || *port > 65535) {
		return config{}, errors.New("port harus berupa angka 1–65535")
	}
	return config{
		host:           *host,
		port:           *port,
		dataDir:        *dataDir,
		trustedHosts:   *trustedHosts,
		trustedProxies: *trustedProxies,
		showVersion:    *showVersion,
	}, nil
}

func run() error {
	cfg, err := parseConfig(os.Args[1:], os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if cfg.showVersion {
		fmt.Printf("musehood-go %s\n", version)
		return nil
	}

	frontend, err := fs.Sub(frontendFiles, "frontend/build")
	if err != nil {
		return errors.New("aset frontend tidak dapat dimuat")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(cfg.host, strconv.Itoa(cfg.port)))
	if err != nil {
		return fmt.Errorf("alamat %s tidak dapat dibuka: %w", net.JoinHostPort(cfg.host, strconv.Itoa(cfg.port)), err)
	}
	defer listener.Close()

	app, err := musehood.New(musehood.Options{
		DataDir: cfg.dataDir, Frontend: frontend, TrustedHosts: cfg.trustedHosts, TrustedProxies: cfg.trustedProxies, Version: version, Port: cfg.port,
	})
	if err != nil {
		return fmt.Errorf("periksa data.json, aset frontend, dan izin penyimpanan lokal: %w", err)
	}
	defer app.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// HTTP/2 cleartext (h2c prior-knowledge) di atas listener polos
	// lewat http.Server.Protocols (stdlib; menggantikan paket h2c
	// x/net yang deprecated); klien HTTP/1.1 tetap dilayani handler
	// yang sama. Di atas TLS, net/http mengaktifkan HTTP/2 otomatis
	// — server ini berjalan di belakang tunnel sehingga listener-nya
	// polos.
	protocols := &http.Protocols{}
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{Handler: app, Protocols: protocols, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second}
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(listener) }()
	slog.Info("Musehood Go berjalan", "url", fmt.Sprintf("http://%s", listener.Addr()))
	select {
	case err := <-serveDone:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("listener berhenti: %w", err)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		slog.Error("Musehood Go gagal dimulai", "error", err)
		os.Exit(1)
	}
}
