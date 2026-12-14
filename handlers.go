package main

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Zidd: server membungkus dependency aplikasi sebagai interface PokemonStore (dependency injection ala Go).
// Handler tidak tahu apakah di belakangnya in-memory map atau PostgreSQL — cukup panggil method kontrak PokemonStore.
type server struct {
	store PokemonStore
}

// Zidd: routes mendaftarkan semua endpoint ke http.ServeMux dan mengembalikannya sebagai interface http.Handler.
// Dipisah dari main() agar unit test bisa memanggil srv.routes().ServeHTTP(...) langsung tanpa membuka port :8080.
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/pokemon", s.handleListPokemon)
	mux.HandleFunc("GET /api/v1/pokemon/{name}", s.handleGetPokemon)
	mux.HandleFunc("POST /api/v1/pokemon", s.handleCreatePokemon)
	mux.HandleFunc("PUT /api/v1/pokemon/{name}", s.handleUpdatePokemon)
	mux.HandleFunc("DELETE /api/v1/pokemon/{name}", s.handleDeletePokemon)

	return mux
}

// Zidd: writeJSON adalah helper untuk mengirim response JSON yang konsisten.
// Urutan penting: set Header dulu -> panggil WriteHeader(status) -> baru tulis body dengan json.NewEncoder.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// Zidd: handleListPokemon menangani GET /api/v1/pokemon.
func (s *server) handleListPokemon(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.List(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list pokemon"})
		return
	}

	writeJSON(w, http.StatusOK, list)
	_ = errors.Is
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
