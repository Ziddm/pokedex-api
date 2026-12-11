package main

import (
	"net/http"
	"encoding/json"
	"strings"
)

type Pokemon struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	BaseXP int      `json:"base_xp"`
	Type   []string `json:"types"`
}

var pokemonStore = map[string]Pokemon{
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
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/pokemon/{name}", handleGetPokemon)

	_ = http.ListenAndServe(":8080", mux)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func handleGetPokemon(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))
	pokemon, ok := pokemonStore[name]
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

	if input.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
		return
	}

	key := strings.ToLower(input.Name)
	item := Item{ID: input.ID, Name: key}
	items[key] = item

	writeJSON(w, http.StatusCreated, item)
}
