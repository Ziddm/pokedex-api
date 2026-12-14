package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Zidd: TestHealth menguji endpoint GET /health agar mengembalikan 200 OK dengan body {"status":"ok"}.
// Fungsi test Go harus diawali kata `Test` dan menerima parameter `(t *testing.T)`.
func TestHealth(t *testing.T) {
	// Zidd: pola dasar httptest (seperti curl tapi langsung di memory tanpa buka port):
	// 1) buat server baru, 2) buat fake request (nil = tanpa body), 3) buat recorder penangkap response, 4) panggil ServeHTTP.
	srv := &server{store: newPokemonStore()}
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	srv.routes().ServeHTTP(rec, req)

	// Zidd: t.Fatalf langsung menghentikan test saat gagal (dipakai jika lanjut pun pasti gagal/tidak relevan).
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	// Zidd: rec.Body adalah buffer berisi JSON output handler; decode seperti biasa dengan json.NewDecoder.
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("expected status ok, got %q", body["status"])
	}
}

// Zidd: TestListPokemon menguji GET /api/v1/pokemon untuk 2 skenario:
// 1) data seed terurut ascending by ID, dan 2) store kosong mengembalikan JSON "[]" bukan "null".
func TestListPokemon(t *testing.T) {
	// Zidd: t.Run membuat subtest terpisah di dalam 1 fungsi test sehingga hasil pass/fail tiap kasus terlihat jelas di `go test -v`.
	t.Run("seeded store sorted ascending by ID", func(t *testing.T) {
		srv := &server{store: newPokemonStore()}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon", nil)
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}

		var got []Pokemon
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatalf("failed to decode JSON: %v", err)
		}
		// Zidd: cek len dulu dengan t.Fatalf agar loop di bawah tidak panic index-out-of-range.
		if len(got) != 3 {
			t.Fatalf("expected 3 pokemon, got %d", len(got))
		}

		// Zidd: t.Errorf menandai test gagal tapi tetap melanjutkan loop agar semua mismatch terlihat sekaligus.
		expectedIDs := []int{1, 4, 7}
		for i, wantID := range expectedIDs {
			if got[i].ID != wantID {
				t.Errorf("index %d: expected ID %d, got %d", i, wantID, got[i].ID)
			}
		}
	})

	t.Run("empty store returns [] not null", func(t *testing.T) {
		// Zidd: inisialisasi store kosong manual (bukan newPokemonStore) untuk mengetes edge case 0 item.
		srv := &server{store: &pokemonStore{items: make(map[string]Pokemon)}}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon", nil)
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
		// Zidd: json.Encoder menambahkan newline "\n" di akhir, jadi pakai strings.TrimSpace sebelum membandingkan raw string.
		if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
			t.Fatalf("expected [], got %s", body)
		}
	})
}

// Zidd: TestGetPokemon menguji GET /api/v1/pokemon/{name} untuk lookup exact, case-insensitive, dan 404.
// Menggunakan pola table-driven test (standar idiomatis Go) agar banyak skenario cukup ditulis sebagai data di slice.
func TestGetPokemon(t *testing.T) {
	// Zidd: anonymous slice of struct mendefinisikan input (path) dan output yang diharapkan (wantStatus, wantName) per kasus.
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantName   string
	}{
		{
			name:       "existing lowercase",
			path:       "/api/v1/pokemon/bulbasaur",
			wantStatus: http.StatusOK,
			wantName:   "bulbasaur",
		},
		{
			name:       "existing mixed case",
			path:       "/api/v1/pokemon/Charmander",
			wantStatus: http.StatusOK,
			wantName:   "charmander",
		},
		{
			name:       "not found",
			path:       "/api/v1/pokemon/mewtwo",
			wantStatus: http.StatusNotFound,
		},
	}

	// Zidd: tiap baris tabel dijalankan sebagai subtest independen dengan instance server baru.
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &server{store: newPokemonStore()}
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			srv.routes().ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}

			// Zidd: decode dan cek nama hanya saat ekspektasi 200 OK (respons 404 berisi JSON error, bukan struct Pokemon).
			if tc.wantStatus == http.StatusOK {
				var got Pokemon
				if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
					t.Fatalf("failed to decode pokemon: %v", err)
				}
				if got.Name != tc.wantName {
					t.Errorf("expected name %q, got %q", tc.wantName, got.Name)
				}
			}
		})
	}
}

