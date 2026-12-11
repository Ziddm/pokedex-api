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

var store = &pokemonStore{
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

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/pokemon", handleListPokemon)
	mux.HandleFunc("GET /api/v1/pokemon/{name}", handleGetPokemon)
	mux.HandleFunc("POST /api/v1/pokemon", handleCreatePokemon)

	_ = http.ListenAndServe(":8080", mux)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func handleGetPokemon(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))

	store.mu.RLock()
	pokemon, ok := store.items[name]
	store.mu.RUnlock()

	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
		return
	}
	writeJSON(w, http.StatusOK, pokemon)
}

func handleCreatePokemon(w http.ResponseWriter, r *http.Request) {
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

	store.mu.Lock()
	//mencegah duplikasi data pokemon
	if _, exists := store.items[key]; exists {
		store.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "pokemon already exists"})
		return
	}

	store.items[key] = created
	store.mu.Unlock()

	writeJSON(w, http.StatusCreated, created)
}

func handleListPokemon(w http.ResponseWriter, r *http.Request) {
	store.mu.RLock()
	list := make([]Pokemon, 0, len(store.items))
	for _, p := range store.items {
		list = append(list, p)
	}
	store.mu.RUnlock()

	// Urut berdasarkan ID
	slices.SortFunc(list, func(a, b Pokemon) int {
		return cmp.Compare(a.ID, b.ID)
	})

	writeJSON(w, http.StatusOK, list)
}
