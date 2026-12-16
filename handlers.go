// Zidd: [FILE: handlers.go] Lapisan HTTP — berisi struct server, pendaftaran routes + middleware chain,
// helper writeJSON, dan 5 handler CRUD (List + filter/pagination, Get, Create, Update, Delete).
package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Zidd: server membungkus dependency aplikasi sebagai interface PokemonStore dan logger (dependency injection ala Go).
// Handler tidak tahu apakah di belakangnya in-memory map atau PostgreSQL — cukup panggil method kontrak PokemonStore.
type server struct {
	store   PokemonStore
	logger  *slog.Logger
	apiKey  string
	metrics appMetrics
}

// Zidd: Analogi restoran untuk alur net/http:
//   - Request (*http.Request)         = kertas pesanan pelanggan
//   - ResponseWriter                  = nampan kosong untuk menaruh status code + JSON balasan
//   - Middleware (recover/id/logging) = resepsionis di pintu masuk (tiap pesanan lewat sini dulu)
//   - ServeMux (router)               = kepala pelayan yang mengarahkan ke koki yang tepat
//   - Handler (handleGetPokemon dll.) = koki spesialis yang memproses 1 request menjadi 1 response
//
// routes mendaftarkan semua endpoint ke http.ServeMux lalu membungkusnya dengan middleware chain.
// Dipisah dari main() agar unit test bisa memanggil srv.routes().ServeHTTP(...) langsung tanpa membuka port :8080.
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /api/v1/pokemon", s.handleListPokemon)
	mux.HandleFunc("GET /api/v1/pokemon/{name}", s.handleGetPokemon)
	// Zidd: endpoint tulis (POST/PUT/DELETE) dibungkus requireAPIKey dengan mux.Handle; endpoint baca (GET) tetap publik.
	mux.Handle("POST /api/v1/pokemon", s.requireAPIKey(http.HandlerFunc(s.handleCreatePokemon)))
	mux.Handle("PUT /api/v1/pokemon/{name}", s.requireAPIKey(http.HandlerFunc(s.handleUpdatePokemon)))
	mux.Handle("DELETE /api/v1/pokemon/{name}", s.requireAPIKey(http.HandlerFunc(s.handleDeletePokemon)))

	// Zidd: Urutan pembungkusan middleware (luar -> dalam):
	// recover -> requestID -> logging -> cors -> rateLimit -> bodyLimit -> mux (handler).
	var h http.Handler = mux
	h = bodyLimitMiddleware(1<<20, h)
	h = rateLimitMiddleware(100, time.Minute, h)
	h = corsMiddleware(h)
	h = s.loggingMiddleware(h)
	h = requestIDMiddleware(h)
	h = s.recoverMiddleware(h)
	return h
}

// Zidd: writeJSON adalah helper untuk mengirim response JSON yang konsisten.
// Urutan penting: set Header dulu -> panggil WriteHeader(status) -> baru tulis body dengan json.NewEncoder.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// Zidd: handleListPokemon menangani GET /api/v1/pokemon dengan dukungan query filter (?type=fire) dan pagination (?limit=2&offset=1).
func (s *server) handleListPokemon(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	typeFilter := strings.ToLower(query.Get("type"))

	// Zidd: gunakan variabel sementara `value` di dalam if agar tidak men-shadow `limit`/`offset` di luar if.
	var limit int
	if s := query.Get("limit"); s != "" {
		value, err := strconv.Atoi(s)
		if err != nil || value < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit must be a non-negative integer"})
			return
		}
		limit = value
	}
	var offset int
	if s := query.Get("offset"); s != "" {
		value, err := strconv.Atoi(s)
		if err != nil || value < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "offset must be a non-negative integer"})
			return
		}
		offset = value
	}

	list, err := s.store.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list pokemon"})
		return
	}

	if typeFilter != "" {
		filtered := make([]Pokemon, 0, len(list))
		for _, pokemon := range list {
			if slices.Contains(pokemon.Type, typeFilter) {
				filtered = append(filtered, pokemon)
			}
		}
		list = filtered
	}

	// Zidd: cek offset >= len(list) dulu agar slicing list[offset:] tidak pernah panic index out of range.
	if offset >= len(list) {
		list = []Pokemon{}
	} else if offset > 0 {
		list = list[offset:]
	}

	if limit > 0 && limit < len(list) {
		list = list[:limit]
	}

	writeJSON(w, http.StatusOK, list)
}

// Zidd: handleGetPokemon menangani GET /api/v1/pokemon/{name} (200, 404, atau 500).
func (s *server) handleGetPokemon(w http.ResponseWriter, r *http.Request) {
	pokemon, err := s.store.Get(r.Context(), r.PathValue("name"))

	if err != nil {
		if errors.Is(err, errNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to get pokemon"})
		return
	}
	writeJSON(w, http.StatusOK, pokemon)
}

// Zidd: handleCreatePokemon menangani POST /api/v1/pokemon (201, 400, 409, atau 500).
func (s *server) handleCreatePokemon(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID     int      `json:"id"`
		Name   string   `json:"name"`
		BaseXP int      `json:"base_xp"`
		Type   []string `json:"types"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if input.Name == "" || input.ID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "valid id and name are required"})
		return
	}

	// Zidd: teruskan ke store lewat interface PokemonStore; errors.Is mengecek sentinel error meski ter-wrap.
	created, err := s.store.Create(r.Context(), Pokemon{ID: input.ID, Name: input.Name, BaseXP: input.BaseXP, Type: input.Type})

	if err != nil {
		if errors.Is(err, errAlreadyExists) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "pokemon already exists"})
			return
		}
		if errors.Is(err, errIDAlreadyExists) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "pokemon id already exists"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create pokemon"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// Zidd: handleUpdatePokemon menangani PUT /api/v1/pokemon/{name} (200, 400, 404, atau 500).
func (s *server) handleUpdatePokemon(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BaseXP int      `json:"base_xp"`
		Type   []string `json:"types"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	if input.BaseXP < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "base_xp must be non-negative"})
		return
	}

	updated, err := s.store.Update(r.Context(), r.PathValue("name"), input.BaseXP, input.Type)
	if err != nil {
		if errors.Is(err, errNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "pokemon not found"})
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// Zidd: handleDeletePokemon menangani DELETE /api/v1/pokemon/{name} (204, 404, atau 500).
func (s *server) handleDeletePokemon(w http.ResponseWriter, r *http.Request) {
	err := s.store.Delete(r.Context(), r.PathValue("name"))

	if err != nil {
		if errors.Is(err, errNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete pokemon"})
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
