// Zidd: [FILE: store_postgres.go] Implementasi PokemonStore berbasis PostgreSQL (pgx/v5 connection pool)
// dengan parameterized queries ($1, $2, ...) anti SQL injection dan pemetaan error Postgres (23505, ErrNoRows).
package main

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Zidd: Compile-time interface check — memastikan *postgresStore juga memenuhi kontrak PokemonStore yang persis sama dengan *pokemonStore.
var _ PokemonStore = (*postgresStore)(nil)

// Zidd: postgresStore memakai *pgxpool.Pool (connection pool yang sudah concurrency-safe untuk banyak HTTP goroutine sekaligus).
// Analogi dapur: s.pool = jendela dapur PostgreSQL dengan 3 perintah:
//   - Query    -> ambil BANYAK baris (List), wajib `defer rows.Close()`
//   - QueryRow -> ambil TEPAT 1 baris (Get, Update ... RETURNING), langsung `.Scan(...)`
//   - Exec     -> jalankan perintah tanpa baris balik (Insert, Delete), kembalikan struk `tag` + `err`
type postgresStore struct {
	pool *pgxpool.Pool
}

// Zidd: newPostgresStore membuat instance store PostgreSQL dari connection pool yang sudah terkoneksi.
func newPostgresStore(pool *pgxpool.Pool) *postgresStore {
	return &postgresStore{pool: pool}
}

// Zidd: List mengambil semua Pokemon dari PostgreSQL terurut ascending by id.
// Selalu panggil `defer rows.Close()` agar koneksi segera dikembalikan ke pool.
func (s *postgresStore) List(ctx context.Context) ([]Pokemon, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, base_xp, types FROM pokemon ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Pokemon, 0)
	for rows.Next() {
		var pokemon Pokemon
		if err := rows.Scan(&pokemon.ID, &pokemon.Name, &pokemon.BaseXP, &pokemon.Type); err != nil {
			return nil, err
		}
		list = append(list, pokemon)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

// Zidd: Get mengambil 1 Pokemon berdasarkan name (case-insensitive) memakai parameterized query `$1` (anti SQL injection).
func (s *postgresStore) Get(ctx context.Context, name string) (Pokemon, error) {
	key := strings.ToLower(name)
	var pokemon Pokemon

	err := s.pool.QueryRow(ctx, `SELECT id, name, base_xp, types FROM pokemon WHERE name = $1`, key).
		Scan(&pokemon.ID, &pokemon.Name, &pokemon.BaseXP, &pokemon.Type)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Pokemon{}, errNotFound
		}
		return Pokemon{}, err
	}
	return pokemon, nil

}

// Zidd: Create menyisipkan Pokemon baru ke PostgreSQL; error kode "23505" (unique_violation) dipetakan ke errIDAlreadyExists / errAlreadyExists.
func (s *postgresStore) Create(ctx context.Context, pokemon Pokemon) (Pokemon, error) {
	pokemon.Name = strings.ToLower(pokemon.Name)
	// Zidd: ubah nil slice menjadi []string{} agar pgx mengirim array kosong `{}` ke kolom NOT NULL, bukan SQL NULL.
	if pokemon.Type == nil {
		pokemon.Type = []string{}
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO pokemon (id, name, base_xp, types) VALUES ($1, $2, $3, $4)`,
		pokemon.ID, pokemon.Name, pokemon.BaseXP, pokemon.Type,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "pokemon_pkey" {
				return Pokemon{}, errIDAlreadyExists
			}
			return Pokemon{}, errAlreadyExists
		}
		return Pokemon{}, err
	}

	return pokemon, nil
}

// Zidd: Update memperbarui base_xp dan types di PostgreSQL dengan klausa RETURNING agar data terbaru langsung dikembalikan dalam 1 query.
func (s *postgresStore) Update(ctx context.Context, name string, baseXP int, types []string) (Pokemon, error) {
	key := strings.ToLower(name)
	if types == nil {
		types = []string{}
	}
	var pokemon Pokemon
	err := s.pool.QueryRow(ctx,
		`UPDATE pokemon SET base_xp = $1, types = $2 WHERE name = $3 RETURNING id, name, base_xp, types`,
		baseXP, types, key,
	).Scan(&pokemon.ID, &pokemon.Name, &pokemon.BaseXP, &pokemon.Type)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Pokemon{}, errNotFound
		}
		return Pokemon{}, err
	}
	return pokemon, nil
}

// Zidd: Delete menghapus Pokemon dari PostgreSQL; Exec mengembalikan CommandTag sehingga kita cek tag.RowsAffected() == 0 untuk 404.
func (s *postgresStore) Delete(ctx context.Context, name string) error {
	key := strings.ToLower(name)
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM pokemon WHERE name = $1`,
		key,
	)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return errNotFound
	}

	return nil
}
