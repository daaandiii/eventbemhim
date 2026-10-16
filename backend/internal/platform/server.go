package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// NewHTTPServer membuat http.Server dengan batas waktu wajib proyek
// (ReadHeaderTimeout 5s, IdleTimeout 120s). WriteTimeout sengaja tidak diisi
// karena SSE memakai koneksi panjang.
func NewHTTPServer(addr string, h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// SignalContext mengembalikan context yang batal saat SIGINT/SIGTERM.
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// Serve menjalankan server sampai ctx batal, lalu shutdown halus (maks 15 detik).
func Serve(ctx context.Context, srv *http.Server, log *slog.Logger) error {
	errCh := make(chan error, 1)
	go func() {
		log.Info("server mendengarkan", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("menerima sinyal berhenti, shutdown halus", slog.String("addr", srv.Addr))
	shCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shCtx)
}

// PortFromAddr mengambil port dari alamat listen seperti ":8080" atau "0.0.0.0:8081".
func PortFromAddr(addr, def string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return def
	}
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		return p
	}
	return def
}

// Healthcheck melakukan GET http://127.0.0.1:<port>/healthz dan mengembalikan
// nil hanya bila statusnya 200. Dipakai subcommand "healthcheck" (exec form, distroless).
func Healthcheck(port string) error {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("status healthz " + resp.Status)
	}
	return nil
}
