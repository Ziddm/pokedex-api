// Zidd: [FILE: store_postgres_test.go] Integration test langsung terhadap PostgreSQL Docker (otomatis t.Skip jika DATABASE_URL kosong).
package main

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Zidd: TestPostgresStoreCRUD adalah integration test langsung terhadap database PostgreSQL asli.
// Test ini otomatis di-skip jika env var DATABASE_URL tidak diset agar `go test ./...` biasa tetap jalan tanpa Docker.
func TestPostgresStoreCRUD(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	store := newPostgresStore(pool)

	// Zidd: t.Cleanup otomatis menghapus data uji saat test selesai (baik pass maupun fail) agar database tetap bersih.
	const testName = "pikachu_integration_test"
	const testID = 99999
	t.Cleanup(func() {
		_ = store.Delete(ctx, testName)
	})

	// 1. Create (normalisasi lowercase)
	created, err := store.Create(ctx, Pokemon{
		ID:     testID,
		Name:   "Pikachu_Integration_Test",
		BaseXP: 112,
		Type:   []string{"electric"},
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if created.Name != testName {
		t.Errorf("expected normalized name %q, got %q", testName, created.Name)
	}

	// 2. Duplicate Name -> errAlreadyExists
	if _, err := store.Create(ctx, Pokemon{ID: testID + 1, Name: testName, BaseXP: 100}); !errors.Is(err, errAlreadyExists) {
		t.Fatalf("expected errAlreadyExists, got %v", err)
	}

	// 3. Duplicate ID -> errIDAlreadyExists
	if _, err := store.Create(ctx, Pokemon{ID: testID, Name: testName + "_other", BaseXP: 100}); !errors.Is(err, errIDAlreadyExists) {
		t.Fatalf("expected errIDAlreadyExists, got %v", err)
	}

	// 4. Get (case-insensitive)
	got, err := store.Get(ctx, "PIKACHU_INTEGRATION_TEST")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if got.ID != testID || got.BaseXP != 112 {
		t.Errorf("unexpected Get result: %+v", got)
	}

	// 5. List (terurut ascending, mengandung starter + data uji)
	list, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(list) < 4 {
		t.Fatalf("expected at least 4 pokemon, got %d", len(list))
	}

	// 6. Update
	updated, err := store.Update(ctx, testName, 200, []string{"electric", "steel"})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.BaseXP != 200 || len(updated.Type) != 2 {
		t.Errorf("unexpected Update result: %+v", updated)
	}

	// 7. Delete -> lalu pastikan Get mengembalikan errNotFound
	if err := store.Delete(ctx, testName); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := store.Get(ctx, testName); !errors.Is(err, errNotFound) {
		t.Fatalf("expected errNotFound after delete, got %v", err)
	}
}
