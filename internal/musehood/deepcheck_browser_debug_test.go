package musehood

import (
	"os"
	"testing"
)

func TestDeepCheckBrowserDebug(t *testing.T) {
	if os.Getenv("DEEPCHECK") == "" {
		t.Skip("hanya jalan dengan DEEPCHECK=1")
	}
	browser, err := startCDPBrowser()
	if err != nil {
		t.Fatalf("startCDPBrowser: %v", err)
	}
	target, err := browser.tabForURL("https://example.com")
	if err != nil {
		t.Fatalf("tabForURL: %v", err)
	}
	value, err := browser.evaluate(target, "https://example.com", "document.body ? document.body.innerText : '(no body)'")
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	t.Logf("BODY: %v", value)
	t.Logf("proxy args: %v localProxy: %q", chromiumProxyArgs(), localProxyAddr)
}