// Zidd: TestCreatePokemon menguji POST /api/v1/pokemon untuk 201 Created, 400 Bad Request, dan 409 Conflict.
func TestCreatePokemon(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantName   string
	}{
		{
			name:       "valid pokemon normalized to lowercase",
			body:       `{"id":25,"name":"Pikachu","base_xp":112,"types":["electric"]}`,
			wantStatus: http.StatusCreated,
			wantName:   "pikachu",
		},
		{
			name:       "invalid JSON",
			body:       `{"id":25,`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing name",
			body:       `{"id":25,"name":"","base_xp":112,"types":["electric"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "zero ID",
			body:       `{"id":0,"name":"pikachu","base_xp":112,"types":["electric"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "negative ID",
			body:       `{"id":-5,"name":"pikachu","base_xp":112,"types":["electric"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "duplicate seeded pokemon different case",
			body:       `{"id":99,"name":"Bulbasaur","base_xp":64,"types":["grass"]}`,
			wantStatus: http.StatusConflict,
		},
		// TODO (2): Tambahkan 1 baris test case baru di sini untuk "duplicate ID":
		//   name: "duplicate ID", body pakai id 1 (sudah dipakai bulbasaur) tapi nama baru misal "mewtwo",
		//   wantStatus: http.StatusConflict
		{
			name:       "duplicate ID",
			body:       `{"id":1,"name":"mewtwo","base_xp":306,"types":["psychic"]}`,
			wantStatus: http.StatusConflict,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &server{store: newPokemonStore()}
			// Zidd: berbeda dengan GET (body nil), POST butuh io.Reader; strings.NewReader membungkus string JSON menjadi io.Reader.
			req := httptest.NewRequest(http.MethodPost, "/api/v1/pokemon", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			srv.routes().ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}

			if tc.wantStatus == http.StatusCreated {
				var got Pokemon
				if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
					t.Fatalf("failed to decode pokemon: %v", err)
				}
				if got.Name != tc.wantName {
					t.Errorf("expected name %q, got %q", tc.wantName, got.Name)
				}
			}
		})
	}
}

// Zidd: TestConcurrentCreateAndList mengirim banyak POST duplikat dan GET secara paralel
// untuk membuktikan sync.RWMutex bebas data race (saat dijalankan dengan `go test -race`)
// dan tepat 1 POST yang sukses (201) sementara sisanya 409 Conflict.
func TestConcurrentCreateAndList(t *testing.T) {
	// Zidd: simpan router sekali sebelum loop agar meniru produksi (1 ServeMux untuk semua request paralel).
	srv := &server{store: newPokemonStore()}
	handler := srv.routes()

	// Zidd: Analogi: WaitGroup seperti satpam penghitung orang di dalam ruangan (Add=masuk, Done=keluar, Wait=tunggu kosong);
	// buffered channel `results` seperti kotak surat tempat tiap pembeli memasukkan struk status HTTP-nya dengan aman.
	const workers = 20
	var wg sync.WaitGroup
	results := make(chan int, workers)

	// Zidd: Loop 1 (Writers) — analogi: 20 orang berebut 1 tiket terakhir "Pikachu" di detik yang sama (uji write Lock atomik).
	// wg.Add(1) wajib sebelum `go func()` agar satpam sudah mencatat sebelum Wait(); `defer wg.Done()` pasti lapor keluar saat selesai.
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/pokemon", strings.NewReader(`{"id":25,"name":"Pikachu","base_xp":112,"types":["electric"]}`))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			results <- rec.Code
		}()
	}

	// Zidd: Loop 2 (Readers) — analogi: 20 orang lain melihat papan daftar Pokemon bersamaan saat rebutan tiket (uji RLock vs Lock).
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("concurrent GET: expected 200, got %d", rec.Code)
			}
		}()
	}

	// Zidd: tunggu semua 40 orang selesai, lalu segel kotak surat (close channel) agar `range results` tahu kapan berhenti membaca.
	wg.Wait()
	close(results)

	// Zidd: Loop 3 (Aggregator) — analogi: buka kotak surat dan hitung semua struk; harus pas 1 sukses (201) dan 19 ditolak (409).
	// Zidd: deklarasi multi-variabel Go: keduanya bertipe int dan otomatis bernilai zero value (0), siap langsung di-increment.
	var created, conflicts int

	for code := range results {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
		default:
			t.Errorf("unexpected status code: %d", code)
		}
	}

	// Zidd: operator `||` berarti OR — gagalkan test jika jumlah 201 bukan tepat 1 ATAU jumlah 409 bukan workers-1 (dinamis mengikuti const workers).
	if created != 1 || conflicts != workers-1 {
		t.Fatalf("expected 1 created and %d conflicts, got %d created and %d conflicts", workers-1, created, conflicts)
	}
}

// Zidd: TestUpdatePokemon menguji PUT /api/v1/pokemon/{name} untuk 200 OK (termasuk path mixed-case), 400 Bad Request, dan 404 Not Found.
func TestUpdatePokemon(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantXP     int
	}{
		{
			name:       "valid update mixed case",
			path:       "/api/v1/pokemon/Bulbasaur",
			body:       `{"base_xp":100,"types":["grass","poison","mega"]}`,
			wantStatus: http.StatusOK,
			wantXP:     100,
		},
		{
			name:       "invalid JSON",
			path:       "/api/v1/pokemon/bulbasaur",
			body:       `{"base_xp":`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "negative base_xp",
			path:       "/api/v1/pokemon/bulbasaur",
			body:       `{"base_xp":-10,"types":["grass"]}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "not found",
			path:       "/api/v1/pokemon/mewtwo",
			body:       `{"base_xp":300,"types":["psychic"]}`,
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &server{store: newPokemonStore()}
			req := httptest.NewRequest(http.MethodPut, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			srv.routes().ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}

			if tc.wantStatus == http.StatusOK {
				var got Pokemon
				if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
					t.Fatalf("failed to decode pokemon: %v", err)
				}
				if got.BaseXP != tc.wantXP {
					t.Errorf("expected base_xp %d, got %d", tc.wantXP, got.BaseXP)
				}
			}
		})
	}
}

// Zidd: TestDeletePokemon menguji DELETE /api/v1/pokemon/{name} untuk 204 No Content (dan memastikan GET setelahnya jadi 404) serta 404 jika tidak ditemukan.
func TestDeletePokemon(t *testing.T) {
	t.Run("delete existing pokemon", func(t *testing.T) {
		srv := &server{store: newPokemonStore()}
		handler := srv.routes()
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/pokemon/Charmander", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected status 204, got %d", rec.Code)
		}

		// Zidd: kirim GET ke handler/store yang sama untuk membuktikan data benar-benar sudah terhapus (404).
		req2 := httptest.NewRequest(http.MethodGet, "/api/v1/pokemon/charmander", nil)
		rec2 := httptest.NewRecorder()
		handler.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusNotFound {
			t.Fatalf("expected status 404 after delete, got %d", rec2.Code)
		}
	})

	t.Run("delete not found", func(t *testing.T) {
		srv := &server{store: newPokemonStore()}
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/pokemon/mewtwo", nil)
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected status 404, got %d", rec.Code)
		}
	})
}
