package musehood

// Tes regresi cek mendalam 30 Nov 2026:
// 1. chromiumProxyArgs tidak boleh meneruskan userinfo proxy ke
//    Chromium (ERR_NO_SUPPORTED_PROXIES); kredensial ditangani proxy
//    penerus lokal.
// 2. Proxy penerus lokal meneruskan CONNECT ke proxy egress dengan
//    header Proxy-Authorization.
// 3. test-models menampilkan error gateway asli, bukan pesan
//    penyimpanan yang menyesatkan.

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestChromiumProxyArgsTanpaUserinfo(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://pengguna:sandi-rahasia@proxy.contoh:3128")
	t.Setenv("https_proxy", "")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("http_proxy", "")
	args := chromiumProxyArgs()
	if len(args) != 1 {
		t.Fatalf("args = %v", args)
	}
	if strings.Contains(args[0], "sandi-rahasia") || strings.Contains(args[0], "@") {
		t.Fatalf("argumen proxy membocorkan userinfo: %s", args[0])
	}
	if !strings.HasPrefix(args[0], "--proxy-server=http://127.0.0.1:") {
		t.Fatalf("argumen proxy harus menunjuk proxy penerus lokal: %s", args[0])
	}
}

func TestLocalForwardProxyConnect(t *testing.T) {
	// Proxy egress palsu: terima CONNECT, periksa auth, balas 200, echo.
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	authSeen := make(chan string, 1)
	go func() {
		conn, err := upstream.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		req, err := http.ReadRequest(reader)
		if err != nil {
			return
		}
		authSeen <- req.Header.Get("Proxy-Authorization")
		_, _ = conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		_, _ = io.Copy(conn, reader)
	}()

	// Reset Once agar proxy lokal menunjuk upstream palsu ini.
	localProxyOnce = sync.Once{}
	localProxyAddr = ""
	defer func() {
		localProxyOnce = sync.Once{}
		localProxyAddr = ""
	}()
	u, _ := url.Parse("http://pengguna:sandi@" + upstream.Addr().String())
	addr := localForwardProxy(u)
	if addr == "" {
		t.Fatal("proxy penerus lokal gagal jalan")
	}

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	fmt.Fprintf(conn, "CONNECT contoh.test:443 HTTP/1.1\r\nHost: contoh.test:443\r\n\r\n")
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("status CONNECT = %d", resp.StatusCode)
	}
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(reader, buf); err != nil {
		t.Fatal(err)
	}
	if string(buf) != "ping" {
		t.Fatalf("echo = %q", buf)
	}
	select {
	case auth := <-authSeen:
		if !strings.HasPrefix(auth, "Basic ") {
			t.Fatalf("Proxy-Authorization = %q", auth)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("upstream tidak menerima CONNECT")
	}
}

func TestTestModelsMenampilkanErrorGatewayAsli(t *testing.T) {
	// Gateway 503: percepat backoff reconnect agar tes tidak menunggu 52 dtk.
	fastRetry(t)
	f := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_, _ = io.WriteString(w, `{"data":[{"id":"meledak"}]}`)
			return
		}
		w.WriteHeader(503)
		_, _ = io.WriteString(w, `{"error":{"message":"upstream meledak xyz"}}`)
	})
	settings, _ := f.state()["settings"].(map[string]any)
	baseURL, _ := settings["baseUrl"].(string)
	created := f.api("POST", "/api/providers", object{"name": "Meledak", "baseUrl": baseURL, "apiKey": secret, "protocol": "openai"}, 201)
	id, _ := created["id"].(string)
	tested := f.api("POST", "/api/providers/"+id+"/test-models", object{"models": []string{"meledak"}}, 200)
	results, _ := tested["results"].([]any)
	if len(results) != 1 {
		t.Fatalf("hasil = %#v", tested)
	}
	r, _ := results[0].(map[string]any)
	errText, _ := r["error"].(string)
	if r["ok"] != false || !strings.Contains(errText, "upstream meledak xyz") {
		t.Fatalf("error harus menampilkan pesan gateway asli: %#v", r)
	}
	if strings.Contains(errText, "izin penyimpanan") {
		t.Fatalf("error masih tersamar: %q", errText)
	}
}
