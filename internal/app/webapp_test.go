package app_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"taskbot/internal/app"
	"taskbot/internal/config"
	"taskbot/internal/testkit"
)

func TestWebAppServers(t *testing.T) {
	cfg := testkit.Config(t)
	h := http.NotFoundHandler()
	if got := app.WebAppServers(cfg, h); len(got) != 0 || cfg.WebApp.Enabled() {
		t.Fatalf("off by default: %d servers", len(got))
	}

	cfg.WebApp.Addr = "127.0.0.1:8081"
	got := app.WebAppServers(cfg, h)
	if len(got) != 1 || got[0].TLSConfig != nil {
		t.Fatalf("reverse proxy mode must serve plain HTTP only: %+v", got)
	}

	cfg.WebApp.Addr = ""
	cfg.WebApp.Domain = "5-6-7-8.sslip.io"
	cfg.WebApp.CertDir = t.TempDir()
	got = app.WebAppServers(cfg, h)
	if len(got) != 2 || got[0].Addr != ":443" || got[0].TLSConfig == nil || got[1].Addr != ":80" || got[1].TLSConfig != nil {
		t.Fatalf("domain mode: want https on :443 and http on :80, got %+v", got)
	}
	// the HTTP listener redirects everything except ACME challenges to HTTPS
	rec := httptest.NewRecorder()
	got[1].Handler.ServeHTTP(rec, httptest.NewRequest("GET", "http://5-6-7-8.sslip.io/history", nil))
	if rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), "https://5-6-7-8.sslip.io/history") {
		t.Fatalf("redirect: %d %v", rec.Code, rec.Header())
	}
	// certificates are only requested for the configured name
	if _, err := got[0].TLSConfig.GetCertificate(&tls.ClientHelloInfo{ServerName: "evil.example.com"}); err == nil {
		t.Fatal("certificate requested for a foreign host")
	}
}

func TestDomainConfig(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(testkit.Root(), "configs", "defaults.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WEBAPP_DOMAIN", "5-6-7-8.sslip.io")
	t.Setenv("TELEGRAM_BOT_TOKEN", "x")
	t.Setenv("MONGO_URI", "mongodb://x")
	cfg, err := config.Parse(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	cfg.App.LocalePath = filepath.Join(testkit.Root(), "locales", "fa.yaml")
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.WebApp.PublicURL != "https://5-6-7-8.sslip.io" || !cfg.WebApp.Enabled() {
		t.Fatalf("public url not derived from the domain: %q", cfg.WebApp.PublicURL)
	}
	cfg.WebApp.DevUserID = 1
	if cfg.Validate() == nil {
		t.Fatal("dev user must be refused with a public domain")
	}
	cfg.WebApp.DevUserID = 0
	cfg.WebApp.Domain = "not a host"
	if cfg.Validate() == nil {
		t.Fatal("invalid domain accepted")
	}
}
