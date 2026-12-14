package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Zidd: main adalah entrypoint aplikasi.
// Jika env var DATABASE_URL diisi, server memakai PostgreSQL (newPostgresStore); jika kosong, fallback ke in-memory (newPokemonStore).
func main() {
	var store PokemonStore
	dbURL := os.Getenv("DATABASE_URL")

	if dbURL != "" {
		pool, err := pgxpool.New(context.Background(), dbURL)
		if err != nil {
			log.Fatalf("connect db: %v", err)
		}
		// Zidd: defer pool.Close() harus di LUAR if err != nil agar koneksi ditutup bersih saat main() berhenti.
		defer pool.Close()

		if err := pool.Ping(context.Background()); err != nil {
			log.Fatalf("ping db: %v", err)
		}
		store = newPostgresStore(pool)
		log.Println("using PostgreSQL store")
	} else {
		store = newPokemonStore()
		log.Println("using in-memory store")
	}

	srv := &server{store: store}
	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", srv.routes()))
}
