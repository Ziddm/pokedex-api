// Zidd: [FILE: middleware.go] Semua HTTP middleware ("pos pemeriksaan" sebelum request masuk ke handler):
// panic recovery, X-Request-ID, structured access logging, body size limit, CORS, rate limiting per IP, dan API-key auth.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

// Zidd: log mengembalikan s.logger jika ada, atau slog.Default() jika nil (agar unit test yang tidak mengisi logger tetap aman).
func (s *server) log() *slog.Logger {
	if s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

// Zidd: statusRecorder membungkus http.ResponseWriter untuk "mengintip" dan menyimpan HTTP status code yang ditulis handler.
// Embedding `http.ResponseWriter` otomatis mewarisi Header() dan Write() tanpa harus ditulis ulang.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// Zidd: WriteHeader menangkap status code ke rec.status lalu meneruskannya ke ResponseWriter asli.
func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Zidd: recoverMiddleware menangkap panic tak terduga dengan defer + recover() agar 1 request error tidak mematikan seluruh server.
// Penting: recover() HANYA bekerja di dalam fungsi defer — jika dipanggil langsung sebelum next.ServeHTTP, hasilnya selalu nil.
func (s *server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log().Error("panic recovered", "panic", rec, "method", r.Method, "path", r.URL.Path)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// Zidd: requestIDMiddleware memasang header unik `X-Request-ID` di setiap response agar log request mudah dilacak.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			var b [8]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}

// Zidd: loggingMiddleware mencatat 1 baris JSON structured log untuk setiap HTTP request (method, path, status, duration_ms, request_id).
func (s *server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)
		s.metrics.record(rec.status)

		s.log().Info(
			"http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", w.Header().Get("X-Request-ID"),
		)
	})
}

// Zidd: bodyLimitMiddleware membatasi ukuran request body (misal 1 MB = 1<<20) memakai http.MaxBytesReader
// agar penyerang tidak bisa mengirim body 500 MB dan menghabiskan RAM server (DoS protection).
func bodyLimitMiddleware(maxBytes int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		next.ServeHTTP(w, r)
	})
}

// Zidd: corsMiddleware menambahkan header CORS agar frontend browser dari domain lain bisa memanggil API ini,
// serta langsung menjawab preflight request `OPTIONS` dengan 204 No Content.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key, X-Request-ID")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Zidd: rateLimitMiddleware membatasi jumlah request per IP dalam jendela waktu tertentu (fixed-window counter, 100% stdlib).
// Jika IP melebihi batas `limit`, server menolak dengan 429 Too Many Requests.
func rateLimitMiddleware(limit int, window time.Duration, next http.Handler) http.Handler {
	type bucket struct {
		count   int
		resetAt time.Time
	}

	var (
		mu      sync.Mutex
		clients = make(map[string]*bucket)
	)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}

		// Zidd: mu.Unlock() dipanggil manual sebelum next.ServeHTTP agar lock tidak ditahan selama handler/DB berjalan (analogi penjaga pintu).
		mu.Lock()
		now := time.Now()
		b, ok := clients[host]
		if !ok || now.After(b.resetAt) {
			b = &bucket{count: 0, resetAt: now.Add(window)}
			clients[host] = b
		}
		b.count++
		exceeded := b.count > limit
		mu.Unlock()
		if exceeded {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Zidd: requireAPIKey melindungi endpoint write (POST, PUT, DELETE) dengan header `X-API-Key`.
// Jika s.apiKey kosong (mode dev/test tanpa API_KEY), auth dilewati.
// Memakai subtle.ConstantTimeCompare (bukan == biasa) untuk mencegah timing attack (analogi gembok: selalu cek seluruh byte dalam waktu konstan).
func (s *server) requireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.apiKey == "" {
			next.ServeHTTP(w, r)
			return
		}

		got := r.Header.Get("X-API-Key")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.apiKey)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}

		next.ServeHTTP(w, r)
	})
}
