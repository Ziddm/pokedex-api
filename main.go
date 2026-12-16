// Zidd: [FILE: main.go] Entrypoint aplikasi — inisialisasi logger (slog), baca env var (PORT, DATABASE_URL, API_KEY),
// pilih storage (PostgreSQL atau in-memory), jalankan http.Server dengan timeouts, dan tangani graceful shutdown.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Zidd: main adalah entrypoint aplikasi dengan pola production Go:
// 1) structured logging (log/slog), 2) config via env var (PORT, DATABASE_URL),
// 3) custom http.Server dengan timeouts, 4) graceful shutdown saat Ctrl+C / SIGTERM.
func main() {
	// Zidd: structured JSON logger (log/slog) agar log mudah difilter oleh tool monitoring produksi.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	// Zidd: signal.NotifyContext membatalkan ctx otomatis saat Ctrl+C (os.Interrupt) atau Docker stop (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var store PokemonStore
	dbURL := os.Getenv("DATABASE_URL")

	if dbURL != "" {
		pool, err := pgxpool.New(ctx, dbURL)
		if err != nil {
			logger.Error("connect db failed", "error", err)
			os.Exit(1)
		}
		defer pool.Close()

		if err := pool.Ping(ctx); err != nil {
			logger.Error("ping db failed", "error", err)
			os.Exit(1)
		}
		store = newPostgresStore(pool)
		logger.Info("store initialized", "backend", "postgres")
	} else {
		store = newPokemonStore()
		logger.Info("store initialized", "backend", "memory")
	}

	srv := &server{
		store:  store,
		logger: logger,
		apiKey: os.Getenv("API_KEY"),
	}

	// Zidd: custom http.Server dengan Read/Write/Idle timeout melindungi server dari koneksi lambat (Slowloris DoS).
	httpSrv := &http.Server{
		Addr:         addr,
		Handler:      srv.routes(),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Zidd: jalankan server di goroutine terpisah agar main() bisa menunggu sinyal shutdown di <-ctx.Done().
	// http.ErrServerClosed adalah error normal saat Shutdown() dipanggil, bukan crash.
	go func() {
		logger.Info("server listening", "addr", addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	// Zidd: analogi tutup restoran — berhenti terima request baru, beri waktu maks 10 detik bagi request aktif untuk selesai.
	<-ctx.Done()
	logger.Info("shutting down gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}
