package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	// Zidd: spin server baru di memory bukan port
	srv := &server{store: newPokemonStore()}

	// Zidd: buat fake HTTP request (nil = no request nody, karena ini adalah GET)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	// Zidd: buat fake ResponseWriter untuk menangkap output dari handler
	rec := httptest.NewRecorder()

	// Zidd: kirim request melewati route asli kita
	srv.routes().ServeHTTP(rec, req)

	// Zidd: cek status code HTTP harus 200 OK
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	// Zidd: decode JSON dari rec.Body ke map[string]string
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}

	// Zidd: cek isi key "status" harus bernilai "ok"
	if body["status"] != "ok" {
		t.Fatalf("expected status ok, got %q", body["status"])
	}
}

func TestListPokemon(t *testing.T) {
	t.Run("seeded store sorted ascending by ID", func(t *testing.T) {
		// 1. Spin server baru dengan data seed (newPokemonStore)
		srv := &server{store: newPokemonStore()}

		// 2. Buat fake GET request ke "/api/v1/pokemon" (body nil)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon", nil)

		// 3. Buat fake ResponseWriter (recorder)
		rec := httptest.NewRecorder()

		// 4. Kirim request melewati route asli kita
		srv.routes().ServeHTTP(rec, req)

		// 5. Cek status code HTTP harus 200 OK (pakai t.Fatalf kalau beda)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}

		// 6. Decode JSON array dari rec.Body ke slice []Pokemon
		var got []Pokemon
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("failed to decode JSON: %v", err)
		}

		// 7. Cek jumlah pokemon harus 3
		if len(got) != 3 {
			t.Fatalf("expected 3 pokemon, got %d", len(got))
		}

		// 8. Cek urutan ID harus ascending: 1, 4, 7
		expectedIDs := []int{1, 4, 7}
		for i, wantID := range expectedIDs {
			if got[i].ID != wantID {
				t.Errorf("index %d: expected ID %d, got %d", i, wantID, got[i].ID)
			}
		}
	})

	t.Run("empty store returns [] not null", func(t *testing.T) {
		// 1. Spin server dengan store KOSONG (bukan newPokemonStore)
		srv := &server{store: &pokemonStore{items: make(map[string]Pokemon)}}

		// 2. Buat fake GET request ke "/api/v1/pokemon" + recorder, lalu panggil ServeHTTP
		req := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon", nil)
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, req)

		// 3. Cek status code HTTP harus 200 OK
		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}

		// 4. Cek raw body harus "[]" (bukan "null")
		if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
			t.Fatalf("expected [], got %s", body)
		}
	})
}
