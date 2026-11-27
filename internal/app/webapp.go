package app

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/crypto/acme/autocert"

	"taskbot/internal/config"
	"taskbot/internal/platform/clock"
	"taskbot/internal/transport/httpapi"
)

// NewWebApp builds the Mini App HTTP handler on the same use cases the bot uses.
func NewWebApp(cfg *config.Config, log *slog.Logger, c clock.Clock, botName string, svc *Services) http.Handler {
	if cfg.WebApp.DevUserID != 0 {
		log.Warn("WEBAPP_DEV_USER_ID is set: requests without Telegram init data are trusted (development only)")
	}
	return httpapi.New(httpapi.Deps{
		Cfg: cfg, Log: log, Clock: c, BotUsername: botName,
		Members: svc.Members, Cycle: svc.Cycle, Checkin: svc.Checkin, Leaves: svc.Leaves,
		Reports: svc.Reports, Overview: svc.Overview, Backlog: svc.Backlog,
	}).Handler()
}

func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second,
	}
}

// WebAppServers returns the servers the Mini App needs:
//   - WEBAPP_ADDR: plain HTTP, for a reverse proxy in front;
//   - WEBAPP_DOMAIN: HTTPS with a certificate the process obtains and renews itself from
//     Let's Encrypt, plus an HTTP listener that answers the ACME challenge and redirects to HTTPS.
//
// A server with a TLSConfig serves HTTPS.
func WebAppServers(cfg *config.Config, h http.Handler) []*http.Server {
	w := cfg.WebApp
	var out []*http.Server
	if w.Addr != "" {
		out = append(out, newServer(w.Addr, h))
	}
	if w.Domain == "" {
		return out
	}
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(w.Domain),
		Cache:      autocert.DirCache(w.CertDir),
		Email:      w.ACMEEmail,
	}
	tlsSrv := newServer(w.HTTPSAddr, h)
	tlsSrv.TLSConfig = m.TLSConfig()
	tlsSrv.TLSConfig.MinVersion = tls.VersionTLS12
	out = append(out, tlsSrv)
	if w.HTTPAddr != "" {
		// nil fallback: everything that is not an ACME challenge is redirected to HTTPS
		out = append(out, newServer(w.HTTPAddr, m.HTTPHandler(nil)))
	}
	return out
}

// serveWebApp runs one Mini App server until ctx ends. It is independent of long polling.
func serveWebApp(ctx context.Context, srv *http.Server, log *slog.Logger) {
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	var err error
	if srv.TLSConfig != nil {
		log.Info("mini app server (https, automatic certificate)", "addr", srv.Addr)
		err = srv.ListenAndServeTLS("", "")
	} else {
		log.Info("mini app server", "addr", srv.Addr)
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("mini app server", "addr", srv.Addr, "err", err)
	}
}
