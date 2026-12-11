package main

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
)

type Pokemon struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	BaseXP int      `json:"base_xp"`
	Type   []string `json:"types"`
}

type pokemonStore struct {
	mu    sync.RWMutex
	items map[string]Pokemon
}

type server struct {
	store *pokemonStore
}

func newPokemonStore() *pokemonStore {
	return &pokemonStore{
		items: map[string]Pokemon{
			"bulbasaur": {
				ID:     1,
				Name:   "bulbasaur",
				BaseXP: 64,
				Type:   []string{"grass", "poison"},
			},
			"charmander": {
				ID:     4,
				Name:   "charmander",
				BaseXP: 62,
				Type:   []string{"fire"},
			},
			"squirtle": {
				ID:     7,
				Name:   "squirtle",
				BaseXP: 63,
				Type:   []string{"water"},
			},
		},
	}
}

// TODO: Split this into TWO functions:
//  1. Rename this function header to `func (s *server) routes() http.Handler`
//     and replace line 68 with `return mux`.
//  2. Below it, add a new `func main()` with 2 lines:
//     srv := &server{store: newPokemonStore()}
//     _ = http.ListenAndServe(":8080", srv.routes())
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/pokemon", s.handleListPokemon)
	mux.HandleFunc("GET /api/v1/pokemon/{name}", s.handleGetPokemon)
	mux.HandleFunc("POST /api/v1/pokemon", s.handleCreatePokemon)

	return mux
}

func main() {
	srv := &server{store: newPokemonStore()}
	_ = http.ListenAndServe(":8080", srv.routes())
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (s *server) handleGetPokemon(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))

	s.store.mu.RLock()
	pokemon, ok := s.store.items[name]
	s.store.mu.RUnlock()

	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
		return
	}
	writeJSON(w, http.StatusOK, pokemon)
}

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

	key := strings.ToLower(input.Name)
	created := Pokemon{
		ID:     input.ID,
		Name:   key,
		BaseXP: input.BaseXP,
		Type:   input.Type,
	}

	s.store.mu.Lock()
	// Zidd: mencegah duplikasi data pokemon
	if _, exists := s.store.items[key]; exists {
		s.store.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "pokemon already exists"})
		return
	}

	s.store.items[key] = created
	s.store.mu.Unlock()

	writeJSON(w, http.StatusCreated, created)
}

func (s *server) handleListPokemon(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	list := make([]Pokemon, 0, len(s.store.items))
	for _, p := range s.store.items {
		list = append(list, p)
	}
	s.store.mu.RUnlock()

	// Zidd: Urut berdasarkan ID
	slices.SortFunc(list, func(a, b Pokemon) int {
		return cmp.Compare(a.ID, b.ID)
	})

	writeJSON(w, http.StatusOK, list)
}
