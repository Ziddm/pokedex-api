// Zidd: [FILE: store_memory.go] Implementasi PokemonStore berbasis in-memory map + sync.RWMutex.
// Dipakai saat unit test (cepat, tanpa DB) atau sebagai fallback lokal jika DATABASE_URL kosong.
package main

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
)

// Zidd: Compile-time interface check — memastikan *pokemonStore benar-benar memenuhi seluruh kontrak PokemonStore.
// Jika salah satu method kurang atau signature-nya beda, compiler Go langsung memberi error di baris ini.
var _ PokemonStore = (*pokemonStore)(nil)

// Zidd: pokemonStore adalah penyimpanan in-memory (map) yang aman untuk concurrency.
// sync.RWMutex membolehkan banyak goroutine membaca bersamaan (RLock), tapi hanya 1 yang boleh menulis (Lock).
type pokemonStore struct {
	mu    sync.RWMutex
	items map[string]Pokemon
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

// Zidd: List mengembalikan seluruh Pokemon dari memory store, terurut ascending berdasarkan ID.
func (s *pokemonStore) List(_ context.Context) ([]Pokemon, error) {
	s.mu.RLock()
	list := make([]Pokemon, 0, len(s.items))
	for _, pokemon := range s.items {
		list = append(list, pokemon)
	}
	// Zidd: sengaja RUnlock manual (bukan defer) sebelum slices.SortFunc agar proses sorting berjalan di luar lock.
	s.mu.RUnlock()

	slices.SortFunc(list, func(a, b Pokemon) int {
		return cmp.Compare(a.ID, b.ID)
	})

	return list, nil
}

// Zidd: Get mencari 1 Pokemon berdasarkan nama (case-insensitive); mengembalikan errNotFound jika tidak ada.
func (s *pokemonStore) Get(_ context.Context, name string) (Pokemon, error) {
	key := strings.ToLower(name)

	s.mu.RLock()
	defer s.mu.RUnlock()

	pokemon, ok := s.items[key]
	if !ok {
		return Pokemon{}, errNotFound
	}
	return pokemon, nil
}

// Zidd: Create menyimpan Pokemon baru secara atomik di bawah write Lock; menolak nama duplikat atau ID duplikat.
func (s *pokemonStore) Create(_ context.Context, pokemon Pokemon) (Pokemon, error) {
	key := strings.ToLower(pokemon.Name)
	pokemon.Name = key

	// Zidd: defer s.mu.Unlock() tepat setelah Lock() menjamin lock selalu dilepas di setiap jalur return tanpa risiko double-unlock/deadlock.
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.items[key]; exists {
		return Pokemon{}, errAlreadyExists
	}

	for _, existing := range s.items {
		if existing.ID == pokemon.ID {
			return Pokemon{}, errIDAlreadyExists
		}
	}

	s.items[key] = pokemon
	return pokemon, nil
}

// Zidd: Update memperbarui base_xp dan types Pokemon yang sudah ada; mengembalikan errNotFound jika tidak ada.
func (s *pokemonStore) Update(_ context.Context, name string, baseXP int, types []string) (Pokemon, error) {
	key := strings.ToLower(name)

	s.mu.Lock()
	defer s.mu.Unlock()

	pokemon, ok := s.items[key]
	if !ok {
		return Pokemon{}, errNotFound
	}
	pokemon.BaseXP = baseXP
	pokemon.Type = types
	s.items[key] = pokemon

	return pokemon, nil
}

// Zidd: Delete menghapus Pokemon dari map secara atomik; mengembalikan errNotFound jika tidak ada.
func (s *pokemonStore) Delete(_ context.Context, name string) error {
	key := strings.ToLower(name)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.items[key]; !exists {
		return errNotFound
	}

	delete(s.items, key)

	return nil
}
