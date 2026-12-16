// Zidd: [FILE: metrics.go] Observability — counter lock-free (sync/atomic) untuk total request & 5xx errors
// yang disajikan di GET /metrics dalam format teks standar Prometheus.
package main

import (
	"fmt"
	"net/http"
	"sync/atomic"
)

// Zidd: appMetrics menyimpan counter observability yang lock-free menggunakan sync/atomic.
// atomic.Int64 jauh lebih cepat daripada sync.Mutex untuk sekadar counter (+1) dan 100% aman dari data race.
type appMetrics struct {
	requestsTotal atomic.Int64
	errorsTotal   atomic.Int64
}

// Zidd: record menambahkan hitungan total request, dan menambah errorsTotal jika HTTP status >= 500.
func (m *appMetrics) record(status int) {
	m.requestsTotal.Add(1)
	if status >= 500 {
		m.errorsTotal.Add(1)
	}
}

// Zidd: handleMetrics menyajikan endpoint GET /metrics dalam format teks standar Prometheus
// agar bisa langsung di-scrape oleh Prometheus/Grafana tanpa library tambahan.
func (s *server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(w,
		"# HELP pokedex_http_requests_total Total number of HTTP requests handled.\n"+
			"# TYPE pokedex_http_requests_total counter\n"+
			"pokedex_http_requests_total %d\n"+
			"# HELP pokedex_http_errors_total Total number of HTTP 5xx responses.\n"+
			"# TYPE pokedex_http_errors_total counter\n"+
			"pokedex_http_errors_total %d\n",
		s.metrics.requestsTotal.Load(),
		s.metrics.errorsTotal.Load(),
	)
}
