package main

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Zidd: Pokemon adalah model data utama yang merepresentasikan 1 data Pokemon.
// Tag `json:"..."` menentukan nama field saat diubah ke/dari JSON (encoding/json).
type Pokemon struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	BaseXP int      `json:"base_xp"`
	Type   []string `json:"types"`
}

// Zidd: pokemonStore adalah penyimpanan in-memory (map) yang aman untuk concurrency.
// sync.RWMutex membolehkan banyak goroutine membaca bersamaan (RLock), tapi hanya 1 yang boleh menulis (Lock).
type pokemonStore struct {
	mu    sync.RWMutex
	items map[string]Pokemon
}

// Zidd: server membungkus dependency aplikasi (store) sebagai struct (dependency injection ala Go).
// Dengan receiver (s *server), handler memakai s.store bukan global variable, sehingga tiap unit test terisolasi.
type server struct {
	store *pokemonStore
}

// Zidd: newPokemonStore adalah constructor yang mengembalikan instance store baru berisi 3 starter pokemon.
// Tiap pemanggilan menghasilkan map terpisah agar mutasi di satu test tidak mencemari test lain.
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

// Zidd: main adalah entrypoint aplikasi: membuat server dengan store baru lalu mendengarkan HTTP di :8080.
func main() {
	srv := &server{store: newPokemonStore()}
	_ = http.ListenAndServe(":8080", srv.routes())
}

// Zidd: writeJSON adalah helper untuk mengirim response JSON yang konsisten.
// Urutan penting: set Header dulu -> panggil WriteHeader(status) -> baru tulis body dengan json.NewEncoder.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// Zidd: handleGetPokemon menangani GET /api/v1/pokemon/{name}.
// Parameter path diambil lewat r.PathValue("name") lalu dinormalisasi ke lowercase agar lookup case-insensitive.
func (s *server) handleGetPokemon(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))

	// Zidd: RLock mengunci untuk baca paralel; langsung RUnlock sebelum menulis JSON agar tidak menahan writer.
	s.store.mu.RLock()
	pokemon, ok := s.store.items[name]
	s.store.mu.RUnlock()

	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
		return
	}
	writeJSON(w, http.StatusOK, pokemon)
}

// Zidd: handleCreatePokemon menangani POST /api/v1/pokemon.
// Alur: decode JSON (400 jika rusak) -> validasi Name & ID (400 jika invalid) -> cek duplikat + simpan atomik (409 / 201).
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

	// Zidd: Lock eksklusif membungkus cek duplikat DAN insert sekaligus agar 2 request paralel tidak lolos bersama (atomik).
	// Pastikan Unlock dipanggil di setiap jalur return agar tidak terjadi deadlock.
	s.store.mu.Lock()
	if _, exists := s.store.items[key]; exists {
		s.store.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "pokemon already exists"})
		return
	}

	// Zidd: cek keunikan ID di dalam Lock() yang sama agar nama baru dengan ID yang sudah terpakai tetap ditolak (409 Conflict).
	for _, existing := range s.store.items {
		if existing.ID == created.ID {
			s.store.mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]string{"error": "pokemon id already exists"})
			return
		}
	}

	s.store.items[key] = created
	s.store.mu.Unlock()

	writeJSON(w, http.StatusCreated, created)
}

// Zidd: handleListPokemon menangani GET /api/v1/pokemon dan mengembalikan seluruh Pokemon terurut ascending by ID.
func (s *server) handleListPokemon(w http.ResponseWriter, r *http.Request) {
	s.store.mu.RLock()
	// Zidd: make([]Pokemon, 0, len) membuat slice kosong non-nil sehingga JSON-nya "[]" bukan "null", sekaligus pre-alokasi kapasitas.
	list := make([]Pokemon, 0, len(s.store.items))
	for _, p := range s.store.items {
		list = append(list, p)
	}
	s.store.mu.RUnlock()

	// Zidd: sorting dilakukan setelah RUnlock agar lock dipegang sesingkat mungkin; cmp.Compare membandingkan int secara aman.
	slices.SortFunc(list, func(a, b Pokemon) int {
		return cmp.Compare(a.ID, b.ID)
	})

	writeJSON(w, http.StatusOK, list)
}

// Zidd: handleUpdatePokemon menangani PUT /api/v1/pokemon/{name} untuk memperbarui base_xp dan types Pokemon yang sudah ada (200, 400, atau 404).
func (s *server) handleUpdatePokemon(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))

	// Zidd: hanya base_xp dan types yang boleh di-update; ID & Name tetap immutable agar key map dan ID unik tidak rusak.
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

	// Zidd: write Lock membungkus cek keberadaan + update; Unlock wajib dipanggil juga di jalur 404 agar tidak deadlock.
	s.store.mu.Lock()
	pokemon, ok := s.store.items[name]
	if !ok {
		s.store.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
		return
	}
	pokemon.BaseXP = input.BaseXP
	pokemon.Type = input.Type
	s.store.items[name] = pokemon
	s.store.mu.Unlock()

	writeJSON(w, http.StatusOK, pokemon)
}

// Zidd: handleDeletePokemon menangani DELETE /api/v1/pokemon/{name} secara case-insensitive (204 No Content atau 404 Not Found).
func (s *server) handleDeletePokemon(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))

	// Zidd: write Lock membungkus cek keberadaan + delete(map, key); Unlock wajib di jalur 404 agar tidak deadlock.
	s.store.mu.Lock()
	if _, exists := s.store.items[name]; !exists {
		s.store.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "pokemon not found"})
		return
	}
	delete(s.store.items, name)
	s.store.mu.Unlock()

	// Zidd: standar REST untuk DELETE sukses adalah 204 No Content (tanpa body JSON).
	w.WriteHeader(http.StatusNoContent)
}
